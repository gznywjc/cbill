//go:build linux && !cgo

package main

func showWindow(string, bool, bool, string) int { return 3 }
