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
int mac_pids(const char *path, int *pids, int max);
char *mac_pidpath(int pid);
long long mac_footprint(void);
void mac_quiet(void);

void mac_run(void);
void mac_stop(void);
void mac_words(const char *json);
void mac_window(const char *url, int dark);
void mac_tip(const char *text);
void mac_notify(const char *title, const char *text);
