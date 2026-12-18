package main

import (
	"os"
	"testing"
)

func TestReadExeIcons(t *testing.T) {
	p := os.Getenv("XA_EXE")
	if p == "" {
		t.Skip("XA_EXE 없음")
	}
	ic, err := readExeIcons(p)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for id, b := range ic.icons {
		n += len(b)
		t.Logf("아이콘 %d: %d바이트", id, len(b))
	}
	t.Logf("그룹 %d %q, 언어 %d, 아이콘 %d개, 합 %d바이트", ic.groupName, ic.groupStr, ic.lang, len(ic.icons), n)
	if len(ic.icons) == 0 {
		t.Fatal("없음")
	}
}
