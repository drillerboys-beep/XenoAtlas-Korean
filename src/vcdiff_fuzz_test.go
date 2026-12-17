package main

import (
	"bytes"
	"io"
	"math/rand"
	"os"
	"testing"
)

// 손상된 패치를 넣어도 멈추지(panic) 않고 오류로 끝나는지: XA_SRC, XA_DELTA 필요
func TestVCDiffCorrupt(t *testing.T) {
	srcP, dP := os.Getenv("XA_SRC"), os.Getenv("XA_DELTA")
	if srcP == "" || dP == "" {
		t.Skip()
	}
	src, err := os.Open(srcP)
	if err != nil {
		t.Fatal(err)
	}
	defer src.Close()
	f, err := os.Open(dP)
	if err != nil {
		t.Fatal(err)
	}
	head := make([]byte, 6<<20)
	n, _ := io.ReadFull(f, head)
	f.Close()
	head = head[:n]
	rng := rand.New(rand.NewSource(1))
	errs := 0
	for trial := 0; trial < 400; trial++ {
		b := append([]byte(nil), head...)
		switch trial % 4 {
		case 0: // 앞쪽(머리·첫 창 머리) 바이트 바꾸기
			for k := 0; k < 3; k++ {
				b[rng.Intn(200)] = byte(rng.Intn(256))
			}
		case 1: // 아무 데나
			for k := 0; k < 8; k++ {
				b[rng.Intn(len(b))] = byte(rng.Intn(256))
			}
		case 2: // 자르기
			b = b[:rng.Intn(len(b))]
		case 3: // 0xff 로 채운 구간
			p := rng.Intn(len(b) - 64)
			for k := 0; k < 32; k++ {
				b[p+k] = 0xff
			}
		}
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Fatalf("trial %d: panic %v", trial, r)
				}
			}()
			if err := vcdiffApply(src, bytes.NewReader(b), io.Discard, nil); err != nil {
				errs++
			}
		}()
	}
	t.Logf("400번 가운데 오류로 끝난 것 %d번, 멈춤 0번", errs)
}
