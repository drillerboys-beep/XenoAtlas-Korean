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

// 버튼 글자 보정 흐름: 모드 디스크(KOR 폴더의 하드 링크) 제자리 보정 → 다시 실행해도 그대로 → 제거 때 되돌림
func TestButtonFixFlow(t *testing.T) {
	game := os.Getenv("XA_MOCK")
	if game == "" {
		t.Skip()
	}
	dd := filepath.Join(filepath.Dir(game), "appdata", "XenoAtlas", "data")
	ms := koreanModsAt(dd, koDoc())
	if len(ms) == 0 {
		t.Skip("모드 없음(TestKORAndMod 먼저)")
	}
	fixButtonsAt(game, dd, false)
	for i, sp := range discSpecs {
		n := i + 1
		mod := filepath.Join(ms[0], "disc"+string(rune('0'+n))+".bin")
		if st, _ := bfState(mod, n); st != "fixed" {
			t.Fatalf("CD%d 모드 디스크 상태 %s", n, st)
		}
		kor := filepath.Join(game, "KOR", korBinName(n))
		if md5File(kor) != sp.fixMD5 {
			t.Fatalf("CD%d KOR 디스크(하드 링크)가 보정판 MD5 가 아님", n)
		}
		if findKorDisc([]string{filepath.Join(game, "KOR")}, sp) == "" {
			t.Fatalf("CD%d 보정판을 한글패치 디스크로 알아보지 못함", n)
		}
	}
	fixButtonsAt(game, dd, false) // 두 번째: 아무것도 안 함
	if id, created, why := ensureKoreanMod(game, dd, nil, true); created || why != "" || id != "4cb1cd0059468803" {
		t.Fatalf("보정 뒤 모드 확인: %s %v %q", id, created, why)
	}
	// 끄기 파일 → 되돌림
	off := filepath.Join(game, buttonFixOffFile)
	os.WriteFile(off, nil, 0o644)
	fixButtonsAt(game, dd, false)
	for i, sp := range discSpecs {
		if md5File(filepath.Join(game, "KOR", korBinName(i+1))) != sp.korMD5 {
			t.Fatalf("CD%d 끄기 뒤 한글패치 1.4 로 돌아오지 않음", i+1)
		}
	}
	os.Remove(off)
	fixButtonsAt(game, dd, false)
	unfixButtonsAll(game, []string{dd})
	for i, sp := range discSpecs {
		if md5File(filepath.Join(game, "KOR", korBinName(i+1))) != sp.korMD5 {
			t.Fatalf("CD%d 제거 뒤 한글패치 1.4 로 돌아오지 않음", i+1)
		}
	}
}
