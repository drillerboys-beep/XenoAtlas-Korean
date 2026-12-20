package main

// 실행기(.bat / .sh / 스팀 시작 옵션)가 게임 앞뒤로 부르는 일
//
// XenoAtlas 공식 업데이트는 게임 폴더의 godot/... 아래에 「팩 안 이름과 같은 낱개 파일」이 있으면
// 게임이 팩 대신 그 파일을 읽게 되므로 업데이트를 거부한다(아무것도 바꾸지 않음).
// 그래서 한국어판이 원래 이름 그대로 써야 하는 그림(엔진이 이름을 정해 두고 읽는 패드 버튼 캡, 영문 글자판)은
// xenoatlas_ko 폴더에 보관해 두었다가 한국어판을 실행하는 동안만 제자리에 놓고, 게임이 끝나면 치운다.
// 또 공식 업데이트로 XenoAtlas.pck 가 바뀌면 다음 실행 때 한국어판 파일을 새 버전에 맞게 다시 만든다.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const koStore = "xenoatlas_ko"

type liveFile struct {
	Store string `json:"store"`
	Live  string `json:"live"`
}

type markInfo struct {
	Patch   string     `json:"patch"`
	Version string     `json:"version"`
	Build   string     `json:"build"`
	Source  string     `json:"source_pck"` // 한국어판을 만들 때의 XenoAtlas.pck (크기:SHA-256)
	Files   []string   `json:"files"`
	Live    []liveFile `json:"live"`
	Ending  string     `json:"ending_subs,omitempty"` // 엔딩자막.txt 의 SHA-256 (넣었을 때)
	// 패처가 한글패치(모드)를 넣은 데이터 폴더들. 사용자가 게임에서 그 모드를 지웠으면 다시 넣지 않는다.
	AutoMods []string `json:"auto_mods,omitempty"`
	// 한국어 모드가 이미 들어 있는 것을 확인한 데이터 폴더들(게임에서 직접 가져온 경우 포함).
	// 한 번 확인한 곳은 다시 손대지 않는다: 사용자가 나중에 모드를 지우거나 다른 언어를 골라도 되돌리지 않음.
	ModSeen []string `json:"mod_seen,omitempty"`
}

// 스팀 시작 옵션(--wrap)으로 프로톤에서 윈도우판을 켜는 중인지
var launchProton bool

// 실행기(.exe 더블클릭)로 도는 중인지: 창을 열어 두지 않으므로 「이 창을 닫지 마세요」 안내를 하지 않는다
var launcherExe bool

func readMark(game string) (markInfo, bool) {
	var m markInfo
	b, err := os.ReadFile(filepath.Join(game, markName))
	if err != nil {
		return m, false
	}
	if json.Unmarshal(b, &m) != nil {
		return m, false
	}
	return m, true
}

func writeMark(game string, m markInfo) {
	b, _ := json.MarshalIndent(m, "", " ")
	must(os.WriteFile(filepath.Join(game, markName), b, 0o644))
}

func fileSha(p string) string {
	f, err := os.Open(p)
	if err != nil {
		return ""
	}
	defer f.Close()
	h := sha256.New()
	n, _ := io.Copy(h, f)
	return fmt.Sprintf("%d:%s", n, hex.EncodeToString(h.Sum(nil)))
}

func pckSig(game string) string { return fileSha(filepath.Join(game, "XenoAtlas.pck")) }

// placeLive: 보관해 둔 그림을 제자리에 놓는다(같은 디스크면 하드 링크, 안 되면 복사)
func placeLive(game string, live []liveFile) int {
	n := 0
	for _, l := range live {
		src := filepath.Join(game, filepath.FromSlash(l.Store))
		dst := filepath.Join(game, filepath.FromSlash(l.Live))
		if !exists(src) {
			continue
		}
		if fileSha(dst) == fileSha(src) {
			n++
			continue
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			continue
		}
		os.Remove(dst)
		if os.Link(src, dst) != nil {
			b, err := os.ReadFile(src)
			if err != nil || os.WriteFile(dst, b, 0o644) != nil {
				continue
			}
		}
		n++
	}
	return n
}

// removeLive: 제자리에 놓았던 그림을 치운다. 보관본과 내용이 같은 것만 지운다(다른 파일은 건드리지 않음).
// 1.1.x 까지 원래 이름 위에 덮어 두었던 그림(패드 버튼 캡)도 한국어 패치가 만든 것이면 치운다.
func removeLive(game string, live []liveFile) int {
	n := 0
	for _, l := range live {
		dst := filepath.Join(game, filepath.FromSlash(l.Live))
		if !exists(dst) {
			continue
		}
		src := filepath.Join(game, filepath.FromSlash(l.Store))
		if exists(src) && fileSha(dst) != fileSha(src) && !strings.Contains(l.Live, "prompt_caps_") {
			continue
		}
		if os.Remove(dst) == nil {
			n++
		}
	}
	return n
}

func loadUI() uiDoc {
	var ui uiDoc
	must(json.Unmarshal(uiJSON, &ui))
	return ui
}

// launchPrep: 게임을 켜기 전에. 돌려주는 값 0 = 한국어판으로 켜도 됨, 2 = 한국어판을 쓸 수 없음(원래 게임으로).
func launchPrep(game, self string, quiet bool) (code int) {
	m, ok := readMark(game)
	if !ok {
		return 0 // 설치된 적 없음
	}
	ui := loadUI()
	if m.Source != "" && m.Source != pckSig(game) || !exists(filepath.Join(game, "XenoAtlas_ko.pck")) {
		fmt.Println("XenoAtlas가 새 버전으로 바뀌었습니다. 한국어판 파일을 새 버전에 맞게 다시 만듭니다(1분 안쪽)...")
		fmt.Println()
		ok := func() (ok bool) {
			defer func() {
				if r := recover(); r != nil {
					if s, isStop := r.(stop); isStop {
						fmt.Println("[멈춤] " + s.msg)
					} else {
						fmt.Printf("[오류] %v\n", r)
					}
					ok = false
				}
			}()
			install(game, self, true)
			return true
		}()
		if !ok {
			fmt.Println()
			fmt.Println("한국어판을 다시 만들지 못했습니다. 이번에는 원래 XenoAtlas로 켭니다.")
			fmt.Println("GitHub에서 새 한국어 패치가 나왔는지 확인해 주세요: https://github.com/drillerboys-beep/XenoAtlas-Korean/releases")
			removeLive(game, ui.Live)
			return 2
		}
		fmt.Println()
		fmt.Println("다시 만들었습니다.")
	}
	if _, sum := readEnding(game, true); sum != m.Ending {
		// 엔딩자막.txt 를 새로 쓰거나 고쳤으면 동영상 자막만 다시 넣는다
		if func() (ok bool) {
			defer func() {
				if r := recover(); r != nil {
					fmt.Printf("엔딩 자막을 넣지 못했습니다: %v\n", r)
					ok = false
				}
			}()
			fmt.Println("엔딩자막.txt 가 바뀌어 동영상 자막을 다시 넣습니다...")
			var sub subDoc
			must(json.Unmarshal(subJSON, &sub))
			m2, _ := readMark(game)
			m2.Ending = installSubtitles(game, sub, false)
			writeMark(game, m2)
			return true
		}() {
			fmt.Println()
		}
	}
	if dd := gameDataDir(game, launchProton); dd != "" && !hasString(m.AutoMods, dd) && !hasString(m.ModSeen, dd) {
		// 처음 한 번: 이 데이터 폴더에 한국어 모드가 없고 KOR 디스크가 있으면 넣는다(가이드 「언어 패치 가져오기」 자동)
		_, created, why := ensureKoreanMod(game, dd, nil, quiet)
		if created || why == "" {
			m2, _ := readMark(game)
			if created {
				m2.AutoMods = append(m2.AutoMods, dd)
			} else {
				m2.ModSeen = append(m2.ModSeen, dd)
			}
			writeMark(game, m2)
		}
		if created && !quiet {
			fmt.Println("한글패치를 게임에 넣었습니다(첫 실행 언어 화면에서 한국어가 저절로 골라집니다).")
		}
	}
	fixButtonsAt(game, gameDataDir(game, launchProton), quiet)
	applyDialogueFont(game, nil, true)
	placeLive(game, ui.Live)
	if !quiet && !launcherExe {
		fmt.Println("한국어판을 켭니다. 게임을 끄면 이 창은 저절로 닫힙니다(먼저 닫지 마세요).")
	}
	return 0
}

func afterGame(game string) {
	if _, ok := readMark(game); !ok {
		return
	}
	// 게임이 스스로 다시 켜진 경우(언어 바꾸기 등)에는 그 게임이 끝날 때까지 기다렸다가 치운다
	for koRunning() {
		time.Sleep(2 * time.Second)
	}
	removeLive(game, loadUI().Live)
}

// koRunning: 한국어판 게임(XenoAtlas_ko)이 아직 돌고 있는지
func koRunning() bool {
	for _, p := range procList() {
		if p.pid != os.Getpid() && (p.name == "xenoatlas_ko.exe" || p.name == "xenoatlas_ko.x86_64") {
			return true
		}
	}
	return false
}

// koUpdateEngineOff: 한국어판 실행 중에는 게임이 업데이트를 스스로 설치하지 않게 한다(98f7f601a 부터 리눅스·프로톤은 게임 안에서 설치).
// 한국어판이 깔아 둔 그림(패드 버튼 캡 등)이 팩 이름 위에 있어 게임 안 설치는 「파일이 바뀌었다」며 거부되기 때문.
// 업데이트 화면은 받는 곳만 알려 주고(22071 빌드까지와 같음), 원래 게임을 켜면 그 버튼으로 설치할 수 있다.
const koUpdateEngineOff = "ATLAS_UPDATE_ENGINE=0"

// koSameAs98: 865b262f2(12-19)에 생긴 「플레이 언어의 텍스트를 따르는 장소 이름·세이브 제목」은 한국어 모드(한글패치 디스크)에서
// 엔진의 글자 변환(SJIS 영문·악센트·키릴 표)을 거쳐 화면에 나오므로 한글이 빠지거나 엉뚱한 영문 조각이 될 수 있다.
// 한국어판에서는 엔진이 마련해 둔 끄는 스위치로 98f7f601a 까지와 같게 둔다(사용자가 직접 정한 값이 있으면 그대로).
var koSameAs98 = []string{"ATLAS_LANG_PLACE_TITLES", "ATLAS_CARD_PLACE_BY_STORY", "ATLAS_SAVE_PLACE_BY_STORY"}

// koEnvOff: 한국어판 실행 때 끄는 스위치 전체(정해 둔 값이 없을 때만)
func koEnvOff() []string {
	var out []string
	for _, k := range append([]string{"ATLAS_UPDATE_ENGINE"}, koSameAs98...) {
		if os.Getenv(k) == "" {
			out = append(out, k+"=0")
		}
	}
	return out
}

// wrapRun: 스팀 시작 옵션용.  xenoatlas-ko-patch-linux --wrap %command%
// 게임 앞뒤 처리를 하고 그 사이에 스팀이 준 명령(프로톤 + XenoAtlas_ko.exe 등)을 그대로 실행한다.
func wrapRun(game, self string, cmdline []string) int {
	if len(cmdline) == 0 {
		fmt.Printf("%s\n", "--wrap 뒤에 실행할 명령이 없습니다. 스팀 시작 옵션에  ... --wrap %command%  처럼 넣으세요.")
		return 1
	}
	code := 0
	for _, a := range cmdline {
		if strings.HasSuffix(strings.ToLower(a), ".exe") {
			launchProton = true
		}
	}
	if game != "" {
		go checkPatchUpdate(game) // 한국어 패치 새 버전 확인(하루 한 번, 실패해도 무시)
		code = launchPrep(game, self, true)
		// 첫 실행 언어 화면 답: 한국어 모드가 들어 있을 때만
		id16 := koModID(koDoc())[:16]
		if dd := gameDataDir(game, launchProton); code != 2 && dd != "" && exists(filepath.Join(dd, "mods", id16, "mod.json")) {
			cmdline = append(cmdline, "--", firstRunAnswer(id16))
		}
	}
	if code == 2 {
		// 한국어판을 쓸 수 없으면 같은 명령으로 원래 게임을 켠다
		for i, a := range cmdline {
			if strings.HasSuffix(a, "XenoAtlas_ko.exe") {
				cmdline[i] = strings.TrimSuffix(a, "XenoAtlas_ko.exe") + "XenoAtlas.exe"
			}
			if strings.HasSuffix(a, "XenoAtlas_ko.x86_64") {
				cmdline[i] = strings.TrimSuffix(a, "XenoAtlas_ko.x86_64") + "XenoAtlas.x86_64"
			}
		}
	}
	c := exec.Command(cmdline[0], cmdline[1:]...)
	c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
	c.Env = append(os.Environ(), "ATLAS_CRASH_SEND=0")
	if os.Getenv("ATLAS_LOCALE") == "" {
		c.Env = append(c.Env, "ATLAS_LOCALE=ko") // 메뉴 언어 「자동」이 시스템 언어와 상관없이 한국어로
	}
	if code != 2 {
		c.Env = append(c.Env, koEnvOff()...)
	}
	err := c.Run()
	if game != "" {
		afterGame(game)
		notifyPatchUpdate(game)
	}
	if ee, ok := err.(*exec.ExitError); ok {
		return ee.ExitCode()
	}
	if err != nil {
		fmt.Println(err)
		return 1
	}
	return 0
}

func hasString(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// 윈도우 실행기(.bat). 경로에 괄호가 있어도 깨지지 않게 괄호 블록을 쓰지 않는다.
// 한국어 모드가 데이터 폴더에 있으면 첫 실행 언어 화면에 답(한국어·일본어 음성·자막 켬)을 넘긴다(그 화면이 나올 때만 쓰임).
func winLauncher(rel string, hook bool, id16 string) string {
	b := "@echo off\r\ncd /d \"%~dp0\"\r\nset \"ATLAS_CRASH_SEND=0\"\r\n" +
		"if not defined ATLAS_LOCALE set \"ATLAS_LOCALE=ko\"\r\n" +
		"if not defined ATLAS_UPDATE_ENGINE set \"" + koUpdateEngineOff + "\"\r\n" +
		batOff(koSameAs98) +
		"if exist \"%~dp0data\\game\\disc1.json\" set \"ATLAS_DATA_DIR=%~dp0data\"\r\n"
	run := func(wait string) string {
		return "set \"KD=%APPDATA%\\XenoAtlas\\data\"\r\n" +
			"if exist \"%~dp0data\\mods\\" + id16 + "\\mod.json\" set \"KD=%~dp0data\"\r\n" +
			"if defined ATLAS_DATA_DIR set \"KD=%ATLAS_DATA_DIR%\"\r\n" +
			"set \"KA=\"\r\n" +
			"if exist \"%KD%\\mods\\" + id16 + "\\mod.json\" set \"KA=" + firstRunAnswer(id16) + "\"\r\n" +
			"if defined KA start \"\" " + wait + "\"%~dp0XenoAtlas_ko.exe\" -- \"%KA%\"\r\n" +
			"if not defined KA start \"\" " + wait + "\"%~dp0XenoAtlas_ko.exe\"\r\n"
	}
	if !hook {
		return b + run("")
	}
	b += "set \"KO=\"\r\n" +
		"for %%f in (\"%~dp0" + strings.ReplaceAll(rel, "/", "\\") + "\\*.exe\") do set \"KO=%%f\"\r\n" +
		"if not defined KO goto run\r\n" +
		"\"%KO%\" --launch --no-pause \"%~dp0.\"\r\n" +
		"if errorlevel 2 goto original\r\n" +
		":run\r\n" +
		run("/wait ") +
		"if defined KO \"%KO%\" --after-game --quiet --no-pause \"%~dp0.\"\r\n" +
		"exit /b\r\n" +
		":original\r\n" +
		"start \"\" \"%~dp0XenoAtlas.exe\"\r\n"
	return b
}

// 리눅스 실행기(.sh). play 면 게임 폴더에 둔 패치 프로그램 사본이 앞뒤 일을 모두 맡는다(윈도우 실행기와 같은 코드).
// 그 사본을 쓸 수 없을 때(실행 권한이 빠짐 등)는 예전 방식으로 켠다.
func linuxLauncher(rel string, hook bool, id16 string, play bool) string {
	b := "#!/bin/bash\n# 제노기어스 아틀라스 한국어판 실행\n" +
		"DIR=\"$(cd \"$(dirname \"$(readlink -f \"$0\")\")\" && pwd)\"\nexport ATLAS_CRASH_SEND=0\n" +
		"export ATLAS_LOCALE=\"${ATLAS_LOCALE:-ko}\"\n" +
		"export ATLAS_UPDATE_ENGINE=\"${ATLAS_UPDATE_ENGINE:-0}\"\n" +
		shOff(koSameAs98) +
		"[ -f \"$DIR/data/game/disc1.json\" ] && export ATLAS_DATA_DIR=\"$DIR/data\"\n"
	if play {
		b += "K=\"$DIR/" + koPatchLinux + "\"\n" +
			"[ -x \"$K\" ] && exec \"$K\" --play \"$DIR\" --args \"$@\"\n"
	}
	ka := "KD=\"${XDG_DATA_HOME:-$HOME/.local/share}/XenoAtlas/data\"\n" +
		"[ -f \"$DIR/data/mods/" + id16 + "/mod.json\" ] && KD=\"$DIR/data\"\n" +
		"[ -n \"$ATLAS_DATA_DIR\" ] && KD=\"$ATLAS_DATA_DIR\"\n" +
		"KA=()\n[ -f \"$KD/mods/" + id16 + "/mod.json\" ] && KA=(-- \"" + firstRunAnswer(id16) + "\")\n"
	if !hook {
		return b + ka + "exec \"$DIR/XenoAtlas_ko.x86_64\" \"$@\" \"${KA[@]}\"\n"
	}
	b += "P=\"$DIR/" + filepath.ToSlash(rel) + "/xenoatlas-ko-patch-linux\"\n" +
		"rc=0\n[ -x \"$P\" ] && { \"$P\" --launch --quiet --no-pause \"$DIR\" >/dev/null 2>&1; rc=$?; }\n" +
		"[ \"$rc\" = 2 ] && exec \"$DIR/XenoAtlas.x86_64\" \"$@\"\n" + ka +
		"\"$DIR/XenoAtlas_ko.x86_64\" \"$@\" \"${KA[@]}\"\nrc=$?\n" +
		"[ -x \"$P\" ] && \"$P\" --after-game --quiet --no-pause \"$DIR\" >/dev/null 2>&1\n" +
		"exit $rc\n"
	return b
}

func batOff(keys []string) string {
	b := ""
	for _, k := range keys {
		b += "if not defined " + k + " set \"" + k + "=0\"\r\n"
	}
	return b
}

func shOff(keys []string) string {
	b := ""
	for _, k := range keys {
		b += "export " + k + "=\"${" + k + ":-0}\"\n"
	}
	return b
}
