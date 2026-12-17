package main

// 한국어 패치 새 버전 알림
//
// 실행기가 하루에 한 번 GitHub 의 최신 릴리스 번호만 확인한다(5초 제한, 실패하면 조용히 넘어감, 게임 실행과 무관).
// 보내는 것은 평범한 웹 요청 하나뿐이고 사용자 정보는 넣지 않는다. 내려받거나 바꾸지 않는다: 알려 주기만 한다.
// 끄는 법: 게임 폴더에 「한국어패치_새버전알림_끄기.txt」 파일을 두거나(내용 없어도 됨), 환경 변수 XA_NO_UPDATE_CHECK=1.

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

const upOffName = "한국어패치_새버전알림_끄기.txt"

var latestAPI = "https://api.github.com/repos/drillerboys-beep/XenoAtlas-Korean/releases/latest"

type upState struct {
	Checked string `json:"checked"` // 마지막으로 확인한 때
	Latest  string `json:"latest"`  // 그때의 최신 버전(예: v1.4.1)
	Skip    string `json:"skip"`    // 「이 버전은 알리지 않기」를 고른 버전
}

var upMu sync.Mutex

func upPath(game string) string { return filepath.Join(game, koStore, "update_check.json") }

func readUp(game string) upState {
	var s upState
	if b, err := os.ReadFile(upPath(game)); err == nil {
		json.Unmarshal(b, &s)
	}
	return s
}

func writeUp(game string, s upState) {
	if os.MkdirAll(filepath.Dir(upPath(game)), 0o755) == nil {
		b, _ := json.MarshalIndent(s, "", " ")
		os.WriteFile(upPath(game), b, 0o644)
	}
}

func upOff(game string) bool {
	return os.Getenv("XA_NO_UPDATE_CHECK") != "" || exists(filepath.Join(game, upOffName))
}

// verNewer: a 가 b 보다 새 버전인지 (v1.4.1 > 1.4.0). 읽지 못하는 꼴이면 false.
func verNewer(a, b string) bool {
	pa, oka := verParts(a)
	pb, okb := verParts(b)
	if !oka || !okb {
		return false
	}
	for i := 0; i < 3; i++ {
		if pa[i] != pb[i] {
			return pa[i] > pb[i]
		}
	}
	return false
}

func verParts(v string) (out [3]int, ok bool) {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	if i := strings.IndexAny(v, "-+ "); i >= 0 {
		v = v[:i]
	}
	f := strings.Split(v, ".")
	if len(f) < 2 || len(f) > 3 {
		return out, false
	}
	for i, s := range f {
		n, err := strconv.Atoi(s)
		if err != nil || n < 0 {
			return out, false
		}
		out[i] = n
	}
	return out, true
}

// checkPatchUpdate: 최신 릴리스 번호를 확인해 적어 둔다(하루 한 번). 게임이 켜지는 동안 뒤에서 돈다.
func checkPatchUpdate(game string) {
	defer func() { recover() }()
	if upOff(game) {
		return
	}
	upMu.Lock()
	s := readUp(game)
	upMu.Unlock()
	if t, err := time.Parse(time.RFC3339, s.Checked); err == nil && time.Since(t) < 24*time.Hour && time.Since(t) >= 0 {
		return
	}
	c := http.Client{Timeout: 5 * time.Second}
	req, err := http.NewRequest("GET", latestAPI, nil)
	if err != nil {
		return
	}
	req.Header.Set("User-Agent", "XenoAtlas-Korean/"+patchVersion)
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := c.Do(req)
	if err != nil {
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return
	}
	var r struct {
		Tag string `json:"tag_name"`
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if json.Unmarshal(b, &r) != nil {
		return
	}
	if _, ok := verParts(r.Tag); !ok {
		return
	}
	upMu.Lock()
	s = readUp(game)
	s.Checked, s.Latest = time.Now().Format(time.RFC3339), r.Tag
	writeUp(game, s)
	upMu.Unlock()
	logLine(game, "한국어 패치 최신 버전 확인: %s (이 PC: %s)", r.Tag, patchVersion)
}

// notifyPatchUpdate: 게임이 끝난 뒤, 새 버전이 있으면 한 번 알린다.
func notifyPatchUpdate(game string) {
	if upOff(game) {
		return
	}
	upMu.Lock()
	s := readUp(game)
	upMu.Unlock()
	if s.Latest == "" || s.Latest == s.Skip || !verNewer(s.Latest, patchVersion) {
		return
	}
	text := fmt.Sprintf("한국어 패치 새 버전이 나왔습니다: %s  (지금 %s)\n\n[예]  받는 곳 열기\n[아니요]  이 버전은 다시 알리지 않기\n[취소]  나중에", s.Latest, patchVersion)
	if runtime.GOOS != "windows" {
		// 리눅스·스팀덱: 안내 창이 없으니 게임 폴더에 글로 남긴다
		note := fmt.Sprintf("한국어 패치 새 버전이 나왔습니다: %s (지금 %s)\r\n받는 곳: %s\r\n이 알림을 끄려면 이 폴더에 「%s」 파일을 만드세요.\r\n", s.Latest, patchVersion, releasesURL, upOffName)
		os.WriteFile(filepath.Join(game, "한국어패치_새버전_안내.txt"), []byte(note), 0o644)
		fmt.Print(note)
		return
	}
	switch msgBox(text, mbYesNoCancel|mbIconInfo) {
	case idYes:
		openURL(releasesURL)
	case idNo:
		upMu.Lock()
		s = readUp(game)
		s.Skip = s.Latest
		writeUp(game, s)
		upMu.Unlock()
	}
}
