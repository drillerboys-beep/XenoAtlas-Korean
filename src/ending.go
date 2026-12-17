package main

// 동영상 자막 쓰기와, 사용자가 직접 넣는 엔딩 노래 자막(게임 폴더의 엔딩자막.txt)
// 가사는 이 패치에 들어 있지 않습니다. 엔딩자막.txt 는 사용자가 쓰는 파일이고, 설치할 때 그 PC의 자막 파일에만 합칩니다.

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

const endingName = "엔딩자막.txt"
const endingMovie = "2:0"

//go:embed data/subtitles_ext_la.png
var subExtPNG []byte

//go:embed data/subtitles_ext.json
var subExtJSON []byte

type endingCue struct {
	no, first, last int
	lines           []string
}

var reFrames = regexp.MustCompile(`^(\d+)\s*-\s*(\d+)$`)

// readEnding: 게임 폴더의 엔딩자막.txt. 형식(한 줄에 자막 하나):
//
//	번호 | 시작~끝 시각(참고) | 시작프레임-끝프레임 | 자막 (두 줄이면 「/」로 나눔)
//
// #로 시작하는 줄과 빈 줄은 건너뛴다. 자막 칸이 비어 있으면 그 자막은 나오지 않는다.
// 돌려주는 sum 은 파일 내용의 SHA-256(없으면 "").
func readEnding(game string, quiet bool) (cues []endingCue, sum string) {
	b, err := os.ReadFile(filepath.Join(game, endingName))
	if err != nil {
		return nil, ""
	}
	h := sha256.Sum256(b)
	sum = hex.EncodeToString(h[:])
	b = bytes.TrimPrefix(b, []byte("\xef\xbb\xbf"))
	warn := func(f string, a ...any) {
		if !quiet {
			fmt.Printf("      "+endingName+" "+f+"\n", a...)
		}
	}
	for i, ln := range strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n") {
		t := strings.TrimSpace(ln)
		if t == "" || strings.HasPrefix(t, "#") {
			continue
		}
		f := strings.Split(t, "|")
		if len(f) < 3 {
			warn("%d번째 줄: 형식이 다릅니다(「번호 | 시각 | 프레임 | 자막」).", i+1)
			continue
		}
		no, _ := strconv.Atoi(strings.TrimSpace(f[0]))
		first, last := -1, -1
		for _, x := range f[1 : len(f)-1] {
			if m := reFrames.FindStringSubmatch(strings.TrimSpace(x)); m != nil {
				first, _ = strconv.Atoi(m[1])
				last, _ = strconv.Atoi(m[2])
			}
		}
		if first < 0 || last < first {
			warn("%d번: 프레임(예: 1639-1695)을 찾지 못해 건너뜁니다.", no)
			continue
		}
		text := strings.TrimSpace(f[len(f)-1])
		if text == "" || text == "텍스트 입력" { // 빈 양식의 자리 표시는 비운 것으로 본다
			continue
		}
		var lines []string
		for _, l := range strings.Split(text, "/") {
			if l = strings.TrimSpace(l); l != "" {
				lines = append(lines, l)
			}
		}
		if len(lines) > 2 {
			warn("%d번: 세 줄 이상은 넣을 수 없어 앞의 두 줄만 씁니다.", no)
			lines = lines[:2]
		}
		cues = append(cues, endingCue{no: no, first: first, last: last, lines: lines})
	}
	sort.Slice(cues, func(a, b int) bool { return cues[a].first < cues[b].first })
	return cues, sum
}

// 대략의 줄 폭(원작 화면 320px 기준): 한글·전각 11, 띄어쓰기 4, 그 밖 7
func subLineWidth(s string) int {
	w := 0
	for _, r := range s {
		switch {
		case r == ' ':
			w += 4
		case r >= 0x1100:
			w += 11
		default:
			w += 7
		}
	}
	return w
}

// installSubtitles: 자막 글자 그림 페이지와 movie_subtitles/jp.json 을 쓴다. 엔딩자막.txt 가 있으면 합친다.
// 돌려주는 값은 엔딩자막.txt 의 SHA-256(없으면 "").
func installSubtitles(game string, sub subDoc, quiet bool) string {
	rs := sub.Render
	maxCell := 0
	for _, g := range sub.Glyphs {
		if c := int(g[1].(float64)) - 16; c > maxCell {
			maxCell = c
		}
	}
	red := map[int]bool{}
	for _, c := range rs.RedCells {
		red[c] = true
	}

	// 엔딩 자막에 쓰인 글자 가운데 기존 칸에 없는 것은 추가 글자 그림에서 가져온다
	cues, sum := readEnding(game, quiet)
	var ext struct {
		Chars string `json:"chars"`
	}
	must(json.Unmarshal(subExtJSON, &ext))
	extIdx := map[rune]int{}
	for i, r := range []rune(ext.Chars) {
		extIdx[r] = i
	}
	type add struct{ src, dst int }
	var adds []add
	newGlyph := map[string]int{}
	next := maxCell + 1
	shown := 0
	for ci := range cues {
		for li, l := range cues[ci].lines {
			var keep []rune
			var bad []string
			for _, r := range l {
				k := string(r)
				if r == ' ' {
					keep = append(keep, r)
					continue
				}
				if _, ok := sub.Glyphs[k]; ok {
					keep = append(keep, r)
					continue
				}
				if _, ok := newGlyph[k]; ok {
					keep = append(keep, r)
					continue
				}
				if i, ok := extIdx[r]; ok {
					newGlyph[k] = next
					adds = append(adds, add{i, next})
					next++
					keep = append(keep, r)
					continue
				}
				bad = append(bad, k)
			}
			if len(bad) > 0 && !quiet {
				fmt.Printf("      %s %d번: 자막 글꼴에 없는 글자 %s 는 빼고 넣습니다.\n", endingName, cues[ci].no, strings.Join(bad, " "))
			}
			cues[ci].lines[li] = string(keep)
			if w := subLineWidth(string(keep)); w > 300 && !quiet {
				fmt.Printf("      %s %d번: 줄이 길어 화면 밖으로 나갈 수 있습니다(%d자). 「/」로 두 줄로 나눠 보세요.\n", endingName, cues[ci].no, len([]rune(string(keep))))
			}
		}
		shown++
	}

	sa := laAtlas(subAtlasPNG, "subtitles")
	srows := (maxCell + rs.Cols) / rs.Cols
	if sa.Bounds().Dy() < srows*rs.Cell[1] {
		fail("내장 자막 글자 그림의 크기가 다릅니다.")
	}
	total := next
	rows := (total + rs.Cols - 1) / rs.Cols
	wImg := image.NewNRGBA(image.Rect(0, 0, rs.Cols*rs.Cell[0], rows*rs.Cell[1]))
	for i := 0; i <= maxCell; i++ {
		c := rs.White
		if red[i] {
			c = rs.Red
		}
		paintCell(wImg, sa, i, i, rs.Cols, rs.Cell[0], rs.Cell[1], c)
	}
	if len(adds) > 0 {
		ea := laAtlas(subExtPNG, "subtitles_ext")
		for _, a := range adds {
			paintCell(wImg, ea, a.src, a.dst, rs.Cols, rs.Cell[0], rs.Cell[1], rs.White)
		}
	}
	savePNG(filepath.Join(game, "godot", "data", "display", filepath.FromSlash(rs.Page)), wImg)

	ms := filepath.Join(game, "movie_subtitles")
	must(os.MkdirAll(ms, 0o755))
	jpj := filepath.Join(ms, "jp.json")
	if old, err := os.ReadFile(jpj); err == nil && !bytes.Contains(old, []byte("ko_render")) {
		os.WriteFile(jpj+".원본", old, 0o644)
	}
	if len(cues) == 0 {
		must(os.WriteFile(jpj, subJSON, 0o644))
		if sum != "" && !quiet {
			fmt.Println("      " + endingName + ": 넣을 자막이 없습니다(자막 칸이 모두 비어 있음).")
		}
		return sum
	}
	// 엔딩 자막을 합친 사본을 쓴다
	var doc map[string]any
	must(json.Unmarshal(subJSON, &doc))
	gl := doc["glyphs"].(map[string]any)
	for k, c := range newGlyph {
		gl[k] = []any{"ko", c + 16}
	}
	movies := doc["movies"].(map[string]any)
	mv, _ := movies[endingMovie].(map[string]any)
	if mv == nil {
		mv = map[string]any{"cues": []any{}}
		movies[endingMovie] = mv
	}
	old, _ := mv["cues"].([]any)
	all := append([]any{}, old...)
	for _, c := range cues {
		at := []any{160, 205}
		if len(c.lines) > 1 {
			at = []any{160, 198}
		}
		ls := make([]any, len(c.lines))
		for i, l := range c.lines {
			ls[i] = l
		}
		all = append(all, map[string]any{"first": c.first, "last": c.last, "lines": ls, "at": at})
	}
	num := func(v any) float64 {
		switch x := v.(type) {
		case float64:
			return x
		case int:
			return float64(x)
		}
		return 0
	}
	sort.SliceStable(all, func(a, b int) bool {
		return num(all[a].(map[string]any)["first"]) < num(all[b].(map[string]any)["first"])
	})
	for i := 0; i+1 < len(all); i++ {
		a, b := all[i].(map[string]any), all[i+1].(map[string]any)
		if num(a["last"]) >= num(b["first"]) {
			a["last"] = num(b["first"]) - 1
		}
	}
	mv["cues"] = all
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", " ")
	must(enc.Encode(doc))
	must(os.WriteFile(jpj, buf.Bytes(), 0o644))
	if !quiet {
		fmt.Printf("      %s: 엔딩 자막 %d개를 넣었습니다(새 글자 %d개).\n", endingName, shown, len(adds))
	}
	return sum
}
