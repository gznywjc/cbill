#pragma once
#include <stdlib.h>

// 返回 char* 的都是新分配的，用完要 free；多个值的用 JSON
char *mac_lang(void);
char *mac_app(const char *path);
char *mac_running(void);
char *mac_trash(const char *path, char **err);
void *mac_icon(int kind, const char *what, int *len);
char *mac_from(const char *path);
void mac_reveal(const char *path);
int mac_open(const char *url);
int mac_dark(void);
char *mac_proxy(void);

int mac_watch(void);
struct mac_io { int pid, up; unsigned long long born, wrote; };
int mac_tally(struct mac_io *out, int max); // 自己名下的每个程序，从启动到现在写了多少
char *mac_writing(int pid);                 // 它正开着在写的文件，一行一个
char *mac_pidpath(int pid);
char *mac_args(int pid, int *up); // 命令行，一行一项
int mac_behind(int pid);          // 系统部件是替哪个软件干活的
char *mac_tag(const char *path);
long long mac_footprint(void);
void mac_quiet(int thread);
// 看一个文件夹：直接放在里面的文件一共占多少、几个，里面有哪些文件夹（编号 4 字节，长度 2 字节，名字）
int mac_look(const char *path, const int *devs, long long *size, int *files, char **dirs, int *len);

// 搬到别的盘
int mac_rename(const char *from, const char *to);      // 有同名的就报错
int mac_flush(const char *path);                       // 让整块硬盘把写过的都真正放好
void mac_uncached(int fd);
int mac_dress(int from, int to);                       // 附加信息、共享权限、标记、时间照着配上
char *mac_extras(int fd, int *len, int *err);          // 附加信息和共享权限，排好序拼在一起
int mac_inside(const char *dir, int *pids, int max, double limit); // 谁正用着这个文件夹里的东西
char *mac_volume(const char *path);                    // 硬盘自己的编号，换行，名字
char *mac_same(const char *name);                      // 名字统一写法：同一个 é 有两种存法
int mac_synced(const char *path);                      // 在 iCloud 里
void mac_calm(int on);

void mac_run(void);
void mac_focus_window(int pid);
void mac_stop(void);
void mac_words(const char *json);
void mac_tip(const char *text);
void mac_notify(const char *title, const char *text);

// 窗口那个进程里用的
void mac_window(const char *url, int dark, const char *words); // 一直到窗口关上
void mac_front(void);
void mac_rename_pane(const char *words);
void mac_giveback(void); // 分配器里攒着没用的，还给系统
