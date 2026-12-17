package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func fakeGame(t *testing.T, dir string, win bool) {
	t.Helper()
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "XenoAtlas.pck"), []byte("x"), 0o644)
	n := "XenoAtlas.x86_64"
	if win {
		n = "XenoAtlas.exe"
	}
	os.WriteFile(filepath.Join(dir, n), []byte("x"), 0o755)
}

func TestVerNewer(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{{"v1.4.1", "1.4.0", true}, {"v1.4.0", "1.4.0", false}, {"v1.3.9", "1.4.0", false}, {"v2.0", "1.9.9", true},
		{"v1.10.0", "1.9.0", true}, {"latest", "1.4.0", false}, {"v1.4.1-rc1", "1.4.0", true}, {"", "1.4.0", false}, {"v1.a.0", "1.4.0", false}} {
		if got := verNewer(c.a, c.b); got != c.want {
			t.Errorf("verNewer(%q,%q)=%v", c.a, c.b, got)
		}
	}
}

func TestPatchUpdateCheck(t *testing.T) {
	game := t.TempDir()
	hits := 0
	tag := "v9.9.9"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if !strings.HasPrefix(r.Header.Get("User-Agent"), "XenoAtlas-Korean/") {
			t.Errorf("User-Agent %q", r.Header.Get("User-Agent"))
		}
		w.Write([]byte(`{"tag_name":"` + tag + `","name":"x"}`))
	}))
	defer srv.Close()
	old := latestAPI
	latestAPI = srv.URL
	defer func() { latestAPI = old }()
	t.Setenv("XA_NO_UPDATE_CHECK", "")
	os.Unsetenv("XA_NO_UPDATE_CHECK")

	checkPatchUpdate(game)
	if s := readUp(game); s.Latest != "v9.9.9" || hits != 1 {
		t.Fatalf("첫 확인: %+v hits=%d", s, hits)
	}
	checkPatchUpdate(game) // 하루 안에는 다시 묻지 않는다
	if hits != 1 {
		t.Fatalf("하루 안에 다시 물음: hits=%d", hits)
	}
	// 끄기 파일
	s := readUp(game)
	s.Checked = time.Now().Add(-48 * time.Hour).Format(time.RFC3339)
	writeUp(game, s)
	os.WriteFile(filepath.Join(game, upOffName), nil, 0o644)
	checkPatchUpdate(game)
	if hits != 1 {
		t.Fatalf("끄기 파일이 있는데 물음")
	}
	os.Remove(filepath.Join(game, upOffName))
	// 이상한 답·죽은 서버: 조용히 넘어가고 적어 둔 것은 그대로
	tag = "banana"
	checkPatchUpdate(game)
	if s := readUp(game); s.Latest != "v9.9.9" || hits != 2 {
		t.Fatalf("이상한 답 뒤: %+v hits=%d", s, hits)
	}
	srv.Close()
	t0 := time.Now()
	checkPatchUpdate(game)
	if time.Since(t0) > 6*time.Second {
		t.Fatalf("죽은 서버에서 오래 걸림: %v", time.Since(t0))
	}
	if s := readUp(game); s.Latest != "v9.9.9" {
		t.Fatalf("죽은 서버 뒤: %+v", s)
	}
	// 알림: 리눅스에서는 글로 남긴다. 「건너뛰기」로 적힌 버전은 알리지 않는다
	notifyPatchUpdate(game)
	note := filepath.Join(game, "한국어패치_새버전_안내.txt")
	if b, err := os.ReadFile(note); err != nil || !strings.Contains(string(b), "v9.9.9") {
		t.Fatalf("안내 글이 없음: %v", err)
	}
	os.Remove(note)
	s = readUp(game)
	s.Skip = "v9.9.9"
	writeUp(game, s)
	notifyPatchUpdate(game)
	if exists(note) {
		t.Fatal("건너뛴 버전을 알림")
	}
}

func TestFindGame(t *testing.T) {
	root := t.TempDir()
	t.Setenv("HOME", filepath.Join(root, "home"))
	t.Setenv("XA_STATE_DIR", filepath.Join(root, "state"))
	// 1) 패치 폴더가 게임 폴더 안
	g1 := filepath.Join(root, "a", "XenoAtlas")
	fakeGame(t, g1, true)
	self := filepath.Join(g1, "XenoAtlas-Korean")
	os.MkdirAll(self, 0o755)
	if got := findGameNear(nil, self); got != g1 {
		t.Fatalf("안에 넣은 경우: %q", got)
	}
	// 2) 패치 폴더가 게임 폴더 옆(같은 위 폴더)
	side := filepath.Join(root, "a", "XenoAtlas-Korean_v1.4.0", "XenoAtlas-Korean")
	os.MkdirAll(side, 0o755)
	if got := findGameNear(nil, side); got != "" {
		t.Fatalf("옆에 둔 경우는 가까운 곳에서 찾으면 안 됨: %q", got)
	}
	if got := findGameScan(side); len(got) != 1 || got[0] != g1 {
		t.Fatalf("옆에 둔 경우 훑기: %v", got)
	}
	// 3) 받은 파일 폴더 안 깊이 2
	g2 := filepath.Join(root, "home", "Downloads", "XenoAtlas_V1.0", "XenoAtlas")
	fakeGame(t, g2, true)
	far := filepath.Join(root, "elsewhere", "x")
	os.MkdirAll(far, 0o755)
	if got := findGameScan(far); !hasString(got, g2) {
		t.Fatalf("받은 파일 폴더 훑기: %v", got)
	}
	// 4) 기억해 둔 곳: 가까이에 없으면 그곳, 폴더가 없어졌으면 빼기
	rememberGame(g1)
	if got := findGame(nil, far); got != g1 {
		t.Fatalf("기억해 둔 곳: %q", got)
	}
	rememberGame(g2)
	if s := readState(); len(s.Games) != 2 || s.Games[0] != g2 {
		t.Fatalf("기억 순서: %v", s.Games)
	}
	os.RemoveAll(g2)
	if got := findGame(nil, far); got != g1 {
		t.Fatalf("없어진 곳을 건너뛰지 않음: %q", got)
	}
	// 5) 아무 데도 없음
	os.RemoveAll(g1)
	if got := findGame(nil, far); got != "" {
		t.Fatalf("없는데 찾음: %q", got)
	}
}

func TestLaunchers(t *testing.T) {
	bat := winLauncher(koStore, true, "4cb1cd0059468803")
	for _, want := range []string{`for %%f in ("%~dp0xenoatlas_ko\*.exe") do set "KO=%%f"`, `--launch --no-pause`, `--after-game --quiet --no-pause`,
		`set "ATLAS_LOCALE=ko"`, `--language-page=language:mod:4cb1cd0059468803,audio:jp,subtitles:on`} {
		if !strings.Contains(bat, want) {
			t.Errorf(".bat 에 없음: %s", want)
		}
	}
	for _, r := range bat {
		if r > 126 {
			t.Fatalf(".bat 에 영문이 아닌 글자(%q): 한글 윈도우의 cmd 가 깨뜨린다", r)
		}
	}
	if !strings.Contains(bat, "\r\n") || strings.Contains(strings.ReplaceAll(bat, "\r\n", ""), "\n") {
		t.Error(".bat 줄 끝이 CRLF 가 아님")
	}
	sh := linuxLauncher("XenoAtlas-Korean", true, "4cb1cd0059468803", true)
	if !strings.Contains(sh, `exec "$K" --play "$DIR" --args "$@"`) || !strings.Contains(sh, "--after-game") {
		t.Errorf(".sh:\n%s", sh)
	}
}

func TestHandedOver(t *testing.T) {
	d := t.TempDir()
	t.Setenv("XA_UPDATE_DIR", d)
	start := time.Now()
	if handedOver(start) {
		t.Fatal("파일이 없는데 넘김으로 봄")
	}
	p := filepath.Join(d, "restart_args.txt")
	os.WriteFile(p, []byte("\n"), 0o644)
	os.Chtimes(p, start.Add(-time.Hour), start.Add(-time.Hour))
	if handedOver(start) {
		t.Fatal("예전 넘김 파일을 이번 것으로 봄")
	}
	os.Chtimes(p, start.Add(time.Second), start.Add(time.Second))
	if !handedOver(start) {
		t.Fatal("이번 넘김을 못 봄")
	}
}
