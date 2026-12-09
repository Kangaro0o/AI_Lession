//go:build windows

package main

import "syscall"

// The Chinese console messages are UTF-8; switch the Windows console code page
// so cmd.exe shows them correctly (the original Python build did the same).
func init() {
	kernel32 := syscall.NewLazyDLL("kernel32.dll")
	kernel32.NewProc("SetConsoleOutputCP").Call(65001)
	kernel32.NewProc("SetConsoleCP").Call(65001)
}
