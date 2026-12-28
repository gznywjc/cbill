package main

import (
	"os/exec"
	"strings"
)

func setNote(p, s string) { exec.Command("/usr/bin/xattr", "-w", "cbill.note", s, p).Run() }

func getNote(p string) string {
	b, err := exec.Command("/usr/bin/xattr", "-p", "cbill.note", p).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}
