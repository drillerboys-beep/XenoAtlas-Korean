package main

// 가이드 5단계 자동화: 게임 안 「언어 패치 가져오기」가 하는 일을 패처가 대신한다.
// 게임이 가져올 때 만드는 것(data/mods/<id>/ 의 disc1·2.bin·cue, mod.json, dialogue_font_hd.page)을
// 사용자의 KOR 디스크(한글패치 1.4, MD5 확인)로 같은 자리·같은 형식으로 만든다.
//  - 모드 ID: SHA-256(디스크1 SHA-256 16진수 + "\n" + 디스크2 SHA-256 16진수) — 게임이 쓰는 방식과 같아
//    나중에 게임에서 직접 가져와도 같은 모드로 인식된다(사용자 PC에서 확인: 4cb1cd0059468803).
//  - 대사 HD 글꼴은 게임이 만든 도트 확대본 대신 처음부터 HD 한글(SUITE)로 만든다.
// 첫 실행의 「언어, 동영상, 음성」 화면은 실행기가 게임에 답을 넘겨(--language-page) 한국어를 저절로 고른다.

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// 첫 실행 언어 화면에 줄 답: 한국어(가져온 모드), 동영상 음성 일본어(권장), 동영상 자막 켬
func firstRunAnswer(id16 string) string {
	return "--language-page=language:mod:" + id16 + ",audio:jp,subtitles:on"
}

func koDoc() *dialogueDoc {
	var doc dialogueDoc
	must(json.Unmarshal(dialogueJSON, &doc))
	return &doc
}

// 한글패치 1.4 모드의 ID (64자, 앞 16자가 폴더 이름)
func koModID(doc *dialogueDoc) string {
	s := sha256.Sum256([]byte(strings.ToLower(doc.Discs[0]) + "\n" + strings.ToLower(doc.Discs[1])))
	return hex.EncodeToString(s[:])
}

// 게임이 이번에 쓸 데이터 폴더 (게임과 같은 규칙)
//
//	게임 폴더의 data 에 가져온 게임이 있으면 그것 → ATLAS_DATA_DIR
//	→ (98f7f601a 부터, scripts/data_folder.gd) 게임 폴더 옆 data 에 무엇이든 있으면 그것 → 게임이 적어 둔 지난번 폴더(data_folder.txt)
//	  → 사용자 폴더에 데이터가 있으면 그것(게임이 한 번 옮길지 묻는다) → 새로 시작하는 사람은 게임 폴더 옆 data
//	→ (그 전 빌드) 사용자 폴더(%APPDATA%\XenoAtlas\data 등)
//	proton: 스팀덱 프로톤으로 윈도우판을 켤 때(STEAM_COMPAT_DATA_PATH 의 프리픽스 안)
func gameDataDir(game string, proton bool) string {
	if exists(filepath.Join(game, "data", "game", "disc1.json")) {
		return filepath.Join(game, "data")
	}
	if d := os.Getenv("ATLAS_DATA_DIR"); d != "" {
		return hostPath(d)
	}
	user := gameUserDir(game, proton)
	if gameUsesOneFolder(game) && os.Getenv("ATLAS_ONE_FOLDER") != "0" {
		here := filepath.Join(game, "data")
		if holdsData(here) {
			return here
		}
		if user == "" {
			return "" // 사용자 폴더를 모르면(리눅스에서 윈도우판을 스팀 밖에서) 게임이 고를 곳도 알 수 없다
		}
		if p := pointerData(user); p != "" && !samePath(p, here) && holdsData(p) {
			return p
		}
		if ud := filepath.Join(user, "data"); holdsData(ud) {
			return ud
		}
		if dirWritable(game) {
			return here
		}
	}
	if user == "" {
		return ""
	}
	return filepath.Join(user, "data")
}

// hostPath: 프로톤용 윈도우 경로(Z:/home/deck/... , C:/users/...)를 이 컴퓨터 경로로. 그 밖에는 그대로.
func hostPath(d string) string {
	if runtime.GOOS == "windows" || len(d) < 3 || d[1] != ':' {
		return d
	}
	rest := filepath.Clean(strings.ReplaceAll(d[2:], "\\", "/"))
	switch d[0] {
	case 'Z', 'z':
		return rest
	case 'C', 'c':
		if p := os.Getenv("STEAM_COMPAT_DATA_PATH"); p != "" {
			return filepath.Join(p, "pfx", "drive_c", rest)
		}
	}
	return ""
}

// gameUserDir: 게임의 사용자 폴더(Godot user://). 모르면 "".
func gameUserDir(game string, proton bool) string {
	if runtime.GOOS == "windows" {
		if a := os.Getenv("APPDATA"); a != "" {
			return filepath.Join(a, "XenoAtlas")
		}
		return ""
	}
	if proton {
		if p := os.Getenv("STEAM_COMPAT_DATA_PATH"); p != "" {
			return filepath.Join(p, "pfx", "drive_c", "users", "steamuser", "AppData", "Roaming", "XenoAtlas")
		}
		return ""
	}
	if gameMode(game) != "linux" {
		return "" // 리눅스에서 윈도우판: 프로톤 위치는 스팀으로 켤 때만 안다
	}
	xdg := os.Getenv("XDG_DATA_HOME")
	if xdg == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return ""
		}
		xdg = filepath.Join(home, ".local", "share")
	}
	return filepath.Join(xdg, "XenoAtlas")
}

var oneFolderSeen = map[string]bool{}

// gameUsesOneFolder: 이 게임 빌드가 데이터를 게임 폴더 옆에 두는 빌드인가(98f7f601a 부터)
func gameUsesOneFolder(game string) bool {
	if v, ok := oneFolderSeen[game]; ok {
		return v
	}
	v := false
	if p, err := openPck(filepath.Join(game, "XenoAtlas.pck")); err == nil {
		_, v = p.entries["scripts/data_folder.gdc"]
	}
	oneFolderSeen[game] = v
	return v
}

// holdsData: 게임과 같은 판정 — 폴더가 있고 비어 있지 않으며, 「옮겼음」 쪽지가 없다
func holdsData(dir string) bool {
	es, err := os.ReadDir(dir)
	if err != nil || len(es) == 0 {
		return false
	}
	return !exists(filepath.Join(dir, "MOVED_TO_THE_GAME_FOLDER.txt"))
}

// pointerData: 게임이 사용자 폴더의 data_folder.txt 에 적어 둔 「지난번 데이터 폴더」
func pointerData(user string) string {
	b, err := os.ReadFile(filepath.Join(user, "data_folder.txt"))
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "data ") {
			return hostPath(strings.TrimSpace(line[5:]))
		}
	}
	return ""
}

func dirWritable(dir string) bool {
	f, err := os.CreateTemp(dir, ".atlas_write_check_ko_*")
	if err != nil {
		return false
	}
	n := f.Name()
	f.Close()
	os.Remove(n)
	return true
}

// 게임이 「가져오기」로 만드는 mod.json 과 같은 모양 (값은 한글패치 1.4 를 가져왔을 때 게임이 쓴 값)
type modDisc struct {
	Disc   int    `json:"disc"`
	Bytes  int64  `json:"bytes"`
	Sha256 string `json:"sha256"`
}
type modTakes struct {
	DialogueMaps int  `json:"dialogue_maps"`
	ScriptMaps   int  `json:"script_maps"`
	Font         bool `json:"font"`
	KernelText   bool `json:"kernel_text"`
	MenuTables   int  `json:"menu_tables"`
	Names        bool `json:"names"`
	BattleEvents bool `json:"battle_events"`
	EtherFiles   int  `json:"ether_files"`
	FightFiles   int  `json:"fight_files"`
	Battling     bool `json:"battling"`
}
type modNo struct {
	Program        bool `json:"program"`
	FightFilesKept int  `json:"fight_files_kept"`
}
type modFacts struct {
	Format   int       `json:"format"`
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	Imported string    `json:"imported"`
	Discs    []modDisc `json:"discs"`
	Takes    modTakes  `json:"takes_effect"`
	No       modNo     `json:"no_effect"`
}

func modCue(n int) string {
	return fmt.Sprintf("FILE \"disc%d.bin\" BINARY\n  TRACK 01 MODE2/2352\n    INDEX 01 00:00:00\n", n)
}

// genPage: 게임이 만든 글꼴 없이 대사 HD 글꼴 전체를 만든다
func genPage(doc *dialogueDoc, atlas, jpPage *image.NRGBA) []byte {
	w, h := doc.Page[0], doc.Page[1]
	cur := make([]byte, 16+w*h*4)
	copy(cur, pageMagic)
	binary.LittleEndian.PutUint32(cur[8:], uint32(w))
	binary.LittleEndian.PutUint32(cur[12:], uint32(h))
	page := &image.NRGBA{Pix: cur[16:], Stride: w * 4, Rect: image.Rect(0, 0, w, h)}
	cw, ch, cols := doc.Cell[0], doc.Cell[1], doc.Cols
	for _, i := range doc.Fill.JPCells {
		putCell(page, jpPage, i, i, cols, cw, ch)
	}
	col := colorPair{Core: doc.Core, Ring: doc.RingRGB}
	for _, i := range doc.Fill.Cells {
		paintCell(page, atlas, i, i, cols, cw, ch, col)
	}
	nb, err := buildPage(cur, doc, atlas, jpPage)
	must(err)
	return nb
}

// 진행률을 보이며 복사 (같은 드라이브면 하드 링크로 바로 끝남)
func copyDisc(src, dst, label string, quiet bool) error {
	os.Remove(dst)
	if err := os.Link(src, dst); err == nil {
		return nil
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	info, _ := in.Stat()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	bw := bufio.NewWriterSize(out, 4<<20)
	buf := make([]byte, 4<<20)
	var done int64
	last := -1
	for {
		k, rerr := in.Read(buf)
		if k > 0 {
			if _, err := bw.Write(buf[:k]); err != nil {
				out.Close()
				return err
			}
			done += int64(k)
			if p := int(done * 100 / info.Size()); !quiet && p/10 != last/10 {
				last = p
				fmt.Printf("\r      %s 넣는 중... %3d%%", label, p)
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			out.Close()
			return rerr
		}
	}
	if !quiet {
		fmt.Println()
	}
	if err := bw.Flush(); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// settings.txt 의 키를 바꾼다(없는 키는 끝에 붙임). 게임과 같은 「키 = 값」 줄 형식.
func setSettings(path string, kv [][2]string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	lines := strings.Split(strings.TrimRight(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n"), "\n")
	for _, p := range kv {
		found := false
		for i, l := range lines {
			if k, _, ok := strings.Cut(l, "="); ok && strings.TrimSpace(k) == p[0] {
				lines[i] = p[0] + " = " + p[1]
				found = true
			}
		}
		if !found {
			lines = append(lines, p[0]+" = "+p[1])
		}
	}
	return os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o644)
}

// selectKoreanIfNeverChosen: 설정에 언어는 정해져 있는데 모드를 고른 적이 한 번도 없으면(mod 줄이 아예 없음) 한국어 모드를 고른다.
// 옵션에서 모드를 끈 경우(mod 줄이 비어 있음)나 다른 모드를 고른 경우는 건드리지 않는다.
func selectKoreanIfNeverChosen(dd, id16 string) bool {
	st := filepath.Join(dd, "cards", "settings.txt")
	if !settingsHas(st, "language") || settingsHas(st, "mod") {
		return false
	}
	return setSettings(st, [][2]string{{"language", "us"}, {"language_ready", "us"}, {"mod", id16}}) == nil
}

func settingsHas(path, key string) bool {
	b, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	for _, l := range strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n") {
		if k, _, ok := strings.Cut(l, "="); ok && strings.TrimSpace(k) == key {
			return true
		}
	}
	return false
}

// ensureKoreanMod: 데이터 폴더 dd 에 한국어 모드가 없으면 KOR 디스크로 만든다.
// 돌려주는 값: 모드 폴더 이름(16자), 이번에 만들었는지, 못 만든 이유(만들 필요가 없거나 만들었으면 "")
func ensureKoreanMod(game, dd string, jpPage *image.NRGBA, quiet bool) (id16 string, created bool, why string) {
	doc := koDoc()
	id := koModID(doc)
	id16 = id[:16]
	if dd == "" {
		return id16, false, "게임 데이터 폴더를 알 수 없음"
	}
	if ms := koreanModsAt(dd, doc); len(ms) > 0 {
		return filepath.Base(ms[0]), false, ""
	}
	say := func(f string, a ...any) {
		if !quiet {
			fmt.Printf(f, a...)
		}
	}
	dirs := []string{filepath.Join(game, "KOR"), filepath.Join(game, "KOR_mod")}
	var srcs [2]string
	for i, sp := range discSpecs {
		srcs[i] = findKorDisc(dirs, sp)
		if srcs[i] == "" {
			return id16, false, fmt.Sprintf("KOR 폴더에 한글패치 1.4 적용 CD%d 이 없음", i+1)
		}
	}
	final := filepath.Join(dd, "mods", id16)
	if exists(filepath.Join(final, "mod.json")) && exists(filepath.Join(final, "disc1.cue")) {
		return id16, false, "" // 게임이 가져온 것(이름만 다름)
	}
	work := final + ".ko-work"
	os.RemoveAll(work)
	if err := os.MkdirAll(work, 0o755); err != nil {
		return id16, false, "데이터 폴더에 쓸 수 없음: " + err.Error()
	}
	fail := func(err error) (string, bool, string) {
		os.RemoveAll(work)
		return id16, false, err.Error()
	}
	var discs []modDisc
	for i, sp := range discSpecs {
		n := i + 1
		dst := filepath.Join(work, fmt.Sprintf("disc%d.bin", n))
		if err := copyDisc(srcs[i], dst, fmt.Sprintf("CD%d", n), quiet); err != nil {
			return fail(fmt.Errorf("CD%d 를 넣지 못함(디스크 공간을 확인하세요): %v", n, err))
		}
		if info, err := os.Stat(dst); err != nil || info.Size() != sp.korSize {
			return fail(fmt.Errorf("CD%d 크기가 맞지 않음", n))
		}
		if err := os.WriteFile(filepath.Join(work, fmt.Sprintf("disc%d.cue", n)), []byte(modCue(n)), 0o644); err != nil {
			return fail(err)
		}
		discs = append(discs, modDisc{n, sp.korSize, strings.ToLower(doc.Discs[i])})
	}
	if jpPage == nil {
		jpPage = loadJPPage(game)
	}
	atlas := laAtlas(dialogueAtlasPNG, "dialogue")
	nb := genPage(doc, atlas, jpPage)
	if err := os.WriteFile(filepath.Join(work, pageName), nb, 0o644); err != nil {
		return fail(err)
	}
	if err := os.WriteFile(filepath.Join(work, pageMark), []byte(sha256Hex(nb)+"\n"+doc.Suite.ID+"\n"), 0o644); err != nil {
		return fail(err)
	}
	facts := modFacts{Format: 1, ID: id, Name: "한국어", Imported: time.Now().UTC().Format("2006-01-02T15:04:05Z"), Discs: discs,
		Takes: modTakes{622, 483, true, true, 1, true, true, 2, 71, true}, No: modNo{true, 49}}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", " ")
	must(enc.Encode(facts))
	if err := os.WriteFile(filepath.Join(work, "mod.json"), buf.Bytes(), 0o644); err != nil {
		return fail(err)
	}
	if err := os.Rename(work, final); err != nil {
		return fail(err)
	}
	// 이미 언어를 고른 적이 있는 데이터 폴더면(첫 실행 언어 화면이 다시 안 나옴) 한국어 모드를 골라 둔다
	st := filepath.Join(dd, "cards", "settings.txt")
	if settingsHas(st, "language") {
		if err := setSettings(st, [][2]string{{"language", "us"}, {"language_ready", "us"}, {"mod", id16}}); err != nil {
			say("      (게임 설정에 한국어를 골라 두지 못했습니다: 게임 옵션에서 고르세요)\n")
		}
	}
	return id16, true, ""
}
