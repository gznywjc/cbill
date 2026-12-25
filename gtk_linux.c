// Linux 上的软件窗口：用系统自带的 GTK 和 WebKit。运行时才去找它们，没有也不影响记账。
// 只在单独的窗口进程里用；窗口一关，这个进程就没了，内存全部还回去。

#include <dlfcn.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>

typedef void *p;
typedef int (*cb_io)(int fd, int cond, p data);

static struct {
	int (*init)(p, p);
	p (*window)(int);
	void (*size)(p, int, int);
	void (*title)(p, const char *);
	void (*add)(p, p);
	void (*show)(p);
	void (*present)(p);
	void (*loop)(void);
	void (*quit)(void);
	void (*icon)(const char *);
	void (*request)(p, int, int);
	p (*settings)(void);
	void (*set)(p, const char *, ...);
	unsigned long (*connect)(p, const char *, p, p, p, int);
	unsigned (*fd)(int, int, cb_io, p);
	void (*prg)(const char *);
	void (*app)(const char *);
	void (*unref)(p);
	void (*release)(p);
	p (*context)(void);
	p (*view)(p);
	p (*manager)(p);
	int (*handler)(p, const char *);
	void (*load)(p, const char *);
	p (*viewset)(p);
	p (*jsval)(p);
	char *(*jsstr)(p);
	int (*isstr)(p);
	p (*action)(p);
	p (*request_of)(p);
	const char *(*uri)(p);
	void (*ignore)(p);
	void (*background)(p, const double *);
} g;

static p win, web;
static char origin[128], names[2][128];

static void look(const char *s) {
	if (strncmp(s, "lang ", 5) == 0) {
		g.title(win, names[strcmp(s + 5, "en") == 0]);
	} else if (strncmp(s, "look ", 5) == 0) {
		g.set(g.settings(), "gtk-application-prefer-dark-theme", s[5] == '1', NULL);
	}
}

static void on_message(p manager, p result, p data) {
	p v = g.jsval(result);
	if (v && g.isstr(v)) {
		char *s = g.jsstr(v);
		look(s);
		g.release(s);
	}
}

static void on_destroy(p w, p data) { g.quit(); }

// 只许待在自己这一页；别的链接由程序交给平时的浏览器打开
static int on_policy(p view, p decision, int kind, p data) {
	if (kind == 2) // 对内容的回应，不是换页面
		return 0;
	const char *u = g.uri(g.request_of(g.action(decision)));
	if (u && strncmp(u, origin, strlen(origin)) == 0 && kind == 0)
		return 0;
	g.ignore(decision);
	return 1;
}

static int on_menu(p view, p menu, p event, p hit, p data) { return 1; }

// 主程序从标准输入说话：show 是把窗口带到前面；那头关了，就跟着关
static int on_input(int fd, int cond, p data) {
	char b[256];
	ssize_t n = read(fd, b, sizeof b);
	if (n <= 0) {
		g.quit();
		return 0;
	}
	g.present(win);
	return 1;
}

static p open_any(const char **l) {
	for (; *l; l++) {
		p h = dlopen(*l, RTLD_NOW | RTLD_GLOBAL);
		if (h)
			return h;
	}
	return NULL;
}

// GTK 和 WebKit 开窗口前都要问一声读屏服务在哪，问不到就干等，加起来能等一分钟。
// 先自己问一次，两秒没有回音就说明它卡住了，这次不等它；答得上来的（读屏软件在用的）照常
static void ask_reader(p gtk) {
	p (*bus)(int, p, p) = dlsym(gtk, "g_bus_get_sync");
	p (*call)(p, const char *, const char *, const char *, const char *, p, p, int, int, p, p) = dlsym(gtk, "g_dbus_connection_call_sync");
	int (*is)(p, unsigned, int) = dlsym(gtk, "g_error_matches");
	unsigned (*io)(void) = dlsym(gtk, "g_io_error_quark");
	void (*done)(p) = dlsym(gtk, "g_variant_unref"), (*clear)(p) = dlsym(gtk, "g_clear_error");
	if (!bus || !call || !is || !io || !done || !clear)
		return;
	p c = bus(2, NULL, NULL), e = NULL; // 2 是用户自己的那条
	if (!c)
		return;
	p r = call(c, "org.a11y.Bus", "/org/a11y/bus", "org.a11y.Bus", "GetAddress", NULL, NULL, 0, 2000, NULL, &e);
	if (r) {
		done(r);
	} else if (is(e, io(), 24)) { // 24 是等到了时间
		setenv("NO_AT_BRIDGE", "1", 1);
		setenv("AT_SPI_BUS_ADDRESS", "unix:path=/nonexistent", 1);
	}
	clear(&e);
	g.unref(c);
}

int cbill_window(const char *url, const char *zh, const char *en, int english, int dark, const char *icon) {
	const char *gtk[] = {"libgtk-3.so.0", NULL}, *wk[] = {"libwebkit2gtk-4.1.so.0", "libwebkit2gtk-4.0.so.37", NULL};
	p a = open_any(gtk), b = open_any(wk);
	if (!a || !b)
		return 3;
#define F(h, f, n) if (!(*(p *)&g.f = dlsym(h, n))) return 3;
	F(a, init, "gtk_init_check") F(a, window, "gtk_window_new") F(a, size, "gtk_window_set_default_size") F(a, title, "gtk_window_set_title")
	F(a, add, "gtk_container_add") F(a, show, "gtk_widget_show_all") F(a, present, "gtk_window_present") F(a, loop, "gtk_main") F(a, quit, "gtk_main_quit")
	F(a, icon, "gtk_window_set_default_icon_name") F(a, request, "gtk_widget_set_size_request") F(a, settings, "gtk_settings_get_default")
	F(a, set, "g_object_set") F(a, connect, "g_signal_connect_data") F(a, fd, "g_unix_fd_add") F(a, prg, "g_set_prgname") F(a, app, "g_set_application_name")
	F(a, unref, "g_object_unref") F(a, release, "g_free")
	F(b, context, "webkit_web_context_new_ephemeral") F(b, view, "webkit_web_view_new_with_context") F(b, manager, "webkit_web_view_get_user_content_manager")
	F(b, handler, "webkit_user_content_manager_register_script_message_handler") F(b, load, "webkit_web_view_load_uri") F(b, viewset, "webkit_web_view_get_settings")
	F(b, jsval, "webkit_javascript_result_get_js_value") F(b, jsstr, "jsc_value_to_string") F(b, isstr, "jsc_value_is_string")
	F(b, action, "webkit_navigation_policy_decision_get_navigation_action") F(b, request_of, "webkit_navigation_action_get_request") F(b, uri, "webkit_uri_request_get_uri")
	F(b, ignore, "webkit_policy_decision_ignore") F(b, background, "webkit_web_view_set_background_color")

	const char *s = strstr(url, "://");
	const char *e = s ? strchr(s + 3, '/') : NULL;
	if (!e || e - url >= (long)sizeof origin - 1)
		return 2;
	memcpy(origin, url, e - url + 1);
	strncpy(names[0], zh, sizeof names[0] - 1);
	strncpy(names[1], en, sizeof names[1] - 1);

	g.prg("cbill");
	g.app(names[english]);
	ask_reader(a);
	if (!g.init(NULL, NULL))
		return 3;
	int (*from_file)(const char *, p) = dlsym(a, "gtk_window_set_default_icon_from_file");
	if (!from_file || !icon[0] || !from_file(icon, NULL))
		g.icon("cbill");
	g.set(g.settings(), "gtk-application-prefer-dark-theme", dark, NULL);
	win = g.window(0);
	g.title(win, names[english]);
	g.size(win, 1200, 800);
	p ctx = g.context();
	void (*proxy)(p, int, p) = dlsym(b, "webkit_web_context_set_network_proxy_settings");
	if (proxy) // 只连自己这台电脑，不走代理。不然给系统设了代理的人，窗口里只有一句“连不上代理”
		proxy(ctx, 1, NULL);
	web = g.view(ctx);
	double shade[4] = {dark ? .085 : .965, dark ? .085 : .96, dark ? .09 : .95, 1}; // 页面出来以前先垫个底色，不闪白
	g.background(web, shade);
	g.request(web, 900, 600);
	p m = g.manager(web);
	g.connect(m, "script-message-received::cbill", on_message, NULL, NULL, 0);
	g.handler(m, "cbill");
	g.connect(web, "decide-policy", on_policy, NULL, NULL, 0);
	g.connect(web, "context-menu", on_menu, NULL, NULL, 0);
	g.connect(win, "destroy", on_destroy, NULL, NULL, 0);
	g.set(g.viewset(web), "enable-developer-extras", 0, "enable-page-cache", 0, "enable-webgl", 0, NULL);
	g.fd(0, 1 | 16, on_input, NULL);
	g.add(win, web);
	g.load(web, url);
	g.show(win);
	g.loop();
	return 0;
}
