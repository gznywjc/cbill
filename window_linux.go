//go:build cgo

package main

/*
#cgo LDFLAGS: -ldl
#include <stdlib.h>
int cbill_window(const char *url, const char *zh, const char *en, int english, int dark, const char *icon);
*/
import "C"

func showWindow(url string, eng, dark bool, icon string) int {
	n := func(b bool) C.int {
		if b {
			return 1
		}
		return 0
	}
	return int(C.cbill_window(C.CString(url), C.CString(say.zh.Replace("C 盘账本")), C.CString(sayEnglish("C Drive Ledger")), n(eng), n(dark), C.CString(icon)))
}
