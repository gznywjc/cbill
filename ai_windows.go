package main

import (
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"
	"syscall"
	"unsafe"
)

// 密钥用 Windows 自带的加密保存：只有这台电脑上的这个用户能解开

var (
	crypt32    = syscall.NewLazyDLL("crypt32.dll")
	pProtect   = crypt32.NewProc("CryptProtectData")
	pUnprotect = crypt32.NewProc("CryptUnprotectData")
	pLocalFree = k32.NewProc("LocalFree")
)

type blob struct {
	n uint32
	p *byte
}

func dpapi(f *syscall.LazyProc, in []byte) ([]byte, error) {
	if len(in) == 0 {
		return nil, errors.New("空的")
	}
	a, out := blob{uint32(len(in)), &in[0]}, blob{}
	if r, _, e := f.Call(uintptr(unsafe.Pointer(&a)), 0, 0, 0, 0, 1, uintptr(unsafe.Pointer(&out))); r == 0 {
		return nil, e
	}
	defer pLocalFree.Call(uintptr(unsafe.Pointer(out.p)))
	return append([]byte(nil), unsafe.Slice(out.p, out.n)...), nil
}

func seal(b []byte) ([]byte, error)   { return dpapi(pProtect, b) }
func unseal(b []byte) ([]byte, error) { return dpapi(pUnprotect, b) }

// 跟随系统的代理设置，和浏览器走同一条路；本机和局域网地址不走代理
func systemProxy(r *http.Request) (*url.URL, error) {
	h := r.URL.Hostname()
	if ip := net.ParseIP(h); h == "localhost" || ip != nil && (ip.IsLoopback() || ip.IsPrivate()) {
		return nil, nil
	}
	k := regOpen(syscall.HKEY_CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Internet Settings`)
	defer k.close()
	if on, _ := k.num("ProxyEnable"); on != 1 {
		return http.ProxyFromEnvironment(r)
	}
	return pickProxy(k.str("ProxyServer"), k.str("ProxyOverride"), h)
}

// "127.0.0.1:7890" 或 "http=a:1;https=b:2"；例外名单里的不走
func pickProxy(server, except, host string) (*url.URL, error) {
	for _, x := range strings.Split(except, ";") {
		x = strings.ToLower(strings.TrimSpace(x))
		if x == strings.ToLower(host) || strings.HasPrefix(x, "*") && len(x) > 1 && strings.HasSuffix(strings.ToLower(host), x[1:]) || strings.HasSuffix(x, "*") && len(x) > 1 && strings.HasPrefix(strings.ToLower(host), x[:len(x)-1]) {
			return nil, nil
		}
	}
	if strings.Contains(server, "=") {
		all := map[string]string{}
		for _, x := range strings.Split(server, ";") {
			a, b, _ := strings.Cut(x, "=")
			all[strings.ToLower(strings.TrimSpace(a))] = strings.TrimSpace(b)
		}
		if server = all["https"]; server == "" {
			if server = all["http"]; server == "" && all["socks"] != "" {
				server = "socks5://" + all["socks"]
			}
		}
	}
	if server == "" {
		return nil, nil
	}
	if !strings.Contains(server, "://") {
		server = "http://" + server
	}
	return url.Parse(server)
}
