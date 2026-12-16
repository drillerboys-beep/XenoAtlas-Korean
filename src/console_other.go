//go:build !windows

package main

import "os"

func consoleSetup() {}

func interactive() bool {
	for _, a := range os.Args[1:] {
		if a == "--no-pause" {
			return false
		}
	}
	fi, err := os.Stdin.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}
