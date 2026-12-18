//go:build !windows

package main

import "fmt"

func setExeIcon(dst string, ic *peIcons) error { return fmt.Errorf("윈도우에서만") }
