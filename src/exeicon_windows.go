//go:build windows

package main

import (
	"fmt"
	"runtime"
	"syscall"
	"unsafe"
)

// setExeIcon: 실행 파일 dst 에 아이콘(그룹 + 그림들)을 넣는다(윈도우 UpdateResource).
func setExeIcon(dst string, ic *peIcons) error {
	k := syscall.NewLazyDLL("kernel32.dll")
	begin, upd, end := k.NewProc("BeginUpdateResourceW"), k.NewProc("UpdateResourceW"), k.NewProc("EndUpdateResourceW")
	p, err := syscall.UTF16PtrFromString(dst)
	if err != nil {
		return err
	}
	h, _, e := begin.Call(uintptr(unsafe.Pointer(p)), 0)
	if h == 0 {
		return fmt.Errorf("BeginUpdateResource: %v", e)
	}
	fail := func(what string, e error) error {
		end.Call(h, 1) // 버림
		return fmt.Errorf("%s: %v", what, e)
	}
	for id, b := range ic.icons {
		if len(b) == 0 {
			continue
		}
		if r, _, e := upd.Call(h, rtIcon, uintptr(id), uintptr(ic.lang), uintptr(unsafe.Pointer(&b[0])), uintptr(len(b))); r == 0 {
			return fail("UpdateResource(아이콘)", e)
		}
		runtime.KeepAlive(b)
	}
	name := uintptr(ic.groupName)
	var np *uint16
	if ic.groupStr != "" {
		if np, err = syscall.UTF16PtrFromString(ic.groupStr); err != nil {
			return fail("그룹 이름", err)
		}
		name = uintptr(unsafe.Pointer(np))
	}
	g := ic.group
	if r, _, e := upd.Call(h, rtGroupIcon, name, uintptr(ic.lang), uintptr(unsafe.Pointer(&g[0])), uintptr(len(g))); r == 0 {
		return fail("UpdateResource(그룹)", e)
	}
	runtime.KeepAlive(np)
	runtime.KeepAlive(g)
	if r, _, e := end.Call(h, 0); r == 0 {
		return fmt.Errorf("EndUpdateResource: %v", e)
	}
	return nil
}
