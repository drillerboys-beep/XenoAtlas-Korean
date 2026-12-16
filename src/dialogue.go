package main

// 대사 HD 글꼴: 게임이 한글패치를 가져올 때 12픽셀 도트 글꼴을 그대로 확대해 만드는
// data/mods/<id>/dialogue_font_hd.page 의 한글 칸을 세방고딕으로 다시 그리고,
// 숫자·영문·부호 칸은 XenoAtlas 일본어 HD 글꼴의 같은 칸으로 바꾼다.

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"

	"golang.org/x/image/font/opentype"
)

//go:embed data/dialogue_ko.json
var dialogueJSON []byte

type dialogueDoc struct {
	Page        [2]int            `json:"page"`
	Cell        [2]int            `json:"cell"`
	Cols        int               `json:"cols"`
	Em          int               `json:"em"`
	Base        int               `json:"base"`
	X0          int               `json:"x0"`
	Ring        float64           `json:"ring"`
	Supersample int               `json:"supersample"`
	Core        [3]float64        `json:"core"`
	RingRGB     [3]float64        `json:"ring_rgb"`
	Discs       []string          `json:"discs_sha256"`
	Hangul      map[string]string `json:"hangul"`
	JPCopy      []int             `json:"jp_copy"`
}

const pageMagic = "ATLSFNT1"
const pageName = "dialogue_font_hd.page"
const pageMark = "dialogue_font_hd.page.ko"
const pageBackup = "dialogue_font_hd.page.원본"

// 게임 데이터 폴더 후보 (ATLAS_DATA_DIR, 게임 폴더의 data, 사용자 폴더, 스팀덱 Proton)
func dataDirs(game string) []string {
	var c []string
	if d := os.Getenv("ATLAS_DATA_DIR"); d != "" {
		c = append(c, d)
	}
	c = append(c, filepath.Join(game, "data"))
	if runtime.GOOS == "windows" {
		if a := os.Getenv("APPDATA"); a != "" {
			c = append(c, filepath.Join(a, "XenoAtlas", "data"))
		}
	} else {
		home, _ := os.UserHomeDir()
		xdg := os.Getenv("XDG_DATA_HOME")
		if xdg == "" && home != "" {
			xdg = filepath.Join(home, ".local", "share")
		}
		if xdg != "" {
			c = append(c, filepath.Join(xdg, "XenoAtlas", "data"))
		}
		tail := filepath.Join("pfx", "drive_c", "users", "steamuser", "AppData", "Roaming", "XenoAtlas", "data")
		var roots []string
		if home != "" {
			roots = append(roots, filepath.Join(home, ".local", "share", "Steam", "steamapps", "compatdata"),
				filepath.Join(home, ".steam", "steam", "steamapps", "compatdata"))
		}
		for _, pat := range []string{"/run/media/*/steamapps/compatdata", "/run/media/*/*/steamapps/compatdata"} {
			m, _ := filepath.Glob(pat)
			roots = append(roots, m...)
		}
		for _, r := range roots {
			m, _ := filepath.Glob(filepath.Join(r, "*", tail))
			c = append(c, m...)
		}
	}
	seen := map[string]bool{}
	var out []string
	for _, d := range c {
		a, err := filepath.Abs(d)
		if err != nil {
			continue
		}
		if r, err := filepath.EvalSymlinks(a); err == nil {
			a = r
		}
		if !seen[a] && exists(a) {
			seen[a] = true
			out = append(out, a)
		}
	}
	return out
}

// 한글패치를 가져온 모드 폴더 (디스크 해시가 맞거나 이름에 「한국」「kor」가 든 것)
func koreanMods(game string, doc *dialogueDoc) []string {
	known := map[string]bool{}
	for _, s := range doc.Discs {
		known[strings.ToLower(s)] = true
	}
	var out []string
	for _, dd := range dataDirs(game) {
		ents, err := os.ReadDir(filepath.Join(dd, "mods"))
		if err != nil {
			continue
		}
		for _, e := range ents {
			if !e.IsDir() {
				continue
			}
			md := filepath.Join(dd, "mods", e.Name())
			b, err := os.ReadFile(filepath.Join(md, "mod.json"))
			if err != nil || !exists(filepath.Join(md, pageName)) {
				continue
			}
			var mj struct {
				Name  string `json:"name"`
				Discs []struct {
					Sha string `json:"sha256"`
				} `json:"discs"`
			}
			if json.Unmarshal(b, &mj) != nil {
				continue
			}
			ok := false
			for _, d := range mj.Discs {
				if known[strings.ToLower(d.Sha)] {
					ok = true
				}
			}
			n := strings.ToLower(mj.Name)
			if strings.Contains(n, "한국") || strings.Contains(n, "kor") {
				ok = true
			}
			if ok {
				out = append(out, md)
			}
		}
	}
	sort.Strings(out)
	return out
}

func sha256Hex(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }

// 이미 우리 글꼴로 바뀌어 있는지
func pageIsOurs(md string) bool {
	cur, err := os.ReadFile(filepath.Join(md, pageName))
	if err != nil {
		return false
	}
	mark, err := os.ReadFile(filepath.Join(md, pageMark))
	return err == nil && strings.TrimSpace(string(mark)) == sha256Hex(cur)
}

func buildPage(cur []byte, doc *dialogueDoc, otf *opentype.Font, jpPage *image.NRGBA) ([]byte, error) {
	w, h := doc.Page[0], doc.Page[1]
	if len(cur) != 16+w*h*4 || string(cur[:8]) != pageMagic ||
		int(binary.LittleEndian.Uint32(cur[8:])) != w || int(binary.LittleEndian.Uint32(cur[12:])) != h {
		return nil, fmt.Errorf("대사 글꼴 파일의 형식이 예상과 다릅니다(XenoAtlas 버전이 다를 수 있음)")
	}
	page := &image.NRGBA{Pix: append([]byte(nil), cur[16:]...), Stride: w * 4, Rect: image.Rect(0, 0, w, h)}
	cw, ch, cols := doc.Cell[0], doc.Cell[1], doc.Cols
	// 숫자·영문·부호·가나: XenoAtlas 일본어 HD 글꼴의 같은 칸
	for _, i := range doc.JPCopy {
		sx, sy := (i%cols)*cw, (i/cols)*ch
		if sy+ch > jpPage.Bounds().Dy() || sx+cw > jpPage.Bounds().Dx() {
			continue
		}
		for y := 0; y < ch; y++ {
			so := jpPage.PixOffset(sx, sy+y)
			do := page.PixOffset(sx, sy+y)
			copy(page.Pix[do:do+cw*4], jpPage.Pix[so:so+cw*4])
		}
	}
	// 한글: 세방고딕
	idx := make([]int, 0, len(doc.Hangul))
	for k := range doc.Hangul {
		n, err := strconv.Atoi(k)
		if err != nil {
			return nil, err
		}
		idx = append(idx, n)
	}
	sort.Ints(idx)
	chars := make([]rune, len(idx))
	for j, n := range idx {
		chars[j] = []rune(doc.Hangul[strconv.Itoa(n)])[0]
	}
	cells, err := renderCells(chars, otf, cw, ch, doc.Em, doc.Base, doc.X0, doc.Ring, doc.Supersample, doc.Core, doc.RingRGB, cols)
	if err != nil {
		return nil, err
	}
	for j, n := range idx {
		putCell(page, cells, j, n, cols, cw, ch)
	}
	// 투명한 곳의 색은 원래처럼 테두리 색으로 (확대할 때 가장자리가 검게 번지지 않게)
	rr, rg, rb := uint8(doc.RingRGB[0]), uint8(doc.RingRGB[1]), uint8(doc.RingRGB[2])
	for o := 0; o < len(page.Pix); o += 4 {
		if page.Pix[o+3] == 0 {
			page.Pix[o], page.Pix[o+1], page.Pix[o+2] = rr, rg, rb
		}
	}
	var out bytes.Buffer
	out.Grow(16 + len(page.Pix))
	out.Write(cur[:16])
	out.Write(page.Pix)
	return out.Bytes(), nil
}

// applyDialogueFont: 가져온 한글패치 모드마다 대사 HD 글꼴을 바꾼다. 바꾼 폴더 수를 돌려준다.
// jpPage 가 nil 이면 XenoAtlas.pck 에서 읽는다(필요할 때만).
func applyDialogueFont(game string, otf *opentype.Font, jpPage *image.NRGBA, quiet bool) (done, found int) {
	var doc dialogueDoc
	must(json.Unmarshal(dialogueJSON, &doc))
	mods := koreanMods(game, &doc)
	found = len(mods)
	for _, md := range mods {
		if pageIsOurs(md) {
			if !quiet {
				fmt.Println("      이미 바뀌어 있음: " + md)
			}
			continue
		}
		if jpPage == nil {
			jpPage = loadJPPage(game)
		}
		p := filepath.Join(md, pageName)
		cur, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		nb, err := buildPage(cur, &doc, otf, jpPage)
		if err != nil {
			if !quiet {
				fmt.Println("      [건너뜀] " + md + ": " + err.Error())
			}
			continue
		}
		if !exists(filepath.Join(md, pageBackup)) {
			os.WriteFile(filepath.Join(md, pageBackup), cur, 0o644)
		}
		os.Chmod(p, 0o644)
		if err := os.WriteFile(p, nb, 0o644); err != nil {
			if !quiet {
				fmt.Println("      [쓰기 실패] " + p + " (게임이 켜져 있으면 끄고 다시 하세요)")
			}
			continue
		}
		os.WriteFile(filepath.Join(md, pageMark), []byte(sha256Hex(nb)+"\n"), 0o644)
		done++
		if !quiet {
			fmt.Println("      바꿈: " + md)
		}
	}
	return
}

// 제거할 때: 보관해 둔 원래 대사 글꼴로 되돌린다.
func restoreDialogueFont(game string) {
	var doc dialogueDoc
	must(json.Unmarshal(dialogueJSON, &doc))
	for _, md := range koreanMods(game, &doc) {
		b := filepath.Join(md, pageBackup)
		if exists(b) {
			os.Remove(filepath.Join(md, pageName))
			if os.Rename(b, filepath.Join(md, pageName)) == nil {
				fmt.Println("  되돌림: " + filepath.Join(md, pageName))
			}
		}
		os.Remove(filepath.Join(md, pageMark))
	}
}

func loadJPPage(game string) *image.NRGBA {
	var ui uiDoc
	must(json.Unmarshal(uiJSON, &ui))
	pck, err := openPck(filepath.Join(game, "XenoAtlas.pck"))
	must(err)
	for _, k := range pck.order {
		if strings.HasPrefix(k, ui.JPPage.TexturePrefix) && strings.HasSuffix(k, ".ctex") {
			tb, err := pck.read(k)
			must(err)
			img, err := ctexImage(tb)
			must(err)
			return img
		}
	}
	fail("XenoAtlas.pck 안에서 일본어 글꼴 텍스처를 찾지 못했습니다.")
	return nil
}
