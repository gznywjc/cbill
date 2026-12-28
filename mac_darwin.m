// Mac 上和系统打交道的部分：窗口、菜单栏图标、废纸篓、图标、监听文件夹变化。
// 只做最薄的一层，道理都在 Go 那边。

#import <Cocoa/Cocoa.h>
#import <CoreServices/CoreServices.h>
#import <SystemConfiguration/SystemConfiguration.h>
#import <UniformTypeIdentifiers/UniformTypeIdentifiers.h>
#import <UserNotifications/UserNotifications.h>
#import <WebKit/WebKit.h>
#include <dlfcn.h>
#include <libproc.h>
#include <sys/acl.h>
#include <uuid/uuid.h>
#include <mach/mach.h>
#include <malloc/malloc.h>
#include <sys/attr.h>
#include <sys/fcntl.h>
#include <sys/resource.h>
#include <sys/stat.h>
#include <sys/sysctl.h>
#include <sys/vnode.h>
#include <sys/xattr.h>

#include "_cgo_export.h"
#include "mac_darwin.h"

static char *text(NSString *s) { return s ? strdup(s.UTF8String ?: "") : NULL; }
static NSString *str(const char *s) { return s ? [NSString stringWithUTF8String:s] ?: @"" : @""; }
static char *json(id v) {
	NSData *d = [NSJSONSerialization dataWithJSONObject:v options:0 error:nil];
	return d ? strndup(d.bytes, d.length) : NULL;
}

// ---------- 问系统 ----------

char *mac_lang(void) {
	@autoreleasepool { return text(NSLocale.preferredLanguages.firstObject ?: @""); }
}

char *mac_app(const char *path) {
	@autoreleasepool {
		NSString *p = str(path);
		NSDictionary *info = [NSDictionary dictionaryWithContentsOfFile:[p stringByAppendingPathComponent:@"Contents/Info.plist"]];
		if (!info) // iPhone 上的软件装到 Mac 上，外面包了一层
			info = [NSBundle bundleWithPath:p].infoDictionary;
		NSMutableDictionary *o = [NSMutableDictionary dictionary];
		id v;
		if ([(v = info[@"CFBundleIdentifier"]) isKindOfClass:NSString.class])
			o[@"id"] = v;
		if ([(v = info[@"CFBundleShortVersionString"]) isKindOfClass:NSString.class])
			o[@"ver"] = v;
		NSString *name = [NSFileManager.defaultManager displayNameAtPath:p];
		o[@"name"] = [name hasSuffix:@".app"] ? name.stringByDeletingPathExtension : name;
		MDItemRef m = MDItemCreateWithURL(NULL, (__bridge CFURLRef)[NSURL fileURLWithPath:p]);
		if (m) {
			NSDate *d = CFBridgingRelease(MDItemCopyAttribute(m, kMDItemLastUsedDate));
			if ([d isKindOfClass:NSDate.class])
				o[@"used"] = @((long long)d.timeIntervalSince1970);
			CFRelease(m);
		}
		return json(o);
	}
}

char *mac_running(void) {
	@autoreleasepool {
		NSMutableArray *l = [NSMutableArray array];
		for (NSRunningApplication *a in NSWorkspace.sharedWorkspace.runningApplications)
			[l addObject:@{@"id" : a.bundleIdentifier ?: @"", @"name" : a.localizedName ?: @"", @"exe" : a.executableURL.lastPathComponent ?: @""}];
		return json(l);
	}
}

char *mac_trash(const char *path, char **err) {
	@autoreleasepool {
		NSURL *to = nil;
		NSError *e = nil;
		if ([NSFileManager.defaultManager trashItemAtURL:[NSURL fileURLWithPath:str(path)] resultingItemURL:&to error:&e])
			return text(to.path ?: @"");
		*err = text([NSString stringWithFormat:@"%ld %@", (long)e.code, e.localizedDescription ?: @""]);
		return NULL;
	}
}

void *mac_icon(int kind, const char *what, int *len) {
	@autoreleasepool {
		NSImage *i = nil;
		if (kind == 'p')
			i = [NSWorkspace.sharedWorkspace iconForFile:str(what)];
		else if (kind == 'd')
			i = [NSWorkspace.sharedWorkspace iconForContentType:UTTypeFolder];
		else
			i = [NSWorkspace.sharedWorkspace iconForContentType:[UTType typeWithFilenameExtension:str(what)] ?: UTTypeData];
		if (!i)
			return NULL;
		const int px = 64;
		NSBitmapImageRep *r = [[NSBitmapImageRep alloc] initWithBitmapDataPlanes:NULL pixelsWide:px pixelsHigh:px bitsPerSample:8 samplesPerPixel:4 hasAlpha:YES isPlanar:NO colorSpaceName:NSCalibratedRGBColorSpace bytesPerRow:0 bitsPerPixel:0];
		[NSGraphicsContext saveGraphicsState];
		NSGraphicsContext.currentContext = [NSGraphicsContext graphicsContextWithBitmapImageRep:r];
		NSGraphicsContext.currentContext.imageInterpolation = NSImageInterpolationHigh;
		[i drawInRect:NSMakeRect(0, 0, px, px) fromRect:NSZeroRect operation:NSCompositingOperationCopy fraction:1];
		[NSGraphicsContext restoreGraphicsState];
		NSData *d = [r representationUsingType:NSBitmapImageFileTypePNG properties:@{}];
		if (!d.length)
			return NULL;
		void *b = malloc(d.length);
		memcpy(b, d.bytes, d.length);
		*len = (int)d.length;
		return b;
	}
}

// 从哪个网站下载的：浏览器会在文件上记一笔
char *mac_from(const char *path) {
	@autoreleasepool {
		const char *k = "com.apple.metadata:kMDItemWhereFroms";
		ssize_t n = getxattr(path, k, NULL, 0, 0, XATTR_NOFOLLOW);
		if (n <= 0 || n > 1 << 16)
			return NULL;
		NSMutableData *d = [NSMutableData dataWithLength:n];
		n = getxattr(path, k, d.mutableBytes, n, 0, XATTR_NOFOLLOW);
		if (n <= 0)
			return NULL;
		id l = [NSPropertyListSerialization propertyListWithData:d options:0 format:nil error:nil];
		return [l isKindOfClass:NSArray.class] && [NSJSONSerialization isValidJSONObject:l] ? json(l) : NULL;
	}
}

void mac_reveal(const char *path) {
	@autoreleasepool {
		NSString *p = str(path);
		dispatch_async(dispatch_get_main_queue(), ^{ [NSWorkspace.sharedWorkspace activateFileViewerSelectingURLs:@[ [NSURL fileURLWithPath:p] ]]; });
	}
}

int mac_open(const char *url) {
	@autoreleasepool { return [NSWorkspace.sharedWorkspace openURL:[NSURL URLWithString:str(url)]]; }
}

int mac_dark(void) {
	@autoreleasepool { return [[NSUserDefaults.standardUserDefaults stringForKey:@"AppleInterfaceStyle"] isEqualToString:@"Dark"]; }
}

char *mac_proxy(void) {
	@autoreleasepool {
		NSDictionary *d = CFBridgingRelease(SCDynamicStoreCopyProxies(NULL));
		NSMutableDictionary *o = [NSMutableDictionary dictionary];
		for (NSString *k in @[ @"HTTPSEnable", @"HTTPSProxy", @"HTTPSPort", @"SOCKSEnable", @"SOCKSProxy", @"SOCKSPort", @"ExceptionsList" ])
			if (d[k])
				o[k] = d[k];
		return json(o);
	}
}

// ---------- 监听 ----------

static void on_events(ConstFSEventStreamRef s, void *info, size_t n, void *paths, const FSEventStreamEventFlags *flags, const FSEventStreamEventId *ids) {
	char **p = paths;
	for (size_t i = 0; i < n; i++)
		goChange(p[i], (flags[i] & (kFSEventStreamEventFlagMustScanSubDirs | kFSEventStreamEventFlagRootChanged)) != 0);
}

int mac_watch(void) {
	@autoreleasepool {
		FSEventStreamRef s = FSEventStreamCreate(NULL, on_events, NULL, (__bridge CFArrayRef) @[ @"/" ], kFSEventStreamEventIdSinceNow, 1.0, kFSEventStreamCreateFlagNone);
		if (!s)
			return 0;
		FSEventStreamSetDispatchQueue(s, dispatch_queue_create("cbill.watch", DISPATCH_QUEUE_SERIAL));
		return FSEventStreamStart(s);
	}
}

int mac_tally(struct mac_io *out, int max) {
	int pids[4096], n = proc_listpids(PROC_UID_ONLY, getuid(), pids, sizeof pids) / (int)sizeof(int), k = 0;
	for (int i = 0; i < n && k < max; i++) {
		struct rusage_info_v4 r;
		if (pids[i] > 0 && proc_pid_rusage(pids[i], RUSAGE_INFO_V4, (rusage_info_t *)&r) == 0)
			out[k++] = (struct mac_io){pids[i], 0, r.ri_proc_start_abstime, r.ri_logical_writes > r.ri_diskio_byteswritten ? r.ri_logical_writes : r.ri_diskio_byteswritten};
	}
	return k;
}

char *mac_writing(int pid) {
	struct proc_fdinfo f[1024];
	char *out = NULL;
	size_t len = 0;
	int n = proc_pidinfo(pid, PROC_PIDLISTFDS, 0, f, sizeof f) / (int)sizeof *f;
	for (int i = 0; i < n && len < 16 << 10; i++) {
		struct vnode_fdinfowithpath v;
		if (f[i].proc_fdtype != PROX_FDTYPE_VNODE || proc_pidfdinfo(pid, f[i].proc_fd, PROC_PIDFDVNODEPATHINFO, &v, sizeof v) < (int)sizeof v || !(v.pfi.fi_openflags & FWRITE) || (v.pvip.vip_vi.vi_stat.vst_mode & S_IFMT) != S_IFREG)
			continue;
		size_t l = strlen(v.pvip.vip_path);
		out = realloc(out, len + l + 2);
		memcpy(out + len, v.pvip.vip_path, l), len += l;
		out[len++] = '\n', out[len] = 0;
	}
	return out;
}

char *mac_args(int pid, int *up) {
	struct proc_bsdshortinfo b;
	*up = proc_pidinfo(pid, PROC_PIDT_SHORTBSDINFO, 0, &b, sizeof b) == sizeof b ? (int)b.pbsi_ppid : 0;
	int q[3] = {CTL_KERN, KERN_PROCARGS2, pid}, count = 0;
	size_t n = 256 << 10;
	char *a = malloc(n), *out = NULL;
	if (sysctl(q, 3, a, &n, NULL, 0) == 0 && n > sizeof count) {
		memcpy(&count, a, sizeof count);
		char *p = a + sizeof count, *e = a + n;
		p += strnlen(p, e - p); // 程序的位置，后面补了些 0
		while (p < e && !*p)
			p++;
		char *s = p;
		for (int i = 0; i < count && i < 16 && p < e; i++) { // 后面跟着的是环境变量，不看
			p += strnlen(p, e - p);
			if (p < e)
				*p++ = '\n';
		}
		out = strndup(s, p - s);
	}
	free(a);
	return out;
}

int mac_behind(int pid) {
	static int (*f)(int);
	static dispatch_once_t once;
	dispatch_once(&once, ^{ f = dlsym(RTLD_DEFAULT, "responsibility_get_pid_responsible_for_pid"); });
	return f ? f(pid) : 0;
}

// 浏览器下载完会在文件上记一笔：时间、是哪个软件下载的
char *mac_tag(const char *path) {
	char b[512];
	ssize_t n = getxattr(path, "com.apple.quarantine", b, sizeof b - 1, 0, XATTR_NOFOLLOW);
	return n > 0 ? strndup(b, n) : NULL;
}

char *mac_pidpath(int pid) {
	char b[PROC_PIDPATHINFO_MAXSIZE];
	return proc_pidpath(pid, b, sizeof b) > 0 ? strdup(b) : NULL;
}

long long mac_footprint(void) {
	task_vm_info_data_t i;
	mach_msg_type_number_t n = TASK_VM_INFO_COUNT;
	return task_info(mach_task_self(), TASK_VM_INFO, (task_info_t)&i, &n) == KERN_SUCCESS ? (long long)i.phys_footprint : 0;
}

void mac_giveback(void) { malloc_zone_pressure_relief(NULL, 0); }

// 只看名字和大小，不许因为我们看了一眼，就把网盘里还没下载的东西拉下来；硬盘忙的时候让别人先用
void mac_quiet(int thread) {
	if (thread)
		setiopolicy_np(IOPOL_TYPE_DISK, IOPOL_SCOPE_THREAD, IOPOL_UTILITY);
	else
		setiopolicy_np(IOPOL_TYPE_VFS_MATERIALIZE_DATALESS_FILES, IOPOL_SCOPE_PROCESS, IOPOL_MATERIALIZE_DATALESS_FILES_OFF);
}

// 一次问一整批（getattrlistbulk），比一个个文件去问快好几倍。返回 0 是好了，不然是错误号；接在这里的是别的盘，返回 -1
int mac_look(const char *path, const int *devs, long long *size, int *files, char **dirs, int *len) {
	*size = 0, *files = 0, *dirs = NULL, *len = 0;
	int fd = open(path, O_RDONLY | O_DIRECTORY | O_NONBLOCK | O_CLOEXEC | O_NOFOLLOW);
	if (fd < 0)
		return errno;
	struct stat st;
	if (fstat(fd, &st) != 0 || (st.st_dev != devs[0] && st.st_dev != devs[1])) {
		close(fd);
		return -1;
	}
	struct attrlist want = {.bitmapcount = ATTR_BIT_MAP_COUNT,
		.commonattr = ATTR_CMN_RETURNED_ATTRS | ATTR_CMN_ERROR | ATTR_CMN_NAME | ATTR_CMN_OBJTYPE | ATTR_CMN_FILEID,
		.fileattr = ATTR_FILE_LINKCOUNT | ATTR_FILE_ALLOCSIZE};
	enum { room = 64 << 10 };
	char *buf = malloc(room), *out = NULL;
	int cap = 0, err = 0;
	for (;;) {
		int n = getattrlistbulk(fd, &want, buf, room, 0);
		if (n < 0 && errno == EINTR)
			continue;
		if (n <= 0) {
			err = n < 0 ? errno : 0;
			break;
		}
		char *e = buf;
		for (int i = 0; i < n; i++) {
			char *p = e;
			uint32_t skip, bad = 0, links = 1;
			attribute_set_t got;
			memcpy(&skip, p, 4), p += 4;
			memcpy(&got, p, sizeof got), p += sizeof got;
			e += skip;
			if (got.commonattr & ATTR_CMN_ERROR)
				memcpy(&bad, p, 4), p += 4;
			const char *name = "";
			if (got.commonattr & ATTR_CMN_NAME) {
				attrreference_t r;
				memcpy(&r, p, sizeof r);
				name = p + r.attr_dataoffset, p += sizeof r;
			}
			fsobj_type_t kind = VNON;
			if (got.commonattr & ATTR_CMN_OBJTYPE)
				memcpy(&kind, p, sizeof kind), p += sizeof kind;
			uint64_t id = 0;
			if (got.commonattr & ATTR_CMN_FILEID)
				memcpy(&id, p, 8), p += 8;
			if (got.fileattr & ATTR_FILE_LINKCOUNT)
				memcpy(&links, p, 4), p += 4;
			off_t took = 0;
			if (got.fileattr & ATTR_FILE_ALLOCSIZE)
				memcpy(&took, p, 8), p += 8;
			if (bad)
				continue;
			if (kind != VDIR) {
				++*files;
				if (kind == VREG)
					*size += took / (links > 1 ? links : 1);
				continue;
			}
			int l = (int)strlen(name);
			if (*len + l + 6 > cap)
				out = realloc(out, cap = (*len + l + 6) * 2 + 256);
			uint32_t id4 = (uint32_t)id ^ (uint32_t)(id >> 32);
			uint16_t l2 = (uint16_t)l;
			memcpy(out + *len, &id4, 4), memcpy(out + *len + 4, &l2, 2), memcpy(out + *len + 6, name, l);
			*len += l + 6;
		}
	}
	free(buf);
	close(fd);
	if (err) { // 出错时那边不会来拿，自己收走
		free(out);
		out = NULL, *len = 0;
	}
	*dirs = out;
	return err;
}

// ---------- 搬到别的盘 ----------

int mac_rename(const char *from, const char *to) { return renameatx_np(AT_FDCWD, from, AT_FDCWD, to, RENAME_EXCL) == 0 ? 0 : errno; }

int mac_flush(const char *path) { return sync_volume_np(path, SYNC_VOLUME_FULLSYNC | SYNC_VOLUME_WAIT) == 0 ? 0 : errno; }

void mac_uncached(int fd) { fcntl(fd, F_NOCACHE, 1); }

// 这几样是系统自己管的：别人写不进去，或者看一眼就变
static int ours_not(const char *n) {
	return !strcmp(n, "com.apple.provenance") || !strcmp(n, "com.apple.macl") || !strcmp(n, "com.apple.rootless") || !strncmp(n, "com.apple.lastuseddate", 22) || !strncmp(n, "com.apple.system.", 17);
}

static int by_name(const void *a, const void *b) { return strcmp(*(char **)a, *(char **)b); }

static int names_of(int fd, char **buf, char ***names) { // 返回几个；出错返回 -1
	*buf = NULL, *names = NULL;
	ssize_t n = flistxattr(fd, NULL, 0, 0);
	if (n <= 0)
		return n < 0 && errno != ENOTSUP ? -1 : 0;
	*buf = malloc(n + 1);
	n = flistxattr(fd, *buf, n, 0);
	if (n < 0)
		return -1;
	(*buf)[n] = 0;
	int k = 0;
	*names = malloc((n + 1) * sizeof(char *));
	for (char *p = *buf; p < *buf + n; p += strlen(p) + 1)
		if (*p && !ours_not(p))
			(*names)[k++] = p;
	qsort(*names, k, sizeof(char *), by_name);
	return k;
}

char *mac_extras(int fd, int *len, int *err) {
	char *buf, **names, *out = NULL;
	int k = names_of(fd, &buf, &names), n = 0;
	*len = 0, *err = k < 0 ? errno : 0;
	for (int i = 0; i < k && !*err; i++) {
		ssize_t l = fgetxattr(fd, names[i], NULL, 0, 0, 0);
		if (l < 0) {
			*err = errno;
			break;
		}
		int m = (int)strlen(names[i]) + 1;
		out = realloc(out, n + m + 4 + l + 1);
		memcpy(out + n, names[i], m), n += m;
		uint32_t l4 = (uint32_t)l;
		memcpy(out + n, &l4, 4), n += 4;
		if (l && fgetxattr(fd, names[i], out + n, l, 0, 0) != l)
			*err = errno ?: EIO;
		n += l;
	}
	free(buf), free(names);
	acl_t a = acl_get_fd_np(fd, ACL_TYPE_EXTENDED);
	if (a) {
		char *t = acl_to_text(a, NULL);
		if (t) {
			size_t l = strlen(t);
			out = realloc(out, n + l + 1);
			memcpy(out + n, t, l), n += l;
			acl_free(t);
		}
		acl_free(a);
	}
	*len = n;
	return out;
}

int mac_dress(int from, int to) {
	struct stat s;
	if (fstat(from, &s) != 0)
		return errno;
	fchown(to, -1, s.st_gid); // 配不上组不要紧
	if (fchmod(to, s.st_mode & 07777) != 0)
		return errno;
	char *buf, **names;
	int k = names_of(from, &buf, &names), err = k < 0 ? errno : 0;
	for (int i = 0; i < k && !err; i++) {
		ssize_t l = fgetxattr(from, names[i], NULL, 0, 0, 0);
		void *v = malloc(l > 0 ? l : 1);
		if (l < 0 || fgetxattr(from, names[i], v, l, 0, 0) != l || fsetxattr(to, names[i], v, l, 0, 0) != 0)
			err = errno ?: EIO;
		free(v);
	}
	free(buf), free(names);
	acl_t a = acl_get_fd_np(from, ACL_TYPE_EXTENDED);
	if (a) {
		if (!err && acl_set_fd_np(to, a, ACL_TYPE_EXTENDED) != 0)
			err = errno;
		acl_free(a);
	}
	if (err)
		return err;
	if ((s.st_flags & (UF_HIDDEN | UF_NODUMP)) && fchflags(to, s.st_flags & (UF_HIDDEN | UF_NODUMP)) != 0)
		return errno;
	struct attrlist want = {.bitmapcount = ATTR_BIT_MAP_COUNT, .commonattr = ATTR_CMN_CRTIME | ATTR_CMN_MODTIME | ATTR_CMN_ACCTIME};
	struct timespec t[3] = {s.st_birthtimespec, s.st_mtimespec, s.st_atimespec};
	return fsetattrlist(to, &want, t, sizeof t, 0) == 0 ? 0 : errno;
}

static int below(const char *p, const char *dir, size_t n) {
	if (!strncmp(p, "/System/Volumes/Data/", 21))
		p += 20;
	return !strncmp(p, dir, n) && (p[n] == 0 || p[n] == '/');
}

int mac_inside(const char *dir, int *out, int max, double limit) {
	int pids[4096], n = proc_listpids(PROC_ALL_PIDS, 0, pids, sizeof pids) / (int)sizeof(int), k = 0;
	size_t l = strlen(dir);
	uint64_t t0 = clock_gettime_nsec_np(CLOCK_UPTIME_RAW);
	for (int i = 0; i < n && k < max; i++) {
		int pid = pids[i], hit = 0;
		if (pid <= 0)
			continue;
		if (limit > 0 && (clock_gettime_nsec_np(CLOCK_UPTIME_RAW) - t0) / 1e9 > limit)
			break;
		struct proc_vnodepathinfo at;
		if (proc_pidinfo(pid, PROC_PIDVNODEPATHINFO, 0, &at, sizeof at) == sizeof at)
			hit = below(at.pvi_cdir.vip_path, dir, l) || below(at.pvi_rdir.vip_path, dir, l);
		struct proc_fdinfo f[2048];
		int m = hit ? 0 : proc_pidinfo(pid, PROC_PIDLISTFDS, 0, f, sizeof f) / (int)sizeof *f;
		for (int j = 0; j < m && !hit; j++) {
			struct vnode_fdinfowithpath v;
			if (f[j].proc_fdtype == PROX_FDTYPE_VNODE && proc_pidfdinfo(pid, f[j].proc_fd, PROC_PIDFDVNODEPATHINFO, &v, sizeof v) == sizeof v && !(v.pfi.fi_openflags & O_EVTONLY))
				hit = below(v.pvip.vip_path, dir, l);
		}
		struct proc_regionwithpathinfo r; // 正在运行里面的程序、把里面的文件摊在内存里用
		// 公开 SDK 的接口也返回没有文件的区域。进程的映射随时会变，地址必须往前走。
		for (uint64_t a = 0; !hit; ) {
			if (limit > 0 && (clock_gettime_nsec_np(CLOCK_UPTIME_RAW) - t0) / 1e9 > limit)
				return k;
			if (proc_pidinfo(pid, PROC_PIDREGIONPATHINFO, a, &r, sizeof r) != sizeof r)
				break;
			hit = below(r.prp_vip.vip_path, dir, l);
			uint64_t next = r.prp_prinfo.pri_address + r.prp_prinfo.pri_size;
			if (next <= a)
				break;
			a = next;
		}
		if (hit)
			out[k++] = pid;
	}
	return k;
}

char *mac_volume(const char *path) {
	struct attrlist want = {.bitmapcount = ATTR_BIT_MAP_COUNT, .volattr = ATTR_VOL_INFO | ATTR_VOL_NAME | ATTR_VOL_UUID};
	struct {
		uint32_t len;
		attrreference_t name;
		uuid_t id;
		char room[1024];
	} __attribute__((aligned(4), packed)) v;
	if (getattrlist(path, &want, &v, sizeof v, 0) != 0 || uuid_is_null(v.id))
		return NULL;
	char id[40], *out = malloc(1100);
	uuid_unparse_upper(v.id, id);
	snprintf(out, 1100, "%s\n%s", id, (char *)&v.name + v.name.attr_dataoffset);
	return out;
}

char *mac_same(const char *name) {
	@autoreleasepool { return text(str(name).precomposedStringWithCanonicalMapping); }
}

int mac_synced(const char *path) {
	@autoreleasepool {
		NSNumber *v = nil;
		[[NSURL fileURLWithPath:str(path)] getResourceValue:&v forKey:NSURLIsUbiquitousItemKey error:nil];
		return v.boolValue;
	}
}

// 干活的这个线程让别的程序先用硬盘
void mac_calm(int on) { setiopolicy_np(IOPOL_TYPE_DISK, IOPOL_SCOPE_THREAD, on ? IOPOL_UTILITY : IOPOL_DEFAULT); }

// ---------- 菜单栏图标 ----------
//
// 窗口开在单独的进程里（见下面“窗口”）：界面和 WebKit 用过的内存，系统不会还给还在运行的程序，
// 关窗口时整个进程结束，才一点不剩。后台这个进程里只有菜单栏图标，从不碰窗口和网页。

@interface CBill : NSObject <NSApplicationDelegate, UNUserNotificationCenterDelegate>
@property(strong) NSStatusItem *bar;
@property(strong) NSMenuItem *line1, *line2, *open, *quit;
@property(copy) NSString *tip;
@property(strong) NSDictionary *words;
@end

static CBill *me;

@implementation CBill

- (NSString *)word:(NSString *)k { return self.words[k] ?: k; }

- (void)applicationDidFinishLaunching:(NSNotification *)n {
	self.bar = [NSStatusBar.systemStatusBar statusItemWithLength:NSSquareStatusItemLength];
	NSImage *i = [NSImage imageWithSystemSymbolName:@"internaldrive" accessibilityDescription:@"Disk Ledger"];
	i.template = YES;
	self.bar.button.image = i;
	NSMenu *m = [NSMenu new];
	m.autoenablesItems = NO;
	self.line1 = [m addItemWithTitle:@"" action:nil keyEquivalent:@""];
	self.line2 = [m addItemWithTitle:@"" action:nil keyEquivalent:@""];
	self.line1.enabled = self.line2.enabled = NO;
	[m addItem:NSMenuItem.separatorItem];
	self.open = [m addItemWithTitle:@"" action:@selector(show:) keyEquivalent:@""];
	self.quit = [m addItemWithTitle:@"" action:@selector(leave:) keyEquivalent:@""];
	self.open.target = self.quit.target = self;
	self.bar.menu = m;
	[self name];
	if (NSBundle.mainBundle.bundleIdentifier) // 不在 .app 里跑的时候，用不了通知
		UNUserNotificationCenter.currentNotificationCenter.delegate = self;
	goMenu(0);
}

// 菜单最上面那两行：还剩多少、今天少了多少
- (void)hint {
	NSArray<NSString *> *l = [self.tip componentsSeparatedByString:@"\n"];
	self.line1.title = l.count > 0 ? l[0] : @"";
	self.line2.title = l.count > 1 ? l[1] : @"";
	self.line1.hidden = self.line2.hidden = l.count < 2;
	self.bar.button.toolTip = self.tip ?: [self word:@"name"];
}

// 换语言时重新写一遍
- (void)name {
	self.open.title = [self word:@"open"];
	self.quit.title = [self word:@"quit"];
	[self hint];
}

- (void)show:(id)x { goMenu(1); }
- (void)leave:(id)x { goMenu(2); }

- (BOOL)applicationShouldHandleReopen:(NSApplication *)app hasVisibleWindows:(BOOL)v {
	goMenu(1);
	return NO;
}

- (NSApplicationTerminateReply)applicationShouldTerminate:(NSApplication *)app { // 关机、注销：先存盘
	goMenu(3);
	return NSTerminateNow;
}

- (void)userNotificationCenter:(UNUserNotificationCenter *)c didReceiveNotificationResponse:(UNNotificationResponse *)r withCompletionHandler:(void (^)(void))done {
	goMenu(4);
	done();
}

- (void)userNotificationCenter:(UNUserNotificationCenter *)c willPresentNotification:(UNNotification *)n withCompletionHandler:(void (^)(UNNotificationPresentationOptions))done {
	done(UNNotificationPresentationOptionBanner | UNNotificationPresentationOptionList);
}

@end

static void on_main(void (^f)(void)) {
	if (NSThread.isMainThread)
		f();
	else
		dispatch_async(dispatch_get_main_queue(), f);
}

void mac_run(void) {
	@autoreleasepool {
		[NSApplication sharedApplication];
		if (!me)
			me = [CBill new];
		NSApp.delegate = me;
		[NSApp setActivationPolicy:NSApplicationActivationPolicyAccessory];
		[NSApp run];
	}
}

// 后台和窗口共用 bundle id，要把焦点交给实际开窗的进程。
void mac_focus_window(int pid) {
	on_main(^{
		if (@available(macOS 14.0, *)) {
			NSRunningApplication *window = [NSRunningApplication runningApplicationWithProcessIdentifier:pid];
			if (window) {
				if (NSApp.active)
					[NSApp yieldActivationToApplication:window];
				[window activateWithOptions:0];
			}
		}
	});
}

void mac_stop(void) {
	on_main(^{
		[NSApp stop:nil]; // 再塞一个空事件，stop 才会生效
		[NSApp postEvent:[NSEvent otherEventWithType:NSEventTypeApplicationDefined location:NSZeroPoint modifierFlags:0 timestamp:0 windowNumber:0 context:nil subtype:0 data1:0 data2:0] atStart:YES];
	});
}

// 下面几个是 Go 的线程来调的，那边没有人替它收拾临时对象，所以每个都要自己带上 @autoreleasepool

static NSDictionary *dict(const char *s) { return [NSJSONSerialization JSONObjectWithData:[str(s) dataUsingEncoding:NSUTF8StringEncoding] options:0 error:nil]; }

void mac_words(const char *s) {
	@autoreleasepool {
		NSDictionary *d = dict(s);
		on_main(^{
			if (!me)
				me = [CBill new];
			me.words = d;
			if (me.bar)
				[me name];
		});
	}
}

void mac_tip(const char *text) {
	@autoreleasepool {
		NSString *t = str(text);
		on_main(^{
			if ([t isEqualToString:me.tip])
				return;
			me.tip = t;
			if (me.bar)
				[me hint];
		});
	}
}

void mac_notify(const char *title, const char *text) {
	@autoreleasepool {
		if (!NSBundle.mainBundle.bundleIdentifier)
			return;
		UNMutableNotificationContent *c = [UNMutableNotificationContent new];
		c.title = str(title);
		c.body = str(text);
		UNUserNotificationCenter *n = UNUserNotificationCenter.currentNotificationCenter;
		[n requestAuthorizationWithOptions:UNAuthorizationOptionAlert completionHandler:^(BOOL ok, NSError *e) {
			if (ok)
				[n addNotificationRequest:[UNNotificationRequest requestWithIdentifier:@"cbill" content:c trigger:nil] withCompletionHandler:nil];
		}];
	}
}

// ---------- 窗口（单独的进程） ----------

@interface CBillView : WKWebView
@end
@implementation CBillView
- (void)willOpenMenu:(NSMenu *)menu withEvent:(NSEvent *)event {
	for (NSMenuItem *i in menu.itemArray.copy) // 只留复制、粘贴这些
		if ([i.identifier isEqualToString:@"WKMenuItemIdentifierReload"] || [i.identifier isEqualToString:@"WKMenuItemIdentifierInspectElement"] || [i.identifier isEqualToString:@"WKMenuItemIdentifierGoBack"])
			[menu removeItem:i];
}
@end

@interface CBillWindow : NSObject <NSApplicationDelegate, NSWindowDelegate, WKNavigationDelegate, WKScriptMessageHandler, UNUserNotificationCenterDelegate>
@property(strong) NSWindow *win;
@property(strong) CBillView *web;
@property(copy) NSString *url, *origin;
@property(strong) NSDictionary *words;
@property BOOL dark;
@end

static CBillWindow *pane;

static NSColor *hex(NSString *s) {
	unsigned v = 0;
	if (s.length != 7 || ![[NSScanner scannerWithString:[s substringFromIndex:1]] scanHexInt:&v])
		return nil;
	return [NSColor colorWithSRGBRed:(v >> 16 & 255) / 255.0 green:(v >> 8 & 255) / 255.0 blue:(v & 255) / 255.0 alpha:1];
}

@implementation CBillWindow

- (NSString *)word:(NSString *)k { return self.words[k] ?: k; }

- (void)name {
	self.win.title = [self word:@"name"];
	NSMenu *top = [NSMenu new];
	NSMenu *(^add)(NSString *) = ^(NSString *title) {
		NSMenu *s = [[NSMenu alloc] initWithTitle:title];
		[top addItemWithTitle:title action:nil keyEquivalent:@""].submenu = s;
		return s;
	};
	NSMenu *a = add([self word:@"name"]);
	[a addItemWithTitle:[self word:@"hide"] action:@selector(hide:) keyEquivalent:@"h"];
	[a addItem:NSMenuItem.separatorItem];
	[a addItemWithTitle:[self word:@"quit"] action:@selector(leave:) keyEquivalent:@"q"].target = self;
	NSMenu *e = add([self word:@"edit"]);
	[e addItemWithTitle:[self word:@"undo"] action:@selector(undo:) keyEquivalent:@"z"];
	[e addItem:NSMenuItem.separatorItem];
	[e addItemWithTitle:[self word:@"cut"] action:@selector(cut:) keyEquivalent:@"x"];
	[e addItemWithTitle:[self word:@"copy"] action:@selector(copy:) keyEquivalent:@"c"];
	[e addItemWithTitle:[self word:@"paste"] action:@selector(paste:) keyEquivalent:@"v"];
	[e addItemWithTitle:[self word:@"all"] action:@selector(selectAll:) keyEquivalent:@"a"];
	NSMenu *w = add([self word:@"window"]);
	[w addItemWithTitle:[self word:@"min"] action:@selector(performMiniaturize:) keyEquivalent:@"m"];
	[w addItemWithTitle:[self word:@"close"] action:@selector(performClose:) keyEquivalent:@"w"];
	NSApp.mainMenu = top;
	NSApp.windowsMenu = w;
}

- (void)leave:(id)x { goPane(1); }

- (void)front {
	[self.win deminiaturize:nil];
	[self.win makeKeyAndOrderFront:nil];
	[self.win orderFrontRegardless];
	[NSApp activateIgnoringOtherApps:YES];
	if (@available(macOS 14.0, *))
		goPane(3);
}

- (void)applicationDidFinishLaunching:(NSNotification *)n {
	if (NSBundle.mainBundle.bundleIdentifier) // 点了通知，系统可能来找这个进程，转告后台那个
		UNUserNotificationCenter.currentNotificationCenter.delegate = self;
	NSURL *u = [NSURL URLWithString:self.url];
	self.origin = [NSString stringWithFormat:@"%@://%@:%@/", u.scheme, u.host, u.port];
	self.win = [[NSWindow alloc] initWithContentRect:NSMakeRect(0, 0, 1200, 800) styleMask:NSWindowStyleMaskTitled | NSWindowStyleMaskClosable | NSWindowStyleMaskMiniaturizable | NSWindowStyleMaskResizable backing:NSBackingStoreBuffered defer:NO];
	self.win.releasedWhenClosed = NO;
	self.win.delegate = self;
	self.win.titlebarAppearsTransparent = YES;
	self.win.contentMinSize = NSMakeSize(900, 600);
	self.win.tabbingMode = NSWindowTabbingModeDisallowed;
	[self name];
	[self paint:self.dark rail:nil];
	WKWebViewConfiguration *c = [WKWebViewConfiguration new];
	c.websiteDataStore = WKWebsiteDataStore.nonPersistentDataStore; // 页面什么都不留在硬盘上
	[c.userContentController addScriptMessageHandler:self name:@"cbill"];
	self.web = [[CBillView alloc] initWithFrame:self.win.contentView.bounds configuration:c];
	self.web.autoresizingMask = NSViewWidthSizable | NSViewHeightSizable;
	self.web.navigationDelegate = self;
	self.web.underPageBackgroundColor = self.win.backgroundColor;
	[self.web setValue:@NO forKey:@"drawsBackground"];
	[self.win.contentView addSubview:self.web];
	[self.web loadRequest:[NSURLRequest requestWithURL:u]];
	[self.win center];
	[self.win setFrameAutosaveName:@"cbill"];
	[self.win makeFirstResponder:self.web];
	// 等本轮启动通知发完，系统才能按进程号找到这个窗口。
	dispatch_async(dispatch_get_main_queue(), ^{ [self front]; });
}

- (void)paint:(BOOL)dark rail:(NSColor *)c {
	self.win.appearance = [NSAppearance appearanceNamed:dark ? NSAppearanceNameDarkAqua : NSAppearanceNameAqua];
	self.win.backgroundColor = c ?: [NSColor colorWithSRGBRed:dark ? .085 : .89 green:dark ? .1 : .91 blue:dark ? .095 : .895 alpha:1];
}

- (void)windowWillClose:(NSNotification *)n {
	[NSUserDefaults.standardUserDefaults synchronize]; // 窗口的大小和位置记下来
	goPane(0);
}

- (BOOL)applicationShouldHandleReopen:(NSApplication *)app hasVisibleWindows:(BOOL)v {
	[self front];
	return NO;
}

// 在程序坞里点“退出”是要整个退出；关机、注销时系统会分别通知两个进程，这边只管自己走
- (NSApplicationTerminateReply)applicationShouldTerminate:(NSApplication *)app {
	NSAppleEventDescriptor *e = NSAppleEventManager.sharedAppleEventManager.currentAppleEvent;
	if (e && ![e attributeDescriptorForKeyword:kAEQuitReason]) {
		goPane(1);
		return NSTerminateCancel;
	}
	return NSTerminateNow;
}

- (void)userContentController:(WKUserContentController *)u didReceiveScriptMessage:(WKScriptMessage *)m {
	if (![m.body isKindOfClass:NSString.class])
		return;
	NSArray<NSString *> *p = [m.body componentsSeparatedByString:@" "];
	if ([p[0] isEqualToString:@"look"] && p.count > 2)
		[self paint:[p[1] isEqualToString:@"1"] rail:hex(p[2])];
}

// 只许待在自己这一页
- (void)webView:(WKWebView *)v decidePolicyForNavigationAction:(WKNavigationAction *)a decisionHandler:(void (^)(WKNavigationActionPolicy))done {
	done([a.request.URL.absoluteString hasPrefix:self.origin] && a.targetFrame ? WKNavigationActionPolicyAllow : WKNavigationActionPolicyCancel);
}

- (void)webViewWebContentProcessDidTerminate:(WKWebView *)v { [v reload]; }

- (void)userNotificationCenter:(UNUserNotificationCenter *)c didReceiveNotificationResponse:(UNNotificationResponse *)r withCompletionHandler:(void (^)(void))done {
	goPane(2);
	done();
}

@end

void mac_window(const char *url, int dark, const char *words) {
	@autoreleasepool {
		[NSApplication sharedApplication];
		pane = [CBillWindow new];
		pane.url = str(url), pane.dark = dark, pane.words = dict(words);
		NSApp.delegate = pane;
		[NSApp setActivationPolicy:NSApplicationActivationPolicyRegular];
		[NSApp run];
	}
}

void mac_front(void) {
	on_main(^{ [pane front]; });
}

void mac_rename_pane(const char *words) {
	@autoreleasepool {
		NSDictionary *d = dict(words);
		on_main(^{
			pane.words = d;
			[pane name];
		});
	}
}
