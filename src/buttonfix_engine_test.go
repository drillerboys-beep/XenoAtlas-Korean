package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"
)

// 게임(atlas::decompress)이 읽는 방식으로 원본·보정판을 풀어 본다.
// - 게임이 쓰는 내용은 규칙 위치만 다르다.
// - 원본이 끝까지 읽히던 구역은 보정판도 끝까지 읽힌다(「모자람」 표시가 새로 생기지 않음).
func TestButtonFixAsGameReads(t *testing.T) {
	for n := 1; n <= 2; n++ {
		src := os.Getenv(fmt.Sprintf("XA_KOR%d", n))
		if src == "" {
			t.Skip("XA_KOR1/XA_KOR2 없음")
		}
		bin := filepath.Join(t.TempDir(), "disc.bin")
		in, _ := os.Open(src)
		out, _ := os.Create(bin)
		io.Copy(out, in)
		in.Close()
		out.Close()
		if _, err := buttonFixDisc(bin, n, bin+".bak"); err != nil {
			t.Fatal(err)
		}
		if !bfStreamsCurrent(bin, n) {
			t.Errorf("CD%d: 고친 구역이 규칙 파일의 stream 해시와 다름", n)
		}
		orig, _ := openBinDisc(src, false)
		fixed, _ := openBinDisc(bin, false)
		for _, f := range buttonfixDoc().Files {
			if f.Disc != n {
				continue
			}
			_, fo, _ := orig.entry(f.Entry)
			_, ff, _ := fixed.entry(f.Entry)
			a, b, _ := bfSpan(f.Kind, f.Section, fo)
			want, _ := lzUnpack(fo[a:b])
			for _, e := range f.Edits {
				want[e[0]] = byte(e[2])
			}
			_, so, _ := lzEngineSees(fo[a:b], f.Unpacked)
			got, sf, bf := lzEngineSees(ff[a:b], f.Unpacked)
			if bf || !bytes.Equal(got, want) {
				t.Errorf("CD%d 파일 %d: 게임이 읽는 내용이 예상과 다름", n, f.Entry)
			}
			if sf && !so {
				t.Errorf("CD%d 파일 %d: 원본에 없던 「모자람」이 생김", n, f.Entry)
			}
			if !bytes.Equal(fo[:a], ff[:a]) || !bytes.Equal(fo[b:], ff[b:]) {
				t.Errorf("CD%d 파일 %d: 구역 밖이 바뀜", n, f.Entry)
			}
		}
		orig.Close()
		fixed.Close()
	}
}
