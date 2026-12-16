package main

// 제노기어스 아틀라스(XenoAtlas) 한국어 패치 설치기
// 사용자 PC의 XenoAtlas 파일만 읽어 한국어판 파일을 그 자리에서 만든다.
// 이 프로그램에는 XenoAtlas·제노기어스 원작 파일이나 폰트 파일이 들어 있지 않다.

import (
	"archive/zip"
	"bufio"
	"bytes"
	"crypto/md5"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"golang.org/x/image/font/opentype"
	"golang.org/x/image/font/sfnt"
)

const patchVersion = "1.0.1"
const markName = "한국어패치_설치정보.json"
const fontURL = "https://www.sebanggroup.com/download/SEBANG_GOTHIC_2.0_Regular.zip"
const fontPage = "https://www.sebanggroup.com/client/ko/company/font"
const launcherWin = "제노기어스 아틀라스 한국어판.bat"
const launcherLinux = "XenoAtlas_Korean.sh"

//go:embed data/ui_ko.json
var uiJSON []byte

//go:embed data/subtitles_ko.json
var subJSON []byte

var discMD5 = map[string]string{
	"110ece1c6b0fdcd443df340fa7db30f4": "북미판 원본 CD1",
	"f942f416066a6473226b21a1504416f3": "북미판 원본 CD2",
	"37cb975dd2ff5661cac9dfa2cc6a1b61": "한글패치 1.4 적용 CD1",
	"e1dc2089ca292cbb581c05c121b499b9": "한글패치 1.4 적용 CD2",
	"9494680ee2684c48d85ad117b01a7d66": "일본판 원본 CD1",
	"5dd1e0df1877a640c7e32e8ce49fb014": "일본판 원본 CD2",
}

type uiDoc struct {
	Build    string              `json:"build"`
	OrderLen int                 `json:"jp_order_length"`
	Hangul   string              `json:"hangul_ksx1001"`
	Scripts  map[string][]uiEdit `json:"scripts"`
	Files    map[string]struct {
		ReplaceText string `json:"replace_text"`
	} `json:"files"`
	JPPage struct {
		renderSpec
		TexturePrefix string `json:"texture_prefix"`
		Out           string `json:"out"`
	} `json:"jp_page"`
}

type subDoc struct {
	Glyphs    map[string][2]any `json:"glyphs"`
	RedSource map[string]string `json:"ko_red_source"`
	Render    struct {
		Page        string    `json:"page"`
		Cell        [2]int    `json:"cell"`
		Cols        int       `json:"cols"`
		Em          int       `json:"em"`
		Base        int       `json:"base"`
		X0          int       `json:"x0"`
		Ring        float64   `json:"ring"`
		Supersample int       `json:"supersample"`
		White       colorPair `json:"white"`
		Red         colorPair `json:"red"`
	} `json:"ko_render"`
}

type stop struct{ msg string }

func (s stop) Error() string { return s.msg }

func fail(format string, a ...any) { panic(stop{fmt.Sprintf(format, a...)}) }

func must(err error) {
	if err != nil {
		if s, ok := err.(stop); ok {
			panic(s)
		}
		panic(stop{err.Error()})
	}
}

var in = bufio.NewReader(os.Stdin)

// --yes: 묻는 곳마다 기본값(엔터)으로 진행 (자동 시험·일괄 설치용)
var autoYes = false

func ask(prompt string) string {
	fmt.Print(prompt)
	if autoYes {
		fmt.Println("(자동: 엔터)")
		return ""
	}
	s, _ := in.ReadString('\n')
	return strings.TrimSpace(s)
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

func isASCII(s string) bool {
	for _, r := range s {
		if r > 126 || r < 32 {
			return false
		}
	}
	return true
}

// ---------------------------------------------------------------- 폴더·빌드·글꼴

func gameMode(dir string) string {
	if exists(filepath.Join(dir, "XenoAtlas.pck")) {
		if exists(filepath.Join(dir, "XenoAtlas.exe")) {
			return "windows"
		}
		if exists(filepath.Join(dir, "XenoAtlas.x86_64")) {
			return "linux"
		}
	}
	return ""
}

func findGame(args []string, self string) string {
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

func checkBuild(game, want string) string {
	b, err := os.ReadFile(filepath.Join(game, "build_id.txt"))
	if err != nil {
		fail("build_id.txt 가 없습니다. 리눅스 전용판이면 XenoAtlas의 lay_pc_files.sh 를 먼저 실행하세요.")
	}
	first := strings.TrimSpace(strings.SplitN(string(b), "\n", 2)[0])
	if !strings.Contains(first, want) {
		fail("XenoAtlas 버전이 다릅니다.\n  지금 폴더: %s\n  이 패치가 맞춘 버전: build %s\n  패치가 새 버전에 맞게 나올 때까지 기다려 주세요.", first, want)
	}
	return first
}

func fontOK(path string) (*opentype.Font, bool) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, false
	}
	f, err := opentype.Parse(b)
	if err != nil {
		return nil, false
	}
	var buf sfnt.Buffer
	fam, _ := f.Name(&buf, sfnt.NameIDFamily)
	sub, _ := f.Name(&buf, sfnt.NameIDSubfamily)
	if strings.Contains(strings.ToUpper(fam), "SEBANG GOTHIC 2.0") && strings.EqualFold(strings.TrimSpace(sub), "Regular") {
		return f, true
	}
	return nil, false
}

func fontDirs(self string) []string {
	dirs := []string{filepath.Join(self, "font")}
	if runtime.GOOS == "windows" {
		if la := os.Getenv("LOCALAPPDATA"); la != "" {
			dirs = append(dirs, filepath.Join(la, "Microsoft", "Windows", "Fonts"))
		}
		w := os.Getenv("WINDIR")
		if w == "" {
			w = `C:\Windows`
		}
		dirs = append(dirs, filepath.Join(w, "Fonts"))
	} else {
		h, _ := os.UserHomeDir()
		dirs = append(dirs, filepath.Join(h, ".local/share/fonts"), filepath.Join(h, ".fonts"), "/usr/share/fonts", "/usr/local/share/fonts")
	}
	return dirs
}

func findFont(self string) (*opentype.Font, string) {
	var found []string
	for _, d := range fontDirs(self) {
		base := strings.Count(filepath.Clean(d), string(os.PathSeparator))
		filepath.Walk(d, func(p string, info os.FileInfo, err error) error {
			if err != nil {
				return nil
			}
			if info.IsDir() {
				if strings.Count(filepath.Clean(p), string(os.PathSeparator))-base > 4 {
					return filepath.SkipDir
				}
				return nil
			}
			low := strings.ToLower(info.Name())
			if (strings.HasSuffix(low, ".ttf") || strings.HasSuffix(low, ".otf")) && (strings.Contains(low, "sebang") || strings.Contains(info.Name(), "세방")) {
				found = append(found, p)
			}
			return nil
		})
	}
	sort.SliceStable(found, func(i, j int) bool {
		return strings.HasSuffix(strings.ToLower(found[i]), ".ttf") && !strings.HasSuffix(strings.ToLower(found[j]), ".ttf")
	})
	for _, p := range found {
		if f, ok := fontOK(p); ok {
			return f, p
		}
	}
	return nil, ""
}

func downloadFont(self string) (*opentype.Font, string) {
	fmt.Println()
	fmt.Println("세방고딕 2.0 Regular 글꼴이 없습니다.")
	fmt.Println("세방그룹 공식 사이트에서 받아 이 패치의 font 폴더에 넣습니다(약 2.4MB).")
	fmt.Println("  받는 곳: " + fontURL)
	a := strings.ToLower(ask("받을까요? [Y=예 / N=아니오, 엔터=예] "))
	if a == "n" || a == "no" || a == "아니오" {
		fail("글꼴이 없어 멈춥니다.\n  1) %s 에서 Regular를 받아 압축을 풉니다.\n  2) 「세방고딕 2.0_Regular.ttf」를 이 패치의 font 폴더에 넣고 다시 실행하세요.", fontPage)
	}
	cl := &http.Client{Timeout: 120 * time.Second}
	url := fontURL
	if u := os.Getenv("XENO_KO_FONT_URL"); u != "" { // 시험용
		url = u
	}
	resp, err := cl.Get(url)
	if err != nil {
		fail("글꼴을 받지 못했습니다(인터넷 연결 확인): %v\n  직접 받기: %s", err, fontPage)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		fail("글꼴을 받지 못했습니다(HTTP %d).\n  직접 받기: %s", resp.StatusCode, fontPage)
	}
	zb, err := io.ReadAll(resp.Body)
	must(err)
	zr, err := zip.NewReader(bytes.NewReader(zb), int64(len(zb)))
	if err != nil {
		fail("받은 글꼴 압축 파일을 열지 못했습니다: %v", err)
	}
	for _, zf := range zr.File {
		if !strings.HasSuffix(strings.ToLower(zf.Name), "regular.ttf") || strings.Contains(strings.ToLower(zf.Name), "italic") {
			continue
		}
		rc, err := zf.Open()
		must(err)
		data, err := io.ReadAll(rc)
		rc.Close()
		must(err)
		dir := filepath.Join(self, "font")
		must(os.MkdirAll(dir, 0o755))
		p := filepath.Join(dir, "세방고딕 2.0_Regular.ttf")
		must(os.WriteFile(p, data, 0o644))
		if f, ok := fontOK(p); ok {
			fmt.Println("  받았습니다: " + p)
			return f, p
		}
	}
	fail("받은 압축 파일에서 세방고딕 2.0 Regular TTF를 찾지 못했습니다.\n  직접 받기: %s", fontPage)
	return nil, ""
}

// ---------------------------------------------------------------- 디스크 확인

func md5File(p string) string {
	f, err := os.Open(p)
	if err != nil {
		return ""
	}
	defer f.Close()
	h := md5.New()
	io.Copy(h, f)
	return hex.EncodeToString(h.Sum(nil))
}

func checkDiscs(game string) {
	type res struct{ dir, name, what string }
	var out []res
	for _, sub := range []string{"Discs", "KOR", "KOR_mod"} {
		d := filepath.Join(game, sub)
		ents, err := os.ReadDir(d)
		if err != nil {
			continue
		}
		for _, e := range ents {
			if e.IsDir() || !strings.EqualFold(filepath.Ext(e.Name()), ".bin") {
				continue
			}
			fmt.Printf("  확인 중: %s\\%s\n", sub, e.Name())
			w, ok := discMD5[md5File(filepath.Join(d, e.Name()))]
			if !ok {
				w = "알 수 없는 디스크(다른 판본이거나 추출·패치가 잘못됨)"
			}
			out = append(out, res{sub, e.Name(), w})
		}
	}
	if len(out) == 0 {
		fmt.Println("  Discs·KOR 폴더에 bin 파일이 없어 확인을 건너뜁니다.")
		return
	}
	for _, r := range out {
		fmt.Printf("  %-8s %s → %s\n", r.dir, r.name, r.what)
	}
}

// ---------------------------------------------------------------- 설치 / 제거

func savePNG(p string, img image.Image) {
	must(os.MkdirAll(filepath.Dir(p), 0o755))
	f, err := os.Create(p)
	must(err)
	must(png.Encode(f, img))
	must(f.Close())
}

func linkOrCopy(src, dst string) {
	os.Remove(dst)
	if err := os.Link(src, dst); err == nil {
		return
	}
	in, err := os.Open(src)
	must(err)
	defer in.Close()
	out, err := os.Create(dst)
	must(err)
	_, err = io.Copy(out, in)
	must(err)
	must(out.Close())
}

func install(game, self string) {
	var ui uiDoc
	must(json.Unmarshal(uiJSON, &ui))
	var sub subDoc
	must(json.Unmarshal(subJSON, &sub))
	mode := gameMode(game)

	fmt.Println("빌드 확인: " + checkBuild(game, ui.Build) + "  ✔")
	otf, fpath := findFont(self)
	if otf == nil {
		otf, fpath = downloadFont(self)
	}
	fmt.Println("글꼴: " + fpath + "  ✔")
	fmt.Println()

	pck, err := openPck(filepath.Join(game, "XenoAtlas.pck"))
	must(err)
	hangul := []rune(ui.Hangul)

	fmt.Println("[1/5] 메뉴 한국어 번역 적용...")
	repl := map[string][]byte{}
	var order []string
	names := make([]string, 0, len(ui.Scripts))
	for k := range ui.Scripts {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, name := range names {
		raw, err := pck.read(name)
		must(err)
		nb, err := gdcPatch(raw, ui.Scripts[name], ui.Hangul, name)
		must(err)
		repl[name] = nb
		order = append(order, name)
	}
	fnames := make([]string, 0, len(ui.Files))
	for k := range ui.Files {
		fnames = append(fnames, k)
	}
	sort.Strings(fnames)
	for _, name := range fnames {
		if _, ok := pck.entries[name]; ok {
			repl[name] = []byte(ui.Files[name].ReplaceText)
			order = append(order, name)
		}
	}
	must(writePck(pck, filepath.Join(game, "XenoAtlas_ko.pck"), repl, order))
	fmt.Printf("      %d개 수정 → XenoAtlas_ko.pck  ✔\n", len(order))

	fmt.Println("[2/5] 메뉴 글꼴(한글 2350자) 만들기... 잠시 기다려 주세요")
	jp := ui.JPPage
	var tex string
	for _, k := range pck.order {
		if strings.HasPrefix(k, jp.TexturePrefix) && strings.HasSuffix(k, ".ctex") {
			tex = k
			break
		}
	}
	if tex == "" {
		fail("XenoAtlas.pck 안에서 일본어 글꼴 텍스처를 찾지 못했습니다.")
	}
	tb, err := pck.read(tex)
	must(err)
	orig, err := ctexImage(tb)
	must(err)
	cw, chh, cols := jp.Cell[0], jp.Cell[1], jp.Cols
	total := ui.OrderLen + len(hangul)
	rows := (total + cols - 1) / cols
	page := image.NewNRGBA(image.Rect(0, 0, cols*cw, rows*chh))
	for y := 0; y < orig.Bounds().Dy() && y < rows*chh; y++ {
		so := orig.PixOffset(0, y)
		copy(page.Pix[page.PixOffset(0, y):page.PixOffset(0, y)+orig.Bounds().Dx()*4], orig.Pix[so:so+orig.Bounds().Dx()*4])
	}
	cells, err := renderCells(hangul, otf, cw, chh, jp.Em, jp.Base, jp.X0, jp.Ring, jp.Supersample, jp.Core, jp.RingRGB, cols)
	must(err)
	for k := range hangul {
		putCell(page, cells, k, ui.OrderLen+k, cols, cw, chh)
	}
	savePNG(filepath.Join(game, filepath.FromSlash(jp.Out)), page)
	caps := installPadCaps(game, pck) // 패드 보기·메뉴 버튼 아이콘을 실제 모양으로
	fmt.Println("      ✔")

	fmt.Println("[3/5] 동영상 한국어 자막 넣기...")
	rs := sub.Render
	byCell := map[int]string{}
	maxCell := 0
	for ch, g := range sub.Glyphs {
		code := int(g[1].(float64))
		byCell[code-16] = ch
		if code-16 > maxCell {
			maxCell = code - 16
		}
	}
	white := make([]rune, maxCell+1)
	red := make([]rune, maxCell+1)
	for i := 0; i <= maxCell; i++ {
		white[i], red[i] = ' ', ' '
		ch := byCell[i]
		if src, ok := sub.RedSource[ch]; ok {
			red[i] = []rune(src)[0]
		} else if ch != "" {
			white[i] = []rune(ch)[0]
		}
	}
	wImg, err := renderCells(white, otf, rs.Cell[0], rs.Cell[1], rs.Em, rs.Base, rs.X0, rs.Ring, rs.Supersample, rs.White.Core, rs.White.Ring, rs.Cols)
	must(err)
	rImg, err := renderCells(red, otf, rs.Cell[0], rs.Cell[1], rs.Em, rs.Base, rs.X0, rs.Ring, rs.Supersample, rs.Red.Core, rs.Red.Ring, rs.Cols)
	must(err)
	for i := 0; i <= maxCell; i++ {
		if red[i] != ' ' {
			putCell(wImg, rImg, i, i, rs.Cols, rs.Cell[0], rs.Cell[1])
		}
	}
	savePNG(filepath.Join(game, "godot", "data", "display", filepath.FromSlash(rs.Page)), wImg)
	ms := filepath.Join(game, "movie_subtitles")
	must(os.MkdirAll(ms, 0o755))
	jpj := filepath.Join(ms, "jp.json")
	if old, err := os.ReadFile(jpj); err == nil && !bytes.Contains(old, []byte("ko_render")) {
		os.WriteFile(jpj+".원본", old, 0o644)
	}
	must(os.WriteFile(jpj, subJSON, 0o644))
	fmt.Println("      ✔")

	fmt.Println("[4/5] 대사 글꼴(HD 한글) 바꾸기...")
	if done, found := applyDialogueFont(game, otf, orig, false); found == 0 {
		fmt.Println("      게임에서 아직 한글패치를 가져오지 않아 건너뜁니다.")
		fmt.Println("      가져온 뒤(가이드 5단계)에는 실행할 때 자동으로 바뀝니다.")
	} else {
		fmt.Printf("      %d곳 바꿈  ✔\n", done)
	}

	fmt.Println("[5/5] 실행 파일 만들기...")
	files := []string{"XenoAtlas_ko.pck", jp.Out, "godot/data/display/" + rs.Page, "movie_subtitles/jp.json"}
	files = append(files, caps...)
	launcher := launcherWin
	rel, rerr := filepath.Rel(game, self)
	hook := rerr == nil && rel != "." && !strings.HasPrefix(rel, "..") && isASCII(rel)
	if mode == "windows" {
		linkOrCopy(filepath.Join(game, "XenoAtlas.exe"), filepath.Join(game, "XenoAtlas_ko.exe"))
		bat := "@echo off\r\ncd /d \"%~dp0\"\r\nset \"ATLAS_CRASH_SEND=0\"\r\n"
		if hook {
			// 한글패치를 가져온 뒤 게임이 만든 대사 글꼴을 HD 한글로 바꾼다(이미 바뀌었으면 바로 끝남)
			bat += "for %%f in (\"%~dp0" + strings.ReplaceAll(rel, "/", "\\") + "\\*.exe\") do \"%%f\" --font-only --quiet --no-pause \"%~dp0.\"\r\n"
		}
		bat += "start \"\" \"%~dp0XenoAtlas_ko.exe\"\r\n"
		must(os.WriteFile(filepath.Join(game, launcherWin), []byte(bat), 0o644))
		files = append(files, "XenoAtlas_ko.exe", launcherWin)
	} else {
		launcher = launcherLinux
		exe := filepath.Join(game, "XenoAtlas_ko.x86_64")
		linkOrCopy(filepath.Join(game, "XenoAtlas.x86_64"), exe)
		os.Chmod(exe, 0o755)
		sh := "#!/bin/bash\n# 제노기어스 아틀라스 한국어판 실행\n" +
			"DIR=\"$(cd \"$(dirname \"$(readlink -f \"$0\")\")\" && pwd)\"\nexport ATLAS_CRASH_SEND=0\n"
		if hook {
			sh += "P=\"$DIR/" + filepath.ToSlash(rel) + "/xenoatlas-ko-patch-linux\"\n[ -x \"$P\" ] && \"$P\" --font-only --quiet --no-pause \"$DIR\" >/dev/null 2>&1\n"
		}
		sh += "exec \"$DIR/XenoAtlas_ko.x86_64\" \"$@\"\n"
		must(os.WriteFile(filepath.Join(game, launcherLinux), []byte(sh), 0o755))
		files = append(files, "XenoAtlas_ko.x86_64", launcherLinux)
	}
	mk, _ := json.MarshalIndent(map[string]any{"patch": "XenoAtlas 한국어 패치", "version": patchVersion, "build": ui.Build, "files": files}, "", " ")
	must(os.WriteFile(filepath.Join(game, markName), mk, 0o644))
	fmt.Println("      ✔")

	fmt.Println()
	fmt.Println("디스크 확인(있을 때만)...")
	checkDiscs(game)

	fmt.Println()
	fmt.Println("==================================================")
	fmt.Println(" 설치가 끝났습니다.")
	fmt.Println("==================================================")
	if mode == "windows" {
		fmt.Println(" 이제 XenoAtlas 폴더의 「" + launcherWin + "」로 실행하세요.")
	} else {
		fmt.Println(" 이제 XenoAtlas 폴더의 " + launcherLinux + " 로 실행하세요.")
	}
	fmt.Println(" 첫 실행 때 게임 안에서 KOR 폴더를 「언어 패치 가져오기」로 가져옵니다(가이드 5단계).")
	if !hook {
		fmt.Println(" 가져온 뒤에는 게임을 끄고 이 설치 프로그램을 한 번 더 실행하세요(대사 글꼴을 HD 한글로 바꿈).")
	}
	_ = launcher
}

func uninstall(game string) {
	p := filepath.Join(game, markName)
	b, err := os.ReadFile(p)
	if err != nil {
		fail("이 폴더에는 한국어 패치 설치 정보가 없습니다.")
	}
	var info struct {
		Files []string `json:"files"`
	}
	must(json.Unmarshal(b, &info))
	for _, rel := range info.Files {
		q := filepath.Join(game, filepath.FromSlash(rel))
		if exists(q) {
			os.Remove(q)
			fmt.Println("  지움: " + rel)
		}
	}
	restoreDialogueFont(game)
	ms := filepath.Join(game, "movie_subtitles", "jp.json")
	if exists(ms + ".원본") {
		os.Rename(ms+".원본", ms)
	}
	os.Remove(p)
	fmt.Println()
	fmt.Println("한국어 패치를 제거했습니다. 원래 XenoAtlas 실행 파일로 실행하면 됩니다.")
}

func main() {
	consoleSetup()
	code := run()
	if interactive() {
		fmt.Println()
		ask("엔터를 누르면 창이 닫힙니다.")
	}
	os.Exit(code)
}

func run() (code int) {
	defer func() {
		if r := recover(); r != nil {
			fmt.Println()
			if s, ok := r.(stop); ok {
				fmt.Println("[멈춤] " + s.msg)
			} else {
				fmt.Printf("[오류] %v\n", r)
			}
			code = 1
		}
	}()
	exe, _ := os.Executable()
	self := filepath.Dir(exe)
	args := os.Args[1:]
	uninstallFlag, fontOnly, quiet := false, false, false
	for _, a := range args {
		switch a {
		case "--uninstall":
			uninstallFlag = true
		case "--yes":
			autoYes = true
		case "--font-only":
			fontOnly = true
		case "--quiet":
			quiet = true
		}
	}
	if fontOnly {
		// 실행기에서 부름: 가져온 한글패치의 대사 글꼴만 HD 한글로 (조용히, 실패해도 게임은 그대로 켜짐)
		game := findGame(args, self)
		if game == "" {
			return 0
		}
		otf, _ := findFont(self)
		if otf == nil {
			if !quiet {
				fmt.Println("세방고딕 글꼴을 찾지 못해 대사 글꼴을 바꾸지 않았습니다.")
			}
			return 0
		}
		done, found := applyDialogueFont(game, otf, nil, quiet)
		if !quiet {
			fmt.Printf("대사 글꼴: 가져온 한글패치 %d곳 중 %d곳 바꿈\n", found, done)
		}
		return 0
	}
	fmt.Println("==================================================")
	fmt.Println(" 제노기어스 아틀라스 한국어 패치 " + patchVersion)
	fmt.Println("==================================================")
	game := findGame(args, self)
	if game == "" {
		fail("XenoAtlas 폴더를 찾지 못했습니다.\n  이 패치 폴더(XenoAtlas-Korean)를 XenoAtlas.exe 가 있는 폴더 안에 넣고 다시 실행하세요.\n  (압축 파일 안에서 바로 실행하면 안 됩니다. 먼저 압축을 푸세요.)")
	}
	fmt.Println("XenoAtlas 폴더: " + game)
	if uninstallFlag {
		uninstall(game)
		return 0
	}
	if exists(filepath.Join(game, markName)) {
		fmt.Println()
		fmt.Println("이미 한국어 패치가 설치되어 있습니다.")
		a := ask("  1 = 다시 설치,  2 = 제거  [엔터=1] : ")
		if a == "2" {
			uninstall(game)
			return 0
		}
	}
	install(game, self)
	return 0
}
