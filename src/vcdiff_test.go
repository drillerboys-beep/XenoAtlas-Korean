package main

import (
	"crypto/md5"
	"encoding/hex"
	"os"
	"testing"
	"time"
)

// XA_SRC, XA_DELTA, XA_MD5 가 있을 때만: 실제 디스크로 패치 적용 확인
func TestVCDiffDisc(t *testing.T) {
	src, delta, want := os.Getenv("XA_SRC"), os.Getenv("XA_DELTA"), os.Getenv("XA_MD5")
	if src == "" {
		t.Skip("XA_SRC 없음")
	}
	sf, err := os.Open(src)
	if err != nil {
		t.Fatal(err)
	}
	df, err := os.Open(delta)
	if err != nil {
		t.Fatal(err)
	}
	h := md5.New()
	t0 := time.Now()
	if err := vcdiffApply(sf, df, h, nil); err != nil {
		t.Fatal(err)
	}
	got := hex.EncodeToString(h.Sum(nil))
	t.Logf("md5 %s  (%.1fs)", got, time.Since(t0).Seconds())
	if want != "" && got != want {
		t.Fatalf("md5 다름: %s", got)
	}
}
