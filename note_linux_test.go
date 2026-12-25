package main

import "syscall"

func setNote(p, s string) { syscall.Setxattr(p, "user.cbill", []byte(s), 0) }

func getNote(p string) string {
	b := make([]byte, 100)
	n, err := syscall.Getxattr(p, "user.cbill", b)
	if err != nil {
		return ""
	}
	return string(b[:n])
}
