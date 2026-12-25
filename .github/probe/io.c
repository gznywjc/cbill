// 探路用：看每个程序写了多少，要花多少处理器
#include <dlfcn.h>
#include <libproc.h>
#include <mach/mach_time.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/proc_info.h>
#include <sys/resource.h>
#include <time.h>
#include <unistd.h>
struct one { int pid; uint64_t born, log, disk; };
static struct one was[8192], now[8192];
static int nwas, nnow;
static double sec(void) { struct timespec t; clock_gettime(CLOCK_MONOTONIC, &t); return t.tv_sec + t.tv_nsec / 1e9; }
static double cpu(void) { struct rusage r; getrusage(RUSAGE_SELF, &r); return r.ru_utime.tv_sec + r.ru_stime.tv_sec + (r.ru_utime.tv_usec + r.ru_stime.tv_usec) / 1e6; }
static int look(void) {
	static int pids[8192];
	int n = proc_listpids(PROC_UID_ONLY, getuid(), pids, sizeof pids) / 4, k = 0;
	for (int i = 0; i < n; i++) {
		struct rusage_info_v4 r;
		if (pids[i] && proc_pid_rusage(pids[i], RUSAGE_INFO_V4, (rusage_info_t *)&r) == 0)
			now[k++] = (struct one){pids[i], r.ri_proc_start_abstime, r.ri_logical_writes, r.ri_diskio_byteswritten};
	}
	nnow = k;
	return n;
}
int main(int c, char **v) {
	double end = sec() + atof(v[1]); int gap = atoi(v[2]);
	int (*resp)(int) = dlsym(RTLD_DEFAULT, "responsibility_get_pid_responsible_for_pid");
	double a = cpu(); int all = 0;
	for (int i = 0; i < 100; i++) all = look();
	printf("一共 %d 个自己的程序，问得到 %d 个，看一眼 %.2f 毫秒；resp %s\n", all, nnow, (cpu() - a) * 10, resp ? "有" : "没有");
	memcpy(was, now, sizeof now), nwas = nnow;
	double t0 = sec();
	setvbuf(stdout, NULL, _IOLBF, 0);
	while (sec() < end) {
		usleep(gap * 1000);
		look();
		for (int i = 0; i < nnow; i++) {
			struct one o = {0};
			for (int j = 0; j < nwas; j++) if (was[j].pid == now[i].pid && was[j].born == now[i].born) o = was[j];
			int64_t l = now[i].log - o.log, d = now[i].disk - o.disk;
			if (l > 500000 || d > 500000) {
				char p[4096] = ""; proc_pidpath(now[i].pid, p, sizeof p);
				char q[4096] = ""; int rp = resp ? resp(now[i].pid) : 0; if (rp > 0 && rp != now[i].pid) proc_pidpath(rp, q, sizeof q);
				printf("%6.2f pid %d%s 写 %.1f MB 盘 %.1f MB  %s <- %s\n", sec() - t0, now[i].pid, o.pid ? "" : " 新", l / 1e6, d / 1e6, p, q);
				struct proc_fdinfo f[512]; int m = proc_pidinfo(now[i].pid, PROC_PIDLISTFDS, 0, f, sizeof f) / sizeof *f;
				for (int x = 0; x < m; x++) if (f[x].proc_fdtype == PROX_FDTYPE_VNODE) {
					struct vnode_fdinfowithpath w;
					if (proc_pidfdinfo(now[i].pid, f[x].proc_fd, PROC_PIDFDVNODEPATHINFO, &w, sizeof w) > 0 && w.pfi.fi_openflags & 2 && strncmp(w.pvip.vip_path, "/dev", 4))
						printf("          写着 %s\n", w.pvip.vip_path);
				}
			}
		}
		memcpy(was, now, sizeof now), nwas = nnow;
	}
}
