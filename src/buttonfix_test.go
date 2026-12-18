package main

import (
	"bytes"
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"
)

// 시험용 디스크: XA_KOR1, XA_KOR2 (한글패치 1.4 적용 bin). 원본은 건드리지 않고 사본을 만들어 시험한다.
func korDiscEnv(t *testing.T, n int) string {
	p := os.Getenv(fmt.Sprintf("XA_KOR%d", n))
	if p == "" {
		t.Skip("XA_KOR1/XA_KOR2 없음")
	}
	return p
}

func realCopy(t *testing.T, src, dst string) {
	in, err := os.Open(src)
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(out, in); err != nil {
		t.Fatal(err)
	}
	out.Close()
}

func md5Of(t *testing.T, p string) string {
	f, err := os.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	h := md5.New()
	io.Copy(h, f)
	return hex.EncodeToString(h.Sum(nil))
}

func TestLZRoundTrip(t *testing.T) {
	for _, s := range [][]byte{nil, []byte("a"), []byte("abcabcabcabcabcabcabcabcabcabcabc"), bytes.Repeat([]byte{7}, 5000)} {
		p := lzPack(s)
		u, err := lzUnpack(p)
		if err != nil || !bytes.Equal(u, s) {
			t.Fatalf("왕복 실패 %d", len(s))
		}
	}
}

// 섹터 봉인: 원래 디스크 섹터의 EDC/ECC 를 다시 계산하면 같아야 한다
func TestSealMatchesDisc(t *testing.T) {
	p := korDiscEnv(t, 1)
	d, err := openBinDisc(p, false)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	for _, lba := range []int64{24, 25, 1000, 20000, 150000} {
		raw, err := d.rawSectors(lba, 1)
		if err != nil {
			t.Fatal(err)
		}
		if raw[15] != 2 || raw[18]&0x20 != 0 {
			continue // Mode2 Form1 만
		}
		if !sectorSealed(raw) {
			t.Fatalf("섹터 %d EDC/ECC 재계산이 원본과 다름", lba)
		}
	}
}

func TestButtonFixDiscs(t *testing.T) {
	dir := t.TempDir()
	for n := 1; n <= 2; n++ {
		src := korDiscEnv(t, n)
		bin := filepath.Join(dir, fmt.Sprintf("disc%d.bin", n))
		bak := filepath.Join(dir, fmt.Sprintf("disc%d.bak", n))
		realCopy(t, src, bin)
		before := md5Of(t, bin)
		if before != discSpecs[n-1].korMD5 {
			t.Fatalf("CD%d 시험 디스크가 한글패치 1.4 가 아님", n)
		}
		if st, _ := bfState(bin, n); st != "original" {
			t.Fatalf("CD%d 처음 상태 %s", n, st)
		}
		// 파일별 풀린 내용(고치기 전)
		pre := unpackAll(t, bin, n)
		k, err := buttonFixDisc(bin, n, bak)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("CD%d: 버튼 글자 %d곳", n, k)
		info, _ := os.Stat(bin)
		if info.Size() != discSpecs[n-1].korSize {
			t.Fatalf("크기가 바뀜")
		}
		post := unpackAll(t, bin, n)
		// 고친 자리만 다르고 나머지는 같아야 한다
		for key, a := range pre {
			b := post[key]
			want := map[int]byte{}
			for _, f := range buttonfixDoc().Files {
				if f.Disc == n && fmt.Sprint(f.Entry) == key {
					for _, e := range f.Edits {
						want[e[0]] = byte(e[2])
					}
				}
			}
			if len(a) != len(b) {
				t.Fatalf("%s 길이 다름", key)
			}
			for i := range a {
				if w, ok := want[i]; ok {
					if b[i] != w || b[i-1] != 0xF8 {
						t.Fatalf("%s@%d 새 값 다름", key, i)
					}
				} else if a[i] != b[i] {
					t.Fatalf("%s@%d 고치지 않을 자리가 바뀜", key, i)
				}
			}
		}
		// 다시 해도 그대로
		if k2, err := buttonFixDisc(bin, n, bak); err != nil || k2 != 0 {
			t.Fatalf("두 번째 보정 %d %v", k2, err)
		}
		fixed := md5Of(t, bin)
		t.Logf("CD%d 보정판 MD5 %s", n, fixed)
		if want := discSpecs[n-1].fixMD5; want != "" && fixed != want {
			t.Fatalf("CD%d 보정판 MD5 %s, 예상 %s", n, fixed, want)
		}
		checkSealedEntries(t, bin, n)
		checkOnlyListedSectors(t, src, bin, n)
		// 되돌리기 → 한글패치 1.4 MD5
		if err := buttonUnfixDisc(bin, n, bak); err != nil {
			t.Fatal(err)
		}
		if got := md5Of(t, bin); got != before {
			t.Fatalf("되돌린 MD5 %s != %s", got, before)
		}
		os.Remove(bin)
	}
}

func unpackAll(t *testing.T, bin string, n int) map[string][]byte {
	d, err := openBinDisc(bin, false)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	out := map[string][]byte{}
	for _, f := range buttonfixDoc().Files {
		if f.Disc != n {
			continue
		}
		_, file, err := d.entry(f.Entry)
		if err != nil {
			t.Fatal(err)
		}
		a, b, err := bfSpan(f.Kind, f.Section, file)
		if err != nil {
			t.Fatal(err)
		}
		u, err := lzUnpack(file[a:b])
		if err != nil {
			t.Fatal(err)
		}
		out[fmt.Sprint(f.Entry)] = u
		// 같은 파일의 다른 구역은 바뀌면 안 된다: 구역 밖 바이트 기록
		out[fmt.Sprint(f.Entry)+"-outside"] = append(append([]byte(nil), file[:a]...), file[b:]...)
	}
	return out
}

func checkSealedEntries(t *testing.T, bin string, n int) {
	d, err := openBinDisc(bin, false)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	for _, f := range buttonfixDoc().Files {
		if f.Disc != n {
			continue
		}
		st, sz := d.ent[f.Entry][0], d.ent[f.Entry][1]
		raw, err := d.rawSectors(st, int((sz+userSize-1)/userSize))
		if err != nil {
			t.Fatal(err)
		}
		for i := 0; i < len(raw); i += rawSector {
			if !sectorSealed(raw[i : i+rawSector]) {
				t.Fatalf("파일 %d 섹터 %d EDC/ECC 틀림", f.Entry, i/rawSector)
			}
		}
	}
}

// 원본과 보정판에서 다른 섹터는 모두 규칙에 든 파일 안이어야 한다
func checkOnlyListedSectors(t *testing.T, src, bin string, n int) {
	d, err := openBinDisc(src, false)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	in := func(l int64) bool {
		for _, f := range buttonfixDoc().Files {
			if f.Disc == n {
				st, sz := d.ent[f.Entry][0], d.ent[f.Entry][1]
				if l >= st && l < st+(sz+userSize-1)/userSize {
					return true
				}
			}
		}
		return false
	}
	a, _ := os.Open(src)
	b, _ := os.Open(bin)
	defer a.Close()
	defer b.Close()
	const chunk = rawSector * 4096
	x, y := make([]byte, chunk), make([]byte, chunk)
	diff := 0
	for off := int64(0); ; off += chunk {
		k1, _ := io.ReadFull(a, x)
		k2, _ := io.ReadFull(b, y)
		if k1 != k2 {
			t.Fatal("길이 다름")
		}
		for i := 0; i < k1; i += rawSector {
			if !bytes.Equal(x[i:i+rawSector], y[i:i+rawSector]) {
				diff++
				if l := (off + int64(i)) / rawSector; !in(l) {
					t.Fatalf("규칙 밖 섹터 %d 가 바뀜", l)
				}
			}
		}
		if k1 < chunk {
			break
		}
	}
	t.Logf("CD%d: 바뀐 섹터 %d개", n, diff)
}
