package main

import (
	"os"
	"path/filepath"
	"testing"
)

// XA_MOCK: 가짜 게임 폴더(Discs 에 북미판, 위 폴더에 한글패치 zip/xdelta)
func TestKORAndMod(t *testing.T) {
	game := os.Getenv("XA_MOCK")
	if game == "" {
		t.Skip()
	}
	n := makeKOR(game)
	t.Logf("만든 디스크 %d", n)
	for i, sp := range discSpecs {
		p := filepath.Join(game, "KOR", korBinName(i+1))
		if md5File(p) != sp.korMD5 {
			t.Fatalf("KOR CD%d md5 틀림", i+1)
		}
	}
	if makeKOR(game) != 0 {
		t.Fatal("두 번째에도 만듦")
	}
	dd := filepath.Join(filepath.Dir(game), "appdata", "XenoAtlas", "data")
	os.MkdirAll(filepath.Join(dd, "cards"), 0o755)
	os.WriteFile(filepath.Join(dd, "cards", "settings.txt"), []byte("textures = off\nlanguage = us\nlanguage_ready = us\nmode = hd\n"), 0o644)
	id16, created, why := ensureKoreanMod(game, dd, nil, false)
	t.Logf("id16=%s created=%v why=%q", id16, created, why)
	if !created || id16 != "4cb1cd0059468803" {
		t.Fatal("모드 못 만듦")
	}
	id2, created2, why2 := ensureKoreanMod(game, dd, nil, false)
	if created2 || id2 != id16 || why2 != "" {
		t.Fatalf("두 번째 호출: %s %v %q", id2, created2, why2)
	}
	st, _ := os.ReadFile(filepath.Join(dd, "cards", "settings.txt"))
	t.Logf("settings:\n%s", st)
	if s := pageState(filepath.Join(dd, "mods", id16), koDoc().Suite.ID); s != "current" {
		t.Fatalf("글꼴 상태 %q", s)
	}
}
