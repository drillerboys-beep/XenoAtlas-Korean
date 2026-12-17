//go:build !windows

package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
)

func consoleSetup() {}
func needConsole()  {}
func dropConsole()  {}
func hasConsole() bool {
	fi, err := os.Stdout.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}

func interactive() bool {
	for _, a := range os.Args[1:] {
		if a == "--no-pause" {
			return false
		}
	}
	fi, err := os.Stdin.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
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

// 시험용: 안내 창에 줄 답(쉼표로 여러 개, 차례로 씀)
var msgAnswers = strings.Split(os.Getenv("XA_MSG_ANSWERS"), ",")

// msgBox: 리눅스에는 안내 창이 없다. 글로 남기고, 답은 「나중에/그대로 두기」(시험 때는 XA_MSG_ANSWERS).
func msgBox(text string, flags uintptr) int {
	fmt.Println(text)
	if len(msgAnswers) > 0 && msgAnswers[0] != "" {
		n, _ := strconv.Atoi(msgAnswers[0])
		msgAnswers = msgAnswers[1:]
		return n
	}
	if flags&0xf == mbOK {
		return idOK
	}
	return idCancel
}

func hideChild(c *exec.Cmd) {}

type procInfo struct {
	pid  int
	name string
}

func procList() []procInfo {
	ents, err := os.ReadDir("/proc")
	if err != nil {
		return nil
	}
	var out []procInfo
	for _, e := range ents {
		pid, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		b, err := os.ReadFile("/proc/" + e.Name() + "/cmdline")
		if err != nil || len(b) == 0 {
			continue
		}
		// 첫 인자(실행 파일)만 본다: 스팀 reaper·프로톤처럼 명령줄에 게임 경로를 품은 부모 프로세스는 빼야 한다.
		// 스크립트로 켠 경우(bash 스크립트경로)는 둘째 인자가 실행 파일이다.
		parts := bytes.Split(b, []byte{0})
		// 프로톤에서는 첫 인자가 윈도우 경로(Z:\...\XenoAtlas_ko.exe)일 수 있다
		base := func(b []byte) string {
			s := strings.ReplaceAll(string(b), "\\", "/")
			return strings.ToLower(s[strings.LastIndex(s, "/")+1:])
		}
		name := base(parts[0])
		if (name == "bash" || name == "sh") && len(parts) > 1 {
			name = base(parts[1])
		}
		out = append(out, procInfo{pid, name})
	}
	return out
}

func procPath(pid int) string {
	p, err := os.Readlink("/proc/" + strconv.Itoa(pid) + "/exe")
	if err != nil {
		return ""
	}
	return p
}

func procsNamed(game, name string) []int {
	var out []int
	me := os.Getpid()
	for _, p := range procList() {
		if p.pid != me && p.name == name {
			out = append(out, p.pid)
		}
	}
	return out
}

func askClose(pid int) { syscall.Kill(pid, syscall.SIGTERM) }

func openURL(url string) {
	if p, err := exec.LookPath("xdg-open"); err == nil {
		exec.Command(p, url).Start()
	}
}

func detach(c *exec.Cmd) { c.SysProcAttr = &syscall.SysProcAttr{Setsid: true} }
