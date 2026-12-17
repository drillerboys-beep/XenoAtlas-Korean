//go:build windows

package main

import (
	"bufio"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"unsafe"
)

// 이 프로그램은 창 프로그램(-H windowsgui)으로 빌드한다: 더블클릭해도 검은 창이 뜨지 않는다.
// 보여 줄 것이 있을 때(설치, 업데이트 뒤 다시 만들기)만 needConsole 로 창을 열고, 다 쓰면 dropConsole 로 닫는다.
// cmd·.bat 에서 불렸으면 그 창에 그대로 쓴다. (콘솔 프로그램으로 빌드해도 그대로 동작한다.)

var (
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	user32   = syscall.NewLazyDLL("user32.dll")
	// 0 = 창 없음, 1 = 원래 있던 창(콘솔 빌드·cmd·.bat), 2 = 우리가 연 창
	conState int
)

func conReopen() {
	if f, err := os.OpenFile("CONOUT$", os.O_RDWR, 0); err == nil {
		os.Stdout, os.Stderr = f, f
	}
	if f, err := os.OpenFile("CONIN$", os.O_RDWR, 0); err == nil {
		os.Stdin = f
		in = bufio.NewReader(f)
	}
	// 한글이 깨지지 않게 UTF-8
	kernel32.NewProc("SetConsoleOutputCP").Call(65001)
	kernel32.NewProc("SetConsoleCP").Call(65001)
}

func consoleSetup() {
	if w, _, _ := kernel32.NewProc("GetConsoleWindow").Call(); w != 0 {
		// 콘솔 프로그램으로 빌드된 경우
		conState = 1
		kernel32.NewProc("SetConsoleOutputCP").Call(65001)
		kernel32.NewProc("SetConsoleCP").Call(65001)
		return
	}
	const attachParent = ^uintptr(0) // ATTACH_PARENT_PROCESS
	if r, _, _ := kernel32.NewProc("AttachConsole").Call(attachParent); r != 0 {
		conState = 1
		conReopen()
	}
}

// needConsole: 보여 줄 것이 생겼을 때 창을 연다(이미 있으면 그대로)
func needConsole() {
	if conState != 0 {
		return
	}
	if r, _, _ := kernel32.NewProc("AllocConsole").Call(); r == 0 {
		return
	}
	conState = 2
	conReopen()
	t, _ := syscall.UTF16PtrFromString("제노기어스 아틀라스 한국어 패치")
	kernel32.NewProc("SetConsoleTitleW").Call(uintptr(unsafe.Pointer(t)))
}

// dropConsole: needConsole 로 연 창을 닫는다(게임을 하는 동안 검은 창이 남지 않게)
func dropConsole() {
	if conState != 2 {
		return
	}
	null, _ := os.OpenFile(os.DevNull, os.O_RDWR, 0)
	old := os.Stdout
	oldIn := os.Stdin
	os.Stdout, os.Stderr, os.Stdin = null, null, null
	in = bufio.NewReader(null)
	old.Close()
	oldIn.Close()
	kernel32.NewProc("FreeConsole").Call()
	conState = 0
}

func hasConsole() bool { return conState != 0 }

// 끝에 「엔터를 누르면 닫힙니다」를 물을지: 창이 있을 때만
func interactive() bool {
	for _, a := range os.Args[1:] {
		if a == "--no-pause" {
			return false
		}
	}
	return conState != 0
}

const (
	mbOK          = 0x0
	mbOKCancel    = 0x1
	mbYesNoCancel = 0x3
	mbYesNo       = 0x4
	mbIconWarn    = 0x30
	mbIconInfo    = 0x40
	idOK          = 1
	idCancel      = 2
	idYes         = 6
	idNo          = 7
)

// msgBox: 안내 창(맨 위에). 돌려주는 값은 누른 버튼(idOK 등)
func msgBox(text string, flags uintptr) int {
	t, _ := syscall.UTF16PtrFromString(text)
	c, _ := syscall.UTF16PtrFromString("제노기어스 아틀라스 한국어 패치")
	const topmost, setForeground = 0x40000, 0x10000
	r, _, _ := user32.NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(t)), uintptr(unsafe.Pointer(c)), flags|topmost|setForeground)
	return int(r)
}

// hideChild: 창 없는 프로그램에서 도구(taskkill 등)를 부를 때 검은 창이 번쩍이지 않게
func hideChild(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
}

type procInfo struct {
	pid  int
	name string // 소문자 실행 파일 이름
}

func procList() []procInfo {
	snap, err := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil
	}
	defer syscall.CloseHandle(snap)
	var e syscall.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	var out []procInfo
	for err = syscall.Process32First(snap, &e); err == nil; err = syscall.Process32Next(snap, &e) {
		out = append(out, procInfo{int(e.ProcessID), strings.ToLower(syscall.UTF16ToString(e.ExeFile[:]))})
	}
	return out
}

// procPath: 프로세스의 실행 파일 전체 경로(못 얻으면 "")
func procPath(pid int) string {
	const queryLimited = 0x1000
	h, err := syscall.OpenProcess(queryLimited, false, uint32(pid))
	if err != nil {
		return ""
	}
	defer syscall.CloseHandle(h)
	buf := make([]uint16, 1024)
	n := uint32(len(buf))
	if r, _, _ := kernel32.NewProc("QueryFullProcessImageNameW").Call(uintptr(h), 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n))); r == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf[:n])
}

// procsNamed: 게임 폴더에서 도는 name(예: xenoatlas.exe) 프로세스들
func procsNamed(game, name string) []int {
	var out []int
	me := os.Getpid()
	for _, p := range procList() {
		if p.pid == me || p.name != name {
			continue
		}
		if q := procPath(p.pid); q != "" && !strings.EqualFold(filepath.Dir(q), filepath.Clean(game)) {
			continue // 다른 폴더의 같은 이름
		}
		out = append(out, p.pid)
	}
	return out
}

// askClose: 창 닫기(X)와 같은 요청을 보낸다. 강제로 끝내지 않는다.
func askClose(pid int) {
	c := exec.Command("taskkill", "/PID", strconv.Itoa(pid))
	hideChild(c)
	c.Run()
}

func openURL(url string) {
	c := exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	hideChild(c)
	c.Start()
}

// detach: 설치가 끝난 뒤 실행기를 따로 켠다(이 창이 닫혀도 계속 돈다)
func detach(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x00000008 | 0x00000200} // DETACHED_PROCESS | CREATE_NEW_PROCESS_GROUP
}
