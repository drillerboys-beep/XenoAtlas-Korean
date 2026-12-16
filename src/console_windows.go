//go:build windows

package main

import (
	"os"
	"syscall"
)

// 윈도우 콘솔에서 한글이 깨지지 않게 UTF-8로 바꾼다
func consoleSetup() {
	k := syscall.NewLazyDLL("kernel32.dll")
	k.NewProc("SetConsoleOutputCP").Call(65001)
	k.NewProc("SetConsoleCP").Call(65001)
}

func interactive() bool {
	for _, a := range os.Args[1:] {
		if a == "--no-pause" {
			return false
		}
	}
	return true
}
