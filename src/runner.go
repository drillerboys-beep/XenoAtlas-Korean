package main

// 실행기(더블클릭): 「제노기어스 아틀라스 한국어판」
//
// .bat 이 하던 일을 이 프로그램이 직접 한다(검은 창 없이):
//   켜기 전 점검(XenoAtlas 가 업데이트됐으면 한국어판 다시 만들기, 처음이면 한글패치 넣기) → 한국어판 켜기(첫 실행 언어 답,
//   메뉴 언어 한국어) → 게임이 끝나면 정리(게임 중에만 놓아 둔 그림 치우기).
// 보여 줄 것이 있을 때만 창을 연다(다시 만드는 1분 안쪽, 처음 한글패치를 넣는 동안). 문제는 안내 창으로 알린다.
//
// 게임 안 업데이트(윈도우): 게임이 XenoAtlas 의 업데이트 스크립트(PowerShell)에 일을 넘기고 꺼지면, 그 스크립트는 끝에
// 「원래 XenoAtlas.exe」를 다시 켠다(update_box.gd hand_over: -Restart, apply_update.ps1: $Exe = "XenoAtlas.exe").
// 실행기는 그 넘김을 알아채고(사용자 폴더 updates\restart_args.txt 가 이번 실행 중에 새로 쓰임) 결과를 기다렸다가,
// 다시 켜진 원래 게임을 닫고 한국어판을 켤지 한 번 묻는다. 닫기는 창 닫기와 같은 요청만 보낸다(강제로 끝내지 않음).

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const releasesURL = "https://github.com/drillerboys-beep/XenoAtlas-Korean/releases"

// 실행기 기록(문제가 생겼을 때 살펴보는 용도, 최근 것만 남김)
func logLine(game, format string, a ...any) {
	p := filepath.Join(game, koStore, "launcher_log.txt")
	if st, err := os.Stat(p); err == nil && st.Size() > 200_000 {
		os.Remove(p)
	}
	if os.MkdirAll(filepath.Dir(p), 0o755) != nil {
		return
	}
	f, err := os.OpenFile(p, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s %s\n", time.Now().Format("2006-01-02 15:04:05"), fmt.Sprintf(format, a...))
}

func koExe(game string) (ko, orig string) {
	if gameMode(game) == "windows" {
		return filepath.Join(game, "XenoAtlas_ko.exe"), filepath.Join(game, "XenoAtlas.exe")
	}
	return filepath.Join(game, "XenoAtlas_ko.x86_64"), filepath.Join(game, "XenoAtlas.x86_64")
}

// needsWork: 켜기 전에 시간이 걸리는 일이 있는지(있으면 창을 열어 진행을 보여 준다)
func needsWork(game string) bool {
	m, ok := readMark(game)
	if !ok {
		return false
	}
	if m.Source != "" && m.Source != pckSig(game) || !exists(filepath.Join(game, "XenoAtlas_ko.pck")) {
		return true
	}
	if dd := gameDataDir(game, false); dd != "" && !hasString(m.AutoMods, dd) && !hasString(m.ModSeen, dd) {
		if !exists(filepath.Join(dd, "mods", koModID(koDoc())[:16], "mod.json")) && hasAnyBin(filepath.Join(game, "KOR")) {
			return true // 처음 한 번: 한글패치를 게임에 넣는다(디스크 복사)
		}
	}
	return false
}

// gameEnv: .bat 이 정해 주던 환경
func gameEnv(game string) []string {
	env := append(os.Environ(), "ATLAS_CRASH_SEND=0")
	if os.Getenv("ATLAS_LOCALE") == "" {
		env = append(env, "ATLAS_LOCALE=ko") // 메뉴 언어 「자동」이 시스템 언어와 상관없이 한국어로
	}
	if os.Getenv("ATLAS_UPDATE_ENGINE") == "" {
		env = append(env, koUpdateEngineOff)
	}
	if exists(filepath.Join(game, "data", "game", "disc1.json")) {
		env = append(env, "ATLAS_DATA_DIR="+filepath.Join(game, "data"))
	}
	return env
}

// playKorean: 실행기 본체. 돌려주는 값은 게임의 종료 코드.
func playKorean(game, self string, extra []string) int {
	logLine(game, "실행기 %s 시작 (%s)", patchVersion, runtime.GOOS)
	go checkPatchUpdate(game) // 한국어 패치 새 버전 확인(하루 한 번, 실패해도 무시)
	rc := 0
	for round := 0; round < 3; round++ {
		start := time.Now()
		work := needsWork(game)
		if work {
			needConsole()
		}
		code := launchPrep(game, self, !work)
		if work {
			if code == 0 {
				time.Sleep(1200 * time.Millisecond) // 「다시 만들었습니다」를 읽을 틈
			}
			dropConsole()
		}
		ko, orig := koExe(game)
		exe := ko
		var args []string
		if code == 2 {
			logLine(game, "한국어판을 다시 만들지 못함: 원래 게임으로 켬")
			if msgBox("한국어판을 새 XenoAtlas에 맞게 다시 만들지 못했습니다.\n이번에는 원래(영어) XenoAtlas로 켭니다.\n\n한국어 패치 새 버전이 나왔는지 확인해 주세요. 받는 곳을 열까요?", mbYesNo|mbIconWarn) == idYes {
				openURL(releasesURL)
			}
			exe = orig
		} else {
			id16 := koModID(koDoc())[:16]
			if dd := gameDataDir(game, false); dd != "" && exists(filepath.Join(dd, "mods", id16, "mod.json")) {
				args = append(args, "--", firstRunAnswer(id16)) // 첫 실행 언어 화면 답(그 화면이 나올 때만 쓰임)
			}
		}
		if !exists(exe) {
			msgBox("게임 실행 파일이 없습니다:\n"+exe+"\n\n「한국어 패치 설치」를 다시 실행해 주세요.", mbOK|mbIconWarn)
			return 1
		}
		c := exec.Command(exe, append(append([]string(nil), extra...), args...)...)
		c.Dir = game
		c.Env = gameEnv(game)
		if hasConsole() || runtime.GOOS != "windows" {
			c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
		}
		logLine(game, "켬: %s %s", filepath.Base(exe), strings.Join(args, " "))
		// 게임이 업데이트를 넘기는 순간(꺼지기 직전) 제자리에 놓아 둔 그림을 먼저 치운다:
		// 업데이트 스크립트는 팩과 같은 이름의 낱개 파일이 있으면 거부하므로, 스크립트가 폴더를 살피기 전에 비워 둔다.
		stopWatch := make(chan struct{})
		go func() {
			for {
				select {
				case <-stopWatch:
					return
				case <-time.After(700 * time.Millisecond):
					if handedOver(start) {
						n := removeLive(game, loadUI().Live)
						logLine(game, "업데이트 넘김을 봄: 한국어판 그림 %d개를 먼저 치움", n)
						return
					}
				}
			}
		}()
		err := c.Run()
		close(stopWatch)
		rc = 0
		if ee, ok := err.(*exec.ExitError); ok {
			rc = ee.ExitCode()
		} else if err != nil {
			logLine(game, "켜지 못함: %v", err)
			msgBox("게임을 켜지 못했습니다.\n"+err.Error(), mbOK|mbIconWarn)
			return 1
		}
		afterGame(game) // 게임이 스스로 다시 켜졌으면(언어 바꾸기 등) 그 게임이 끝날 때까지 기다렸다가 정리
		logLine(game, "게임 끝 (코드 %d, %s)", rc, time.Since(start).Round(time.Second))
		if code == 2 || !afterUpdateSwitch(game, start) {
			break
		}
		// 게임 안 업데이트가 끝남: 한국어판을 새 버전에 맞게 다시 만들어 켠다
	}
	notifyPatchUpdate(game)
	return rc
}

// ---------------------------------------------------------------- 게임 안 업데이트 뒤

// XenoAtlas 가 업데이트 넘김·결과를 적는 폴더(user://updates). 사용자 폴더는 ATLAS_DATA_DIR 과 상관없이 %APPDATA%\XenoAtlas.
func updateDir() string {
	if d := os.Getenv("XA_UPDATE_DIR"); d != "" { // 시험용
		return d
	}
	if runtime.GOOS != "windows" {
		return "" // 게임 안 업데이트 적용은 윈도우 PowerShell 로만 한다(update_box.gd applier_missing)
	}
	if a := os.Getenv("APPDATA"); a != "" {
		return filepath.Join(a, "XenoAtlas", "updates")
	}
	return ""
}

func origName(game string) string {
	if gameMode(game) == "windows" {
		return "xenoatlas.exe"
	}
	return "xenoatlas.x86_64"
}

// handedOver: 이번 실행(start 뒤)에 게임이 업데이트 스크립트에 일을 넘겼는지.
// 게임은 넘기기 직전에 updates\restart_args.txt 를 새로 쓴다(update_box.gd hand_over).
func handedOver(start time.Time) bool {
	dir := updateDir()
	if dir == "" {
		return false
	}
	st, err := os.Stat(filepath.Join(dir, "restart_args.txt"))
	return err == nil && !st.ModTime().Before(start.Add(-2*time.Second))
}

// dataMoving: 게임이 데이터를 게임 폴더로 옮기는 중인가(scripts/data_folder.gd 의 data.moving·data.moving.txt)
func dataMoving(game string) bool {
	return exists(filepath.Join(game, "data.moving")) || exists(filepath.Join(game, "data.moving.txt"))
}

// afterUpdateSwitch: 방금 끝난 게임이 업데이트를 넘기고 꺼진 것이면, 업데이트가 끝나기를 기다렸다가
// 다시 켜진 원래 게임을 닫고 한국어판으로 켤지 묻는다. true 면 한국어판을 다시 켠다.
func afterUpdateSwitch(game string, start time.Time) bool {
	dir := updateDir()
	if dir == "" {
		return false
	}
	if !handedOver(start) {
		return false // 이번 실행에서 업데이트를 넘기지 않았음
	}
	st, err := os.Stat(filepath.Join(dir, "restart_args.txt"))
	if err != nil {
		return false
	}
	logLine(game, "게임 안 업데이트 넘김을 확인: 결과를 기다림")
	// 1) 결과가 적힐 때까지(업데이트 스크립트가 자기 창으로 진행을 보여 준다)
	resFile := filepath.Join(dir, "last_result.txt")
	result := ""
	for t0 := time.Now(); time.Since(t0) < 20*time.Minute; time.Sleep(500 * time.Millisecond) {
		if rs, err := os.Stat(resFile); err == nil && !rs.ModTime().Before(st.ModTime().Add(-2*time.Second)) {
			b, _ := os.ReadFile(resFile)
			result = strings.TrimSpace(string(b))
			break
		}
	}
	if result == "" {
		logLine(game, "업데이트 결과가 20분 안에 나오지 않음: 그만 기다림")
		return false
	}
	logLine(game, "업데이트 결과: %s", result)
	// 2) 스크립트가 다시 켠 원래 게임을 찾는다(바로 켜지므로 1분이면 충분)
	var pids []int
	for t0 := time.Now(); time.Since(t0) < 60*time.Second; time.Sleep(500 * time.Millisecond) {
		if pids = procsNamed(game, origName(game)); len(pids) > 0 {
			break
		}
	}
	if len(pids) == 0 {
		logLine(game, "다시 켜진 원래 게임이 없음: 한국어판을 켬")
		return true
	}
	text := "XenoAtlas 업데이트가 끝났습니다.\n\n지금 켜진 것은 원래 XenoAtlas입니다(메뉴가 영어나 일본어로 보입니다).\n\n[확인]  그 창을 닫고 한국어판을 켭니다\n[취소]  그대로 둡니다"
	if strings.HasPrefix(result, "refused") {
		text = "XenoAtlas 업데이트가 적용되지 않았습니다(바뀐 것 없음).\n\n지금 켜진 것은 원래 XenoAtlas입니다(메뉴가 영어나 일본어로 보입니다).\n\n[확인]  그 창을 닫고 한국어판을 켭니다\n[취소]  그대로 둡니다"
	}
	if gameUsesOneFolder(game) {
		// 98f7f601a 부터: 원래 게임이 켜지자마자 「게임 데이터를 게임 폴더로 옮길까요?」를 물을 수 있다(원래 게임이라 일본어·영어)
		text += "\n\n※ 게임 창에 데이터 폴더 질문(ゲームのフォルダに移しますか? / Move it to the game's folder?)이 떠 있으면 답하지 말고 [확인]을 누르세요. 한국어판에서 같은 질문을 한국어로 다시 묻습니다."
	}
	time.Sleep(3 * time.Second) // 게임 창이 뜰 틈
	if msgBox(text, mbOKCancel|mbIconInfo) != idOK {
		logLine(game, "사용자가 그대로 두기를 고름")
		return false
	}
	gone := func(wait time.Duration) bool {
		for t0 := time.Now(); time.Since(t0) < wait; time.Sleep(400 * time.Millisecond) {
			if len(procsNamed(game, origName(game))) == 0 {
				return true
			}
		}
		return false
	}
	if dataMoving(game) {
		// 원래 게임에서 이미 「옮기기」를 골라 옮기는 중: 끝날 때까지 닫지 않는다
		logLine(game, "원래 게임이 데이터를 게임 폴더로 옮기는 중: 끝나기를 기다림")
		for t0 := time.Now(); dataMoving(game) && time.Since(t0) < 60*time.Minute; time.Sleep(time.Second) {
		}
	}
	for _, pid := range procsNamed(game, origName(game)) {
		askClose(pid)
	}
	if !gone(15 * time.Second) {
		// 창 닫기 요청으로 꺼지지 않음(게임이 확인을 묻는 중일 수 있음): 직접 닫게 안내하고 기다린다
		logLine(game, "닫기 요청으로 꺼지지 않음: 직접 닫기를 안내")
		msgBox("영어 XenoAtlas 창을 직접 닫아 주세요.\n닫으면 한국어판이 켜집니다.", mbOK|mbIconInfo)
		if !gone(30 * time.Minute) {
			return false
		}
	}
	logLine(game, "원래 게임이 닫힘: 한국어판을 켬")
	return true
}
