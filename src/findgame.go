package main

// XenoAtlas 폴더 찾기
//
// 패치 폴더를 XenoAtlas 폴더 안에 넣지 않아도 되게 한다:
//  1) 명령줄에 준 폴더  2) 이 프로그램이 있는 폴더와 그 위 폴더들  3) 지난번에 설치한 곳(기억해 둔 곳)
//  4) 흔한 자리(이 프로그램 옆·위 폴더, 받은 파일·바탕화면·문서, 각 드라이브의 Games 등)를 얕게 훑기
// 4)로 찾은 곳은 설치 전에 한 번 물어본다(엉뚱한 사본에 설치하지 않게).

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

type patchState struct {
	Games []string `json:"games"` // 설치한 XenoAtlas 폴더들(최근 것이 앞)
}

func statePath() string {
	if d := os.Getenv("XA_STATE_DIR"); d != "" { // 시험용
		return filepath.Join(d, "state.json")
	}
	d, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(d, "XenoAtlas-Korean", "state.json")
}

func readState() patchState {
	var s patchState
	if p := statePath(); p != "" {
		if b, err := os.ReadFile(p); err == nil {
			json.Unmarshal(b, &s)
		}
	}
	return s
}

// rememberGame: 설치한 곳을 기억해 둔다(새 버전을 아무 데서나 실행해도 같은 곳을 찾게)
func rememberGame(game string) {
	p := statePath()
	if p == "" {
		return
	}
	s := readState()
	out := []string{game}
	for _, g := range s.Games {
		if !samePath(g, game) && len(out) < 8 {
			out = append(out, g)
		}
	}
	s.Games = out
	if os.MkdirAll(filepath.Dir(p), 0o755) == nil {
		b, _ := json.MarshalIndent(s, "", " ")
		os.WriteFile(p, b, 0o644)
	}
}

func samePath(a, b string) bool {
	a, b = filepath.Clean(a), filepath.Clean(b)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

// findGameNear: 준 폴더, 이 프로그램이 있는 폴더와 그 위, 현재 폴더 (확실한 곳)
func findGameNear(args []string, self string) string {
	var cands []string
	for _, a := range args {
		if !strings.HasPrefix(a, "-") {
			cands = append(cands, a)
		}
	}
	d := self
	for i := 0; i < 4; i++ {
		cands = append(cands, d)
		d = filepath.Dir(d)
	}
	if wd, err := os.Getwd(); err == nil {
		cands = append(cands, wd, filepath.Dir(wd))
	}
	for _, c := range cands {
		if abs, err := filepath.Abs(c); err == nil && gameMode(abs) != "" {
			return abs
		}
	}
	return ""
}

// findGameRemembered: 지난번에 설치한 곳 가운데 아직 있는 곳
func findGameRemembered() []string {
	var out []string
	for _, g := range readState().Games {
		if gameMode(g) != "" {
			out = append(out, g)
		}
	}
	return out
}

var scanSkip = map[string]bool{"windows": true, "program files": true, "program files (x86)": true, "programdata": true,
	"$recycle.bin": true, "system volume information": true, "appdata": true, "node_modules": true, ".git": true,
	"data": true, "godot": true, "assets": true, "packs": true, "discs": true, "kor": true, "proc": true, "sys": true, "dev": true}

// findGameScan: 흔한 자리를 얕게 훑어 XenoAtlas 폴더 후보를 모은다(폴더 수 상한이 있어 오래 걸리지 않는다)
func findGameScan(self string) []string {
	var roots []struct {
		dir   string
		depth int
	}
	add := func(d string, depth int) {
		if d != "" {
			roots = append(roots, struct {
				dir   string
				depth int
			}{d, depth})
		}
	}
	add(filepath.Dir(self), 2)
	add(filepath.Dir(filepath.Dir(self)), 2)
	if home, err := os.UserHomeDir(); err == nil {
		for _, n := range []string{"Downloads", "Desktop", "Documents", "Games", "게임"} {
			add(filepath.Join(home, n), 3)
		}
		if runtime.GOOS != "windows" {
			add(home, 2)
		}
	}
	if runtime.GOOS == "windows" {
		for c := 'C'; c <= 'Z'; c++ {
			root := string(c) + ":\\"
			if _, err := os.Stat(root); err != nil {
				continue
			}
			add(root, 2)
			for _, n := range []string{"Games", "Game", "게임"} {
				add(filepath.Join(root, n), 3)
			}
		}
	}
	seen := map[string]int{} // 폴더 → 그 아래로 훑은 깊이(+1)
	found := map[string]bool{}
	var out []string
	budget := 6000 // 훑는 폴더 수 상한
	var walk func(d string, depth int)
	walk = func(d string, depth int) {
		key := strings.ToLower(filepath.Clean(d))
		if seen[key] > depth || budget <= 0 {
			return
		}
		seen[key] = depth + 1
		budget--
		if gameMode(d) != "" {
			if !found[key] {
				found[key] = true
				out = append(out, d)
			}
			return
		}
		if depth == 0 {
			return
		}
		ents, err := os.ReadDir(d)
		if err != nil {
			return
		}
		for _, e := range ents {
			if e.IsDir() && !scanSkip[strings.ToLower(e.Name())] && !strings.HasPrefix(e.Name(), ".") {
				walk(filepath.Join(d, e.Name()), depth-1)
			}
		}
	}
	for _, r := range roots {
		walk(r.dir, r.depth)
	}
	return out
}

// findGame: 조용히 찾는다(실행기·자동 호출용): 확실한 곳 → 기억해 둔 곳
func findGame(args []string, self string) string {
	if g := findGameNear(args, self); g != "" {
		return g
	}
	if r := findGameRemembered(); len(r) > 0 {
		return r[0]
	}
	return ""
}

// findGameAsk: 설치할 때. 확실한 곳 → 지난번에 설치한 곳(한국어 패치가 깔려 있는 곳) → 흔한 자리를 훑어 찾은 곳(물어봄).
// 찾지 못했으면 ("", false), 찾았지만 사용자가 아니라고 했으면 ("", true).
func findGameAsk(args []string, self string) (game string, declined bool) {
	if g := findGameNear(args, self); g != "" {
		return g, false
	}
	cands := findGameRemembered()
	if len(cands) > 0 && exists(filepath.Join(cands[0], markName)) {
		fmt.Println("지난번에 설치한 XenoAtlas 폴더에 설치합니다.")
		return cands[0], false
	}
	for _, c := range findGameScan(self) {
		dup := false
		for _, x := range cands {
			dup = dup || samePath(x, c)
		}
		if !dup {
			cands = append(cands, c)
		}
	}
	if len(cands) == 0 {
		return "", false
	}
	if len(cands) > 9 {
		cands = cands[:9]
	}
	if len(cands) == 1 {
		fmt.Println("XenoAtlas 폴더를 찾았습니다: " + cands[0])
		a := strings.ToLower(ask("  여기에 설치할까요? [엔터=예 / N=아니오] : "))
		if askEOF || a == "n" {
			return "", true
		}
		return cands[0], false
	}
	fmt.Println("XenoAtlas 폴더가 여러 개 있습니다.")
	for i, c := range cands {
		fmt.Println("  " + string(rune('1'+i)) + " = " + c)
	}
	a := ask("  설치할 곳의 번호 [엔터=1 / N=그만] : ")
	if askEOF {
		return "", true
	}
	if a == "" {
		return cands[0], false
	}
	if len(a) == 1 && a[0] >= '1' && int(a[0]-'1') < len(cands) {
		return cands[a[0]-'1'], false
	}
	return "", true
}
