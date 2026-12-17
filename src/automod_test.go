package main

import (
	"os"
	"testing"
)

// XA_GAME: XenoAtlas 폴더(XenoAtlas.pck), XA_PAGE: 게임이 가져온 뒤 패처가 바꾼 대사 글꼴
func TestGenPage(t *testing.T) {
	game, ref := os.Getenv("XA_GAME"), os.Getenv("XA_PAGE")
	if game == "" || ref == "" {
		t.Skip("XA_GAME/XA_PAGE 없음")
	}
	doc := koDoc()
	got := genPage(doc, laAtlas(dialogueAtlasPNG, "dialogue"), loadJPPage(game))
	want, err := os.ReadFile(ref)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(want) {
		t.Fatalf("크기 %d != %d", len(got), len(want))
	}
	w := doc.Page[0]
	cells := map[int]int{}
	for i := 16; i < len(got); i++ {
		if got[i] != want[i] {
			p := (i - 16) / 4
			x, y := p%w, p/w
			cells[(y/doc.Cell[1])*doc.Cols+x/doc.Cell[0]]++
		}
	}
	t.Logf("다른 칸: %v", cells)
	if string(got[:16]) != string(want[:16]) {
		t.Fatal("머리 다름")
	}
}
