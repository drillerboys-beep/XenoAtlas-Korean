package main

// 제노기어스 아틀라스(XenoAtlas) 한국어 패치 설치기
// 사용자 PC의 XenoAtlas 파일만 읽어 한국어판 파일을 그 자리에서 만든다.
// 이 프로그램에는 XenoAtlas·제노기어스 원작 파일이나 폰트 파일이 들어 있지 않다.
// 한국어 글자는 SUITE 글꼴(SIL OFL 1.1)로 미리 그려 둔 그림을 쓴다.

import (
	"bufio"
	"crypto/md5"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
)

const patchVersion = "1.4.2"
const markName = "한국어패치_설치정보.json"
const launcherWin = "제노기어스 아틀라스 한국어판.bat"    // 예비(같은 일을 함)
const launcherExeWin = "제노기어스 아틀라스 한국어판.exe" // 실행기: 이 프로그램의 사본
const koPatchLinux = koStore + "/xenoatlas-ko-patch-linux"
const koPatchWin = koStore + "/ko-patch.exe" // .bat 이 부르는 사본(영문 이름)
const launcherLinux = "XenoAtlas_Korean.sh"

//go:embed data/ui_ko.json
var uiJSON []byte

//go:embed data/subtitles_ko.json
var subJSON []byte

//go:embed data/ui_hangul_la.png
var uiHangulPNG []byte

//go:embed data/us_ascii_la.png
var usASCIIPNG []byte

//go:embed data/subtitles_ko_la.png
var subAtlasPNG []byte

var discMD5 = map[string]string{
	"110ece1c6b0fdcd443df340fa7db30f4": "북미판 원본 CD1",
	"f942f416066a6473226b21a1504416f3": "북미판 원본 CD2",
	"37cb975dd2ff5661cac9dfa2cc6a1b61": "한글패치 1.4 적용 CD1",
	"e1dc2089ca292cbb581c05c121b499b9": "한글패치 1.4 적용 CD2",
	"fbfc4e16f1d0db5f7ddabf2e0e51f6ce": "한글패치 1.4 적용 CD1 (대사 속 버튼 글자 보정)",
	"9b3738f3b145e1c628d32feab079944c": "한글패치 1.4 적용 CD2 (대사 속 버튼 글자 보정)",
	"9494680ee2684c48d85ad117b01a7d66": "일본판 원본 CD1",
	"5dd1e0df1877a640c7e32e8ce49fb014": "일본판 원본 CD2",
}

type uiDoc struct {
	Build    string              `json:"build"`
	Builds   []string            `json:"builds"` // 이 패치가 확인한 XenoAtlas 빌드들
	Live     []liveFile          `json:"live"`   // 한국어판을 실행하는 동안만 제자리에 놓는 그림
	OrderLen int                 `json:"jp_order_length"`
	Hangul   string              `json:"hangul_ksx1001"`
	Scripts  map[string][]uiEdit `json:"scripts"`
	Files    map[string]struct {
		ReplaceText string `json:"replace_text"`
	} `json:"files"`
	JPPage pageSpec `json:"jp_page"`
	USPage pageSpec `json:"us_page"`
}

// 메뉴 글꼴 페이지: pck 안 원래 텍스처를 바탕으로 SUITE 칸을 붙여 out 에 쓴다
type pageSpec struct {
	TexturePrefix string     `json:"texture_prefix"`
	Out           string     `json:"out"`
	Cell          [2]int     `json:"cell"`
	Cols          int        `json:"cols"`
	Core          [3]float64 `json:"core"`
	RingRGB       [3]float64 `json:"ring_rgb"`
	Cells         []int      `json:"cells"`
}

type subDoc struct {
	Glyphs    map[string][2]any `json:"glyphs"`
	RedSource map[string]string `json:"ko_red_source"`
	Render    struct {
		Page     string    `json:"page"`
		Cell     [2]int    `json:"cell"`
		Cols     int       `json:"cols"`
		White    colorPair `json:"white"`
		Red      colorPair `json:"red"`
		RedCells []int     `json:"red_cells"`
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
	s, err := in.ReadString('\n')
	if err != nil && s == "" {
		askEOF = true // 입력을 받을 수 없음(창 없이 불렸거나 입력이 끊김): 물어서 정하는 일은 하지 않는다
	}
	return strings.TrimSpace(s)
}

// askEOF: 마지막 ask 가 답을 받지 못했는지
var askEOF = false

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

// checkBuild: build_id.txt 를 읽어 (첫 줄, 빌드, 이 패치가 확인한 빌드인지) 를 돌려준다.
// 모르는 빌드(XenoAtlas 가 새로 업데이트된 경우)도 멈추지 않는다: 번역은 문구로 찾아 넣고 못 찾은 것만 건너뛴다.
func checkBuild(game string, known []string) (string, string, bool) {
	b, err := os.ReadFile(filepath.Join(game, "build_id.txt"))
	if err != nil {
		fail("build_id.txt 파일이 없습니다. 리눅스 전용판이면 XenoAtlas의 lay_pc_files.sh를 먼저 실행하세요.")
	}
	first := strings.TrimSpace(strings.SplitN(string(b), "\n", 2)[0])
	for _, k := range known {
		if strings.Contains(first, k) {
			return first, k, true
		}
	}
	build := ""
	for _, line := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(line, "build ") {
			build = strings.TrimSpace(line[6:])
		}
	}
	return first, build, false
}

// ---------------------------------------------------------------- 디스크 확인

var md5Cache = map[string]string{}

func md5File(p string) string {
	info, err := os.Stat(p)
	if err != nil {
		return ""
	}
	key := fmt.Sprintf("%s|%d|%d", p, info.Size(), info.ModTime().UnixNano())
	if v, ok := md5Cache[key]; ok {
		return v
	}
	f, err := os.Open(p)
	if err != nil {
		return ""
	}
	defer f.Close()
	h := md5.New()
	io.Copy(h, f)
	v := hex.EncodeToString(h.Sum(nil))
	md5Cache[key] = v
	return v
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

func install(game, self string, rebuild bool) {
	var ui uiDoc
	must(json.Unmarshal(uiJSON, &ui))
	var sub subDoc
	must(json.Unmarshal(subJSON, &sub))
	mode := gameMode(game)

	builds := ui.Builds
	if len(builds) == 0 {
		builds = []string{ui.Build}
	}
	line, build, known := checkBuild(game, builds)
	if known {
		fmt.Println("빌드 확인: " + line + "  ✔")
	} else {
		fmt.Println("빌드 확인: " + line)
		fmt.Println("  ※ 이 패치가 아직 확인하지 않은 XenoAtlas 빌드입니다(" + strings.Join(builds, ", ") + " 에 맞춤).")
		fmt.Println("    번역은 문구로 찾아 넣고, 못 찾은 곳은 원래 문구로 둡니다. 새 패치가 나오면 다시 설치하세요.")
	}
	fmt.Println("글꼴: SUITE (패치에 그려 둔 글자 그림)  ✔")
	fmt.Println()
	prev, _ := readMark(game)

	pck, err := openPck(filepath.Join(game, "XenoAtlas.pck"))
	must(err)
	hangul := []rune(ui.Hangul)

	fmt.Println("[1/6] 메뉴 한국어 번역 적용...")
	repl := map[string][]byte{}
	var order []string
	skippedAll := 0
	names := make([]string, 0, len(ui.Scripts))
	for k := range ui.Scripts {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, name := range names {
		if _, ok := pck.entries[name]; !ok {
			// 다른 빌드에만 있는 스크립트(예: 98f7f601a 의 data_folder_page). 이 빌드에 쓸 항목이 있을 때만 문제다.
			n := 0
			for _, e := range ui.Scripts[name] {
				if e.forBuild(build, known) {
					n++
				}
			}
			if known && n > 0 {
				fail("XenoAtlas.pck 안에 %s 파일이 없습니다. 버전이 다릅니다", name)
			}
			skippedAll += n
			continue
		}
		use := 0
		for _, e := range ui.Scripts[name] {
			if e.forBuild(build, known) {
				use++
			}
		}
		if use == 0 {
			// 이 빌드에 쓸 항목이 없는 스크립트(예: 865b262f2 에서 생긴 문구만 있는 스크립트)는 원래대로 둔다
			continue
		}
		raw, err := pck.read(name)
		must(err)
		nb, sk, err := gdcPatch(raw, ui.Scripts[name], ui.Hangul, name, build, known)
		must(err)
		skippedAll += sk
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
	if skippedAll > 0 {
		fmt.Printf("      (새 빌드에서 찾지 못해 건너뛴 문구 %d곳 - 원래 문구로 나옵니다)\n", skippedAll)
	}

	fmt.Println("[2/6] 메뉴 글꼴(한글 2350자, 영문·숫자) 만들기...")
	jp := ui.JPPage
	orig := pckTexture(pck, jp.TexturePrefix)
	cw, chh, cols := jp.Cell[0], jp.Cell[1], jp.Cols
	total := ui.OrderLen + len(hangul)
	rows := (total + cols - 1) / cols
	page := image.NewNRGBA(image.Rect(0, 0, cols*cw, rows*chh))
	for y := 0; y < orig.Bounds().Dy() && y < rows*chh; y++ {
		so := orig.PixOffset(0, y)
		copy(page.Pix[page.PixOffset(0, y):page.PixOffset(0, y)+orig.Bounds().Dx()*4], orig.Pix[so:so+orig.Bounds().Dx()*4])
	}
	ha := laAtlas(uiHangulPNG, "ui")
	if ha.Bounds().Dx() != cols*cw || ha.Bounds().Dy() < ((len(hangul)+cols-1)/cols)*chh {
		fail("내장 메뉴 한글 그림의 크기가 다릅니다.")
	}
	for k := range hangul {
		paintCell(page, ha, k, ui.OrderLen+k, cols, cw, chh, colorPair{Core: jp.Core, Ring: jp.RingRGB})
	}
	savePNG(filepath.Join(game, filepath.FromSlash(jp.Out)), page)
	// 영문·숫자: 원래 영문 페이지(dialogue_font_x8.png)의 사본에 SUITE 칸을 붙인다. 원래 파일은 건드리지 않는다.
	us := ui.USPage
	usp := pckTexture(pck, us.TexturePrefix)
	ua := laAtlas(usASCIIPNG, "us")
	for k, c := range us.Cells {
		paintCell(usp, ua, k, c, us.Cols, us.Cell[0], us.Cell[1], colorPair{Core: us.Core, Ring: us.RingRGB})
	}
	savePNG(filepath.Join(game, filepath.FromSlash(us.Out)), usp)
	caps := installPadCaps(game, pck) // 패드 보기·메뉴 버튼 아이콘을 실제 모양으로
	fmt.Println("      ✔")

	fmt.Println("[3/6] 동영상 한국어 자막 넣기...")
	endingSum := installSubtitles(game, sub, false)
	fmt.Println("      ✔")

	rel, rerr := filepath.Rel(game, self)
	hook := rerr == nil && rel != "." && !strings.HasPrefix(rel, "..") && isASCII(rel)

	fmt.Println("[4/6] 실행 파일 만들기...")
	files := []string{"XenoAtlas_ko.pck", jp.Out, us.Out, "godot/data/display/" + sub.Render.Page, "movie_subtitles/jp.json"}
	files = append(files, caps...)
	if mode == "windows" {
		linkOrCopy(filepath.Join(game, "XenoAtlas.exe"), filepath.Join(game, "XenoAtlas_ko.exe"))
		// 실행기(.exe): 이 프로그램의 사본을 게임 폴더에 둔다. .bat(예비)도 그 사본을 부른다.
		placed := placeSelf(game)
		batRel, batHook := rel, hook
		if hasString(placed, koPatchWin) {
			batRel, batHook = koStore, true
		}
		must(os.WriteFile(filepath.Join(game, launcherWin), []byte(winLauncher(batRel, batHook, koModID(koDoc())[:16])), 0o644))
		files = append(files, "XenoAtlas_ko.exe", launcherWin)
		files = append(files, placed...)
	} else {
		exe := filepath.Join(game, "XenoAtlas_ko.x86_64")
		linkOrCopy(filepath.Join(game, "XenoAtlas.x86_64"), exe)
		os.Chmod(exe, 0o755)
		placed := placeSelf(game)
		must(os.WriteFile(filepath.Join(game, launcherLinux), []byte(linuxLauncher(rel, hook, koModID(koDoc())[:16], hasString(placed, koPatchLinux))), 0o755))
		files = append(files, "XenoAtlas_ko.x86_64", launcherLinux)
		files = append(files, placed...)
	}
	// 예전 판이 원래 이름 위에 덮어 두었던 그림(1.1.x 까지): 새 판은 쓰지 않으므로 치운다
	removeLive(game, ui.Live)
	keep := map[string]bool{}
	for _, f := range files {
		keep[f] = true
	}
	for _, f := range prev.Files {
		if !keep[f] {
			q := filepath.Join(game, filepath.FromSlash(f))
			if exists(q) {
				os.Remove(q)
				fmt.Println("      예전 판 파일 치움: " + f)
			}
		}
	}
	writeMark(game, markInfo{Patch: "XenoAtlas 한국어 패치", Version: patchVersion, Build: build, Source: pckSig(game), Files: files, Live: ui.Live, Ending: endingSum, AutoMods: prev.AutoMods, ModSeen: prev.ModSeen})
	rememberGame(game)
	fmt.Println("      ✔")
	if rebuild {
		return
	}

	fmt.Println("[5/6] 디스크 확인 (한글패치 디스크가 없으면 만들기)...")
	if dd := gameDataDir(game, false); dd != "" && exists(filepath.Join(dd, "mods", koModID(koDoc())[:16], "mod.json")) && !hasAnyBin(filepath.Join(game, "KOR")) {
		// 한글패치가 이미 게임에 들어 있고 KOR 을 지운 PC: 디스크를 다시 만들 필요가 없다
		fmt.Println("      한글패치가 이미 게임에 들어 있습니다. 디스크 파일은 없어도 됩니다.")
	} else {
		fillDiscs(game)
		makeKOR(game)
	}
	checkDiscs(game)

	fmt.Println("[6/6] 게임에 한글패치 넣기 · 대사 글꼴(HD 한글)...")
	dd := gameDataDir(game, false)
	id16, created, why := ensureKoreanMod(game, dd, orig, false)
	if created {
		m, _ := readMark(game)
		m.AutoMods = append(m.AutoMods, dd)
		writeMark(game, m)
		fmt.Println("      한글패치를 넣었습니다 → " + filepath.Join(dd, "mods", id16))
	} else if why == "" {
		fmt.Println("      이미 들어 있음 → " + filepath.Join(dd, "mods", id16))
		if m, _ := readMark(game); !hasString(m.AutoMods, dd) && !hasString(m.ModSeen, dd) {
			// 처음 확인한 곳: 한글패치를 가져만 두고 「이 언어 쓰기」를 한 번도 고르지 않았으면 골라 둔다(한 번만)
			if selectKoreanIfNeverChosen(dd, id16) {
				fmt.Println("      게임 대사 언어를 「한국어」로 골라 두었습니다(바꾸려면 ATLAS 옵션 → 언어와 모드).")
			}
			m.ModSeen = append(m.ModSeen, dd)
			writeMark(game, m)
		}
	}
	fixButtonsAt(game, dd, false)
	done, imported := applyDialogueFont(game, orig, true)
	if imported > 0 {
		if done > 0 {
			fmt.Printf("      대사 글꼴 %d곳 HD 한글로 바꿈\n", done)
		}
		fmt.Println("      ✔")
	} else if why != "" && mode == "windows" && runtime.GOOS != "windows" {
		fmt.Println("      (스팀덱 Proton: 스팀에서 처음 켤 때 넣습니다)")
	} else if why != "" {
		fmt.Println("      넣지 못했습니다: " + why)
	}

	fmt.Println()
	fmt.Println("==================================================")
	fmt.Println(" 설치가 끝났습니다.")
	fmt.Println("==================================================")
	run := launcherLinux
	if mode == "windows" {
		run = launcherWin
		if exists(filepath.Join(game, launcherExeWin)) {
			run = launcherExeWin
		}
	}
	if mode == "windows" && runtime.GOOS != "windows" {
		fmt.Println(" 스팀덱(Proton): 스팀의 시작 옵션으로 켭니다(스팀덱_준비.sh 가 알려 주는 한 줄).")
	} else {
		fmt.Println(" 앞으로는 XenoAtlas 폴더의 「" + run + "」로 켜면 됩니다.")
	}
	if created {
		fmt.Println(" 한글패치도 게임에 넣어 두었습니다. 첫 실행 때 언어 화면은 저절로 「한국어」로 넘어갑니다.")
	} else if imported == 0 && mode == "windows" && runtime.GOOS != "windows" {
		fmt.Println(" 한글패치는 스팀에서 처음 켤 때 저절로 게임에 들어갑니다(KOR 폴더가 있어야 함, 1분 안쪽).")
	} else if imported == 0 {
		fmt.Println(" ※ 한글패치를 게임에 넣지 못했습니다(위 [5/6]·[6/6] 줄 참고). 그 줄대로 파일을 두고 이 프로그램을 다시 실행하세요.")
	}
	fmt.Println(" XenoAtlas 공식 업데이트는 그대로 받으면 됩니다. 한국어판은 저절로 새 버전에 맞춰집니다.")
}

// placeSelf: 이 프로그램의 사본을 게임 폴더에 둔다.
//
//	윈도우: 「제노기어스 아틀라스 한국어판.exe」(실행기)와 xenoatlas_ko\ko-patch.exe(.bat 이 부름)
//	리눅스 전용판: xenoatlas_ko/xenoatlas-ko-patch-linux (XenoAtlas_Korean.sh 가 부름)
//
// 패치 폴더가 어디에 있든(지워도) 실행기가 혼자 돌게 하려는 것. 같은 드라이브면 하드 링크라 용량이 늘지 않는다.
// 지금 돌고 있는 파일 자신은 건드리지 않는다. 돌려주는 값은 게임 폴더 기준 경로들.
func placeSelf(game string) []string {
	var targets []string
	switch {
	case gameMode(game) == "windows" && (runtime.GOOS == "windows" || os.Getenv("XA_PLACE_SELF") != ""):
		targets = []string{koPatchWin, launcherExeWin}
	case gameMode(game) == "linux" && runtime.GOOS == "linux":
		targets = []string{koPatchLinux}
	default:
		// 리눅스 프로그램으로 윈도우판에 설치(스팀덱 Proton): PC에서 두었던 실행기가 있으면 목록에만 남긴다
		var keep []string
		for _, rel := range []string{koPatchWin, launcherExeWin} {
			if exists(filepath.Join(game, filepath.FromSlash(rel))) {
				keep = append(keep, rel)
			}
		}
		return keep
	}
	exe, err := os.Executable()
	if err != nil {
		return nil
	}
	me, err := os.Stat(exe)
	if err != nil {
		return nil
	}
	var out []string
	for _, rel := range targets {
		dst := filepath.Join(game, filepath.FromSlash(rel))
		if rel == launcherExeWin && runtime.GOOS == "windows" && !samePath(dst, exe) {
			// 실행기는 XenoAtlas.exe 와 같은 아이콘을 입힌 따로 된 사본으로 둔다(하드 링크면 설치 프로그램까지 바뀌므로)
			if placeLauncherWithIcon(game, exe, dst) {
				out = append(out, rel)
				continue
			}
		}
		if st, err := os.Stat(dst); err == nil && os.SameFile(st, me) {
			out = append(out, rel) // 이미 같은 파일(하드 링크이거나 지금 돌고 있는 그 파일)
			continue
		}
		if os.MkdirAll(filepath.Dir(dst), 0o755) != nil {
			continue
		}
		if exists(dst) && os.Remove(dst) != nil {
			// 쓰는 중(실행기가 켜져 있음): 이름을 바꿔 비켜 두고 새로 둔다. 안 되면 예전 것을 그대로 쓴다
			old := dst + ".old"
			os.Remove(old)
			if os.Rename(dst, old) != nil {
				out = append(out, rel)
				continue
			}
		}
		if os.Link(exe, dst) != nil {
			b, err := os.ReadFile(exe)
			if err != nil || os.WriteFile(dst, b, 0o755) != nil {
				continue
			}
		}
		os.Chmod(dst, 0o755)
		out = append(out, rel)
	}
	return out
}

// placeLauncherWithIcon: 이 프로그램을 복사해 XenoAtlas.exe 의 아이콘을 입힌 뒤 실행기 자리에 둔다.
// XenoAtlas 그림은 배포 파일에 들어 있지 않고, 사용자 PC의 XenoAtlas.exe 에서 그때 읽는다. 잘 안 되면 false(그냥 사본을 둠).
func placeLauncherWithIcon(game, exe, dst string) bool {
	ic, err := readExeIcons(filepath.Join(game, "XenoAtlas.exe"))
	if err != nil {
		logLine(game, "실행기 아이콘: XenoAtlas.exe 에서 읽지 못함(%v)", err)
		return false
	}
	b, err := os.ReadFile(exe)
	if err != nil {
		return false
	}
	tmp := dst + ".new"
	os.Remove(tmp)
	if os.WriteFile(tmp, b, 0o755) != nil {
		return false
	}
	if err := setExeIcon(tmp, ic); err != nil {
		logLine(game, "실행기 아이콘: 입히지 못함(%v)", err)
		os.Remove(tmp)
		return false
	}
	// 고친 파일이 여전히 올바른 실행 파일이고 아이콘이 들어갔는지 확인
	if got, err := readExeIcons(tmp); err != nil || len(got.icons) != len(ic.icons) {
		logLine(game, "실행기 아이콘: 확인 실패(%v)", err)
		os.Remove(tmp)
		return false
	}
	if exists(dst) && os.Remove(dst) != nil {
		old := dst + ".old"
		os.Remove(old)
		if os.Rename(dst, old) != nil {
			os.Remove(tmp)
			return false
		}
	}
	if os.Rename(tmp, dst) != nil {
		os.Remove(tmp)
		return false
	}
	return true
}

// startLauncher: 설치가 끝난 뒤 실행기를 따로 켠다
// playHere: 설치 창에서 「게임 켜기」를 고르면 이 프로그램이 그대로 실행기가 되어 한국어판을 켠다.
// (따로 실행기를 띄우지 않으므로 창이 다시 뜨거나 아무것도 안 뜨는 일이 없다)
func playHere(game, self string) int {
	logLine(game, "설치 창에서 게임 켜기")
	fmt.Println("한국어판을 켭니다. 이 창은 곧 닫힙니다.")
	time.Sleep(800 * time.Millisecond)
	dropConsole()
	launcherExe = true
	skipPause = true
	return playKorean(game, self, nil)
}

func startLauncher(game string) bool {
	var c *exec.Cmd
	if p := filepath.Join(game, launcherExeWin); gameMode(game) == "windows" && runtime.GOOS == "windows" && exists(p) {
		c = exec.Command(p)
	} else if p := filepath.Join(game, launcherLinux); gameMode(game) == "linux" && exists(p) {
		c = exec.Command(p)
	} else {
		return false
	}
	c.Dir = game
	detach(c)
	return c.Start() == nil
}

func uninstall(game string) {
	p := filepath.Join(game, markName)
	b, err := os.ReadFile(p)
	if err != nil {
		fail("이 폴더에는 한국어 패치 설치 정보가 없습니다.")
	}
	var info struct {
		Files    []string `json:"files"`
		AutoMods []string `json:"auto_mods"`
	}
	must(json.Unmarshal(b, &info))
	for _, rel := range info.Files {
		q := filepath.Join(game, filepath.FromSlash(rel))
		if exists(q) {
			os.Remove(q)
			fmt.Println("  지움: " + rel)
		}
	}
	var ui uiDoc
	if json.Unmarshal(uiJSON, &ui) == nil {
		removeLive(game, ui.Live)
	}
	os.Remove(filepath.Join(game, launcherExeWin+".old"))
	os.Remove(filepath.Join(game, "한국어패치_새버전_안내.txt"))
	unfixButtonsAll(game, append(append([]string(nil), info.AutoMods...), gameDataDir(game, false)))
	os.RemoveAll(filepath.Join(game, koStore))
	restoreDialogueFont(game)
	ms := filepath.Join(game, "movie_subtitles", "jp.json")
	if exists(ms + ".원본") {
		os.Rename(ms+".원본", ms)
	}
	os.Remove(p)
	fmt.Println()
	fmt.Println("한국어 패치를 제거했습니다. 원래 XenoAtlas 실행 파일로 실행하면 됩니다.")
	if len(info.AutoMods) > 0 {
		fmt.Println("게임 데이터 폴더에 넣어 둔 한글패치(언어 「한국어」)는 남겨 두었습니다. 필요 없으면 게임의 언어 설정에서 지우세요:")
		for _, d := range info.AutoMods {
			fmt.Println("  " + filepath.Join(d, "mods"))
		}
	}
}

// 끝에 「엔터를 누르면 닫힙니다」를 건너뛸 때(게임을 켜고 바로 닫는 경우)
var skipPause = false

func main() {
	consoleSetup()
	code := run()
	if interactive() && !skipPause {
		fmt.Println()
		ask("엔터를 누르면 창이 닫힙니다.")
	}
	os.Exit(code)
}

func run() (code int) {
	defer func() {
		if r := recover(); r != nil {
			msg := fmt.Sprintf("[오류] %v", r)
			if s, ok := r.(stop); ok {
				msg = "[멈춤] " + s.msg
			}
			if hasConsole() {
				fmt.Println()
				fmt.Println(msg)
			} else {
				msgBox(msg, mbOK|mbIconWarn)
			}
			code = 1
		}
	}()
	exe, _ := os.Executable()
	self := filepath.Dir(exe)
	args := os.Args[1:]
	uninstallFlag, fontOnly, quiet, launch, after, beforeUpd, endingSync, installFlag, play := false, false, false, false, false, false, false, false, false
	var gameArgs []string
	for i, a := range args {
		if a == "--args" {
			// --play 뒤에: 여기부터는 게임에 그대로 넘길 인자
			gameArgs = append([]string(nil), args[i+1:]...)
			args = args[:i]
			break
		}
		if a == "--wrap" {
			// 스팀 시작 옵션: --wrap 뒤는 모두 실행할 명령. 끝나고 엔터를 기다리지 않는다
			os.Exit(wrapRun(findGameNear(nil, self), self, append([]string(nil), args[i+1:]...)))
		}
		switch a {
		case "--uninstall":
			uninstallFlag = true
		case "--yes":
			autoYes = true
		case "--font-only":
			fontOnly = true
		case "--quiet":
			quiet = true
		case "--launch":
			launch = true
		case "--after-game":
			after = true
		case "--before-update":
			beforeUpd = true
		case "--ending-sync":
			endingSync = true
		case "--install":
			installFlag = true
		case "--play":
			play = true
		}
	}
	if launch || after {
		game := findGameNear(args, self)
		if game == "" {
			return 0
		}
		if after {
			afterGame(game)
			return 0
		}
		return launchPrep(game, self, quiet)
	}
	if endingSync {
		// 설치 정보가 없는 개인 묶음(리눅스 전용판 등)의 실행기에서 부름:
		// 엔딩자막.txt 가 바뀌었으면 동영상 자막만 다시 쓴다(게임 파일은 건드리지 않음)
		game := findGameNear(args, self)
		if game == "" {
			return 0
		}
		sumFile := filepath.Join(game, "movie_subtitles", "jp.json.엔딩자막")
		_, sum := readEnding(game, true)
		old, _ := os.ReadFile(sumFile)
		if strings.TrimSpace(string(old)) == sum {
			return 0
		}
		var sub subDoc
		must(json.Unmarshal(subJSON, &sub))
		installSubtitles(game, sub, quiet)
		must(os.WriteFile(sumFile, []byte(sum+"\n"), 0o644))
		return 0
	}
	if fontOnly {
		// 1.1.x 실행기에서 부름: 가져온 한글패치의 대사 글꼴만 HD 한글로 (조용히, 실패해도 게임은 그대로 켜짐)
		game := findGameNear(args, self)
		if game == "" {
			return 0
		}
		done, found := applyDialogueFont(game, nil, quiet)
		if !quiet {
			fmt.Printf("대사 글꼴: 가져온 한글패치 %d곳 중 %d곳 바꿈\n", found, done)
		}
		return 0
	}
	if beforeUpd {
		// 직접 공식 업데이트(apply_update)를 돌리기 전에: 제자리에 놓인 한국어판 그림을 치운다
		needConsole()
		game := findGame(args, self)
		if game == "" {
			fail("XenoAtlas 폴더를 찾지 못했습니다.")
		}
		n := removeLive(game, loadUI().Live)
		fmt.Printf("공식 업데이트 준비: 한국어판 그림 %d개를 치웠습니다. 이제 XenoAtlas 공식 업데이트를 적용하세요.\n", n)
		fmt.Println("업데이트 뒤 한국어판 실행기(스팀덱은 --wrap 시작 옵션)로 켜면 새 버전에 맞게 다시 만들어집니다.")
		return 0
	}

	// 실행기: 게임 폴더에 놓인 사본(「제노기어스 아틀라스 한국어판」)을 더블클릭했을 때. 설치돼 있으면 바로 게임을 켠다.
	// 리눅스 실행기(XenoAtlas_Korean.sh)는 --play 로 부른다.
	if !uninstallFlag && !installFlag {
		g := ""
		if play {
			g = findGameNear(args, self)
		} else if gameMode(self) != "" {
			if m, ok := readMark(self); ok && m.Version == patchVersion {
				g = self
			} else if ok {
				logLine(self, "실행기: 설치 정보 버전 %s ≠ 이 프로그램 %s → 설치 화면", m.Version, patchVersion)
			} else {
				logLine(self, "실행기: 설치 정보를 읽지 못함 → 설치 화면")
			}
		}
		if g != "" {
			if _, ok := readMark(g); ok || !play {
				launcherExe = true
				skipPause = true
				return playKorean(g, self, gameArgs)
			}
		}
	}

	// 설치 · 올리기 · 제거
	needConsole()
	fmt.Println("==================================================")
	fmt.Println(" 제노기어스 아틀라스 한국어 패치 " + patchVersion)
	fmt.Println("==================================================")
	game, declined := findGameAsk(args, self)
	if declined {
		fmt.Println("설치하지 않았습니다. 다른 곳에 설치하려면 이 XenoAtlas-Korean 폴더를 그 XenoAtlas 폴더 안에 넣고 다시 실행하세요.")
		return 0
	}
	if game == "" {
		fail("XenoAtlas.exe 가 있는 폴더를 찾지 못했습니다.\n  → 이 XenoAtlas-Korean 폴더를 XenoAtlas.exe 가 있는 폴더 안에 넣고 다시 실행하세요.\n  (압축 파일 안에서 바로 실행하면 안 됩니다. 먼저 압축을 푸세요.)")
	}
	fmt.Println("XenoAtlas 폴더: " + game)
	ko, orig := koExe(game)
	if len(procsNamed(game, strings.ToLower(filepath.Base(ko))))+len(procsNamed(game, strings.ToLower(filepath.Base(orig)))) > 0 {
		fail("게임이 켜져 있습니다. → 게임을 끄고 다시 실행하세요.")
	}
	if uninstallFlag {
		uninstall(game)
		return 0
	}
	if m, ok := readMark(game); ok {
		fmt.Println()
		if m.Version == patchVersion && !installFlag && !autoYes {
			fmt.Println("이미 설치되어 있습니다(" + patchVersion + ").")
			switch ask("  엔터 = 게임 켜기,  1 = 다시 설치,  2 = 제거 : ") {
			case "2":
				uninstall(game)
				return 0
			case "1":
			default:
				return playHere(game, self)
			}
		} else if m.Version != patchVersion {
			fmt.Println("설치된 한국어 패치 " + m.Version + " → " + patchVersion + " 로 바꿉니다.")
		}
	}
	install(game, self, false)
	if !autoYes && (gameMode(game) == "windows" && runtime.GOOS == "windows" || gameMode(game) == "linux") {
		fmt.Println()
		if a := strings.ToLower(ask("지금 게임을 켤까요? [엔터=켜기 / N=닫기] : ")); a != "n" {
			return playHere(game, self)
		}
	}
	return 0
}
