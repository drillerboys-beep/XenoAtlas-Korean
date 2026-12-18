package main

// 버튼 보정: 한글패치 1.4 대사 속 버튼 글자를 북미판 버튼 배치로 바꾼다.
//
// 한글패치 번역은 일본판 대본을 바탕으로 해서, 대사 속 버튼 글자(○ × △ □)가 일본판 배치로 적혀 있다.
// 이 게임 프로그램은 북미판이라 실제 버튼은 북미판 배치다. 예) 라한 마을 아이: 「× 버튼을 누르면서 □ 버튼으로 점프」
// → 북미판은 달리기 ○, 점프 △. XenoAtlas 는 글자 모양을 보고 「할당대로」 버튼 그림으로 바꾸므로 글자가 틀리면 그림도 틀린다.
//
// 고치는 방법: 사용자의 한글패치 적용 디스크(모드 폴더의 disc1·2.bin)에서 그 대사가 든 구역만 풀어
// 버튼 글자 코드(F8 21 ×, F8 27 ○, F8 28 □, F8 29 △)만 바꾸고, 다시 압축해 원래 자리(같은 크기 안)에 넣는다.
// 번역 문장(한글)은 바꾸지 않는다. 디스크 사본을 만들지 않으므로(제자리 고침) 디스크 공간이 늘지 않는다.
// 바꾸기 전 섹터는 보관해 두었다가 「원래대로」 할 때 그대로 되돌린다(한글패치 1.4 MD5 로 돌아감).
// 이 프로그램에는 한글패치 데이터가 들어 있지 않다: data/buttonfix.json 은 위치(풀린 데이터 안 바이트 번호)와 버튼 코드만 담는다.

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
)

//go:embed data/buttonfix.json
var buttonfixJSON []byte

type bfFile struct {
	Disc     int      `json:"disc"`
	Entry    int      `json:"entry"`
	Kind     string   `json:"kind"`    // field: 필드 파일 9구역 중 대사 구역(7) · arch: 묶음 파일의 구역 · lz: 파일 전체가 압축 하나
	Section  int      `json:"section"` // arch 의 구역 번호, field 는 7
	Unpacked int      `json:"unpacked"`
	Before   string   `json:"before"` // 풀린 구역 SHA-256 (한글패치 1.4 그대로)
	After    string   `json:"after"`  // 고친 뒤
	Stream   string   `json:"stream"` // 고친 뒤 디스크에 들어가는 구역(압축 상태) SHA-256. 다르면 예전 시험판 방식으로 고친 것
	Edits    [][3]int `json:"edits"`  // [풀린 데이터 안 위치, 옛 코드 아래 바이트, 새 코드 아래 바이트]
}

type bfDoc struct {
	Files []bfFile `json:"files"`
}

func buttonfixDoc() *bfDoc {
	var d bfDoc
	must(json.Unmarshal(buttonfixJSON, &d))
	return &d
}

const (
	rawSector  = 2352
	userOffset = 24 // Mode2 Form1: 동기 12 + 머리 4 + 부머리 8
	userSize   = 2048
)

// ---- CD 섹터 EDC/ECC (Mode 2 Form 1) ----

var eccFLUT, eccBLUT [256]byte
var edcLUT [256]uint32

func init() {
	for i := 0; i < 256; i++ {
		j := i << 1
		if i&0x80 != 0 {
			j ^= 0x11D
		}
		eccFLUT[i] = byte(j)
		eccBLUT[i^j] = byte(i)
		e := uint32(i)
		for k := 0; k < 8; k++ {
			if e&1 != 0 {
				e = e>>1 ^ 0xD8018001
			} else {
				e >>= 1
			}
		}
		edcLUT[i] = e
	}
}

func edcOf(b []byte) uint32 {
	var e uint32
	for _, c := range b {
		e = e>>8 ^ edcLUT[(e^uint32(c))&0xFF]
	}
	return e
}

func eccBlock(src []byte, majorCount, minorCount, majorMult, minorInc int, dst []byte) {
	size := majorCount * minorCount
	for major := 0; major < majorCount; major++ {
		index := (major>>1)*majorMult + (major & 1)
		var a, b byte
		for minor := 0; minor < minorCount; minor++ {
			t := src[index]
			index += minorInc
			if index >= size {
				index -= size
			}
			a ^= t
			b ^= t
			a = eccFLUT[a]
		}
		a = eccBLUT[eccFLUT[a]^b]
		dst[major] = a
		dst[major+majorCount] = a ^ b
	}
}

// sealSector: 사용자 데이터를 바꾼 Mode2 Form1 섹터의 EDC·ECC 를 다시 계산한다
func sealSector(s []byte) {
	binary.LittleEndian.PutUint32(s[0x818:], edcOf(s[0x10:0x818]))
	var addr [4]byte
	copy(addr[:], s[12:16])
	for i := 12; i < 16; i++ {
		s[i] = 0 // Mode 2 는 머리를 0 으로 보고 ECC 를 낸다
	}
	eccBlock(s[0xC:], 86, 24, 2, 86, s[0x81C:])
	eccBlock(s[0xC:], 52, 43, 86, 88, s[0x8C8:])
	copy(s[12:16], addr[:])
}

// sectorSealed: 섹터의 EDC·ECC 가 맞는지 (시험·확인용)
func sectorSealed(s []byte) bool {
	c := append([]byte(nil), s...)
	sealSector(c)
	return bytes.Equal(c, s)
}

// ---- 게임 디스크 파일 표 ----

type binDisc struct {
	f   *os.File
	ent [][2]int64 // 시작 섹터, 크기
}

func openBinDisc(path string, write bool) (*binDisc, error) {
	flag := os.O_RDONLY
	if write {
		flag = os.O_RDWR
	}
	f, err := os.OpenFile(path, flag, 0)
	if err != nil {
		return nil, err
	}
	d := &binDisc{f: f}
	tab, err := d.user(24, 16*userSize)
	if err != nil {
		f.Close()
		return nil, err
	}
	for i := 0; i+7 <= len(tab); i += 7 {
		st := int64(tab[i]) | int64(tab[i+1])<<8 | int64(tab[i+2])<<16
		sz := int64(int32(binary.LittleEndian.Uint32(tab[i+3:])))
		d.ent = append(d.ent, [2]int64{st, sz})
	}
	return d, nil
}

func (d *binDisc) Close() error { return d.f.Close() }

// user: 섹터 lba 부터 n 바이트의 사용자 데이터
func (d *binDisc) user(lba int64, n int) ([]byte, error) {
	out := make([]byte, 0, n)
	s := make([]byte, rawSector)
	for len(out) < n {
		if _, err := d.f.ReadAt(s, lba*rawSector); err != nil {
			return nil, err
		}
		k := n - len(out)
		if k > userSize {
			k = userSize
		}
		out = append(out, s[userOffset:userOffset+k]...)
		lba++
	}
	return out, nil
}

func (d *binDisc) entry(i int) (start int64, data []byte, err error) {
	if i < 0 || i >= len(d.ent) {
		return 0, nil, fmt.Errorf("파일 %d 없음", i)
	}
	st, sz := d.ent[i][0], d.ent[i][1]
	if sz <= 0 || st == 0xFFFFFF || sz > 16<<20 {
		return 0, nil, fmt.Errorf("파일 %d 비어 있음", i)
	}
	b, err := d.user(st, int(sz))
	return st, b, err
}

// rawSectors: 섹터 원본(2352바이트씩)
func (d *binDisc) rawSectors(lba int64, n int) ([]byte, error) {
	b := make([]byte, n*rawSector)
	_, err := d.f.ReadAt(b, lba*rawSector)
	return b, err
}

// ---- LZ (게임의 압축: 앞 4바이트 풀린 크기, 깃발 바이트 LSB 먼저, 1=참조 2바이트(거리 12비트, 길이 4비트+3)) ----

func lzUnpack(b []byte) ([]byte, error) {
	if len(b) < 4 {
		return nil, errors.New("압축 데이터가 짧음")
	}
	n := int(binary.LittleEndian.Uint32(b))
	if n > 16<<20 {
		return nil, errors.New("풀린 크기가 이상함")
	}
	out := make([]byte, 0, n)
	i := 4
	for len(out) < n && i < len(b) {
		f := b[i]
		i++
		for k := 0; k < 8 && len(out) < n && i < len(b); k++ {
			if f&1 != 0 {
				if i+1 >= len(b) {
					return nil, errors.New("참조가 잘림")
				}
				v := int(b[i]) | int(b[i+1])<<8
				i += 2
				off, ln := v&0xFFF, v>>12+3
				if off == 0 || off > len(out) {
					return nil, errors.New("참조 거리가 이상함")
				}
				for j := 0; j < ln; j++ {
					out = append(out, out[len(out)-off])
				}
			} else {
				out = append(out, b[i])
				i++
			}
			f >>= 1
		}
	}
	if n-len(out) > 8 {
		return nil, errors.New("풀린 크기가 모자람")
	}
	// 한글패치 압축은 끝의 몇 바이트(대사 뒤 빈자리)를 적지 않은 것이 있다: 0 으로 채운다.
	// 마지막 참조가 크기를 넘겨 쓴 부분은 버린다(게임도 크기만큼만 씀).
	for len(out) < n {
		out = append(out, 0)
	}
	return out[:n], nil
}

// lzTok: 압축 낱말 하나. ln==0 이면 글자 하나(lit), 아니면 참조(off, ln)
type lzTok struct {
	lit     byte
	off, ln int
}

// lzTokens: 가장 짧게 되도록(최적 분할) 나눈다. 같은 입력이면 늘 같은 결과.
func lzTokens(d []byte) []lzTok {
	n := len(d)
	const win, maxLen = 4095, 18
	best := make([]int, n)
	bestOff := make([]int, n)
	head := make([]int32, 1<<16)
	for i := range head {
		head[i] = -1
	}
	prev := make([]int32, n)
	hash := func(i int) int { return (int(d[i])<<8 ^ int(d[i+1])<<4 ^ int(d[i+2])) & 0xFFFF }
	for i := 0; i < n; i++ {
		if i+2 < n {
			h := hash(i)
			for j := int(head[h]); j >= 0 && i-j <= win; j = int(prev[j]) {
				l := 0
				for l < maxLen && i+l < n && d[j+l] == d[i+l] {
					l++
				}
				if l > best[i] || (l == best[i] && i-j < bestOff[i]) {
					best[i], bestOff[i] = l, i-j
					if l == maxLen && i-j == 1 {
						break
					}
				}
			}
			prev[i] = head[h]
			head[h] = int32(i)
		}
		if best[i] < 3 {
			best[i] = 0
		}
	}
	cost := make([]int, n+1)
	pick := make([]int, n)
	for i := n - 1; i >= 0; i-- {
		cost[i], pick[i] = 9+cost[i+1], 1
		for l := 3; l <= best[i]; l++ {
			if c := 17 + cost[i+l]; c < cost[i] {
				cost[i], pick[i] = c, l
			}
		}
	}
	var t []lzTok
	for i := 0; i < n; {
		if l := pick[i]; l >= 3 {
			t = append(t, lzTok{off: bestOff[i], ln: l})
			i += l
		} else {
			t = append(t, lzTok{lit: d[i]})
			i++
		}
	}
	return t
}

func lzEncode(n int, t []lzTok) []byte {
	out := make([]byte, 4, n/2+16)
	binary.LittleEndian.PutUint32(out, uint32(n))
	flagAt, bit := -1, 8
	for _, k := range t {
		if bit == 8 {
			flagAt, bit = len(out), 0
			out = append(out, 0)
		}
		if k.ln >= 3 {
			out[flagAt] |= 1 << bit
			v := k.off | (k.ln-3)<<12
			out = append(out, byte(v), byte(v>>8))
		} else {
			out = append(out, k.lit)
		}
		bit++
	}
	return out
}

// lzPack: 가장 짧게 압축한다.
func lzPack(d []byte) []byte { return lzEncode(len(d), lzTokens(d)) }

// lzEngineNeed: 게임(XenoAtlas)은 깃발 묶음 8개를 끝까지 읽은 뒤에야 멈춘다.
// 마지막 묶음의 남은 칸은 글자로 읽으므로, 압축 끝 뒤에 그만큼 바이트가 더 있어야 「모자람」 표시가 안 난다.
func lzEngineNeed(t []lzTok) int {
	if r := len(t) % 8; r != 0 {
		return 8 - r
	}
	return 0
}

// lzPackFit: room 바이트 안에 넣되, 게임이 끝까지 읽어도 자리 안에서 끝나게(모자람 표시 없음) 만든다.
// 가장 짧은 분할에서 끝쪽 참조를 글자로 풀거나 둘로 나눠 낱말 수를 8의 배수에 맞춘다.
func lzPackFit(d []byte, room int) ([]byte, bool) {
	base := lzTokens(d)
	ok := func(t []lzTok) bool { return len(lzEncode(len(d), t))+lzEngineNeed(t) <= room }
	if ok(base) {
		return lzEncode(len(d), base), true
	}
	var bestT []lzTok
	bestLen := 1 << 30
	try := func(t []lzTok) {
		if ok(t) {
			if l := len(lzEncode(len(d), t)); l < bestLen {
				bestLen, bestT = l, t
			}
		}
	}
	pos := make([]int, len(base)) // 각 낱말이 시작하는 풀린 위치
	at := 0
	for i, k := range base {
		pos[i] = at
		if k.ln >= 3 {
			at += k.ln
		} else {
			at++
		}
	}
	refs := []int{}
	for i := len(base) - 1; i >= 0 && len(refs) < 24; i-- {
		if base[i].ln >= 3 {
			refs = append(refs, i)
		}
	}
	// 바꿈 하나: 참조 i 를 (a) 글자 몇 개 + 남은 참조 로 나누거나 (b) 참조 둘로 나눈다
	variants := func(t []lzTok, i int) [][]lzTok {
		var vs [][]lzTok
		k := t[i]
		for lits := 1; lits <= k.ln; lits++ {
			rest := k.ln - lits
			if rest != 0 && rest < 3 {
				continue
			}
			var mid []lzTok
			for j := 0; j < lits; j++ {
				mid = append(mid, lzTok{lit: d[pos[i]+j]})
			}
			if rest > 0 {
				mid = append(mid, lzTok{off: k.off, ln: rest})
			}
			vs = append(vs, append(append(append([]lzTok{}, t[:i]...), mid...), t[i+1:]...))
		}
		for a := 3; a+3 <= k.ln; a++ {
			mid := []lzTok{{off: k.off, ln: a}, {off: k.off, ln: k.ln - a}}
			vs = append(vs, append(append(append([]lzTok{}, t[:i]...), mid...), t[i+1:]...))
		}
		return vs
	}
	for _, i := range refs {
		for _, v := range variants(base, i) {
			try(v)
		}
	}
	if bestT == nil { // 둘 바꿈
		for x, i := range refs {
			for _, v := range variants(base, i) {
				for _, j := range refs[x+1:] {
					// j 는 i 보다 앞이라 위치가 그대로다
					for _, w := range variants(v, j) {
						try(w)
					}
				}
			}
		}
	}
	if bestT == nil {
		return lzEncode(len(d), base), false
	}
	return lzEncode(len(d), bestT), true
}

// lzEngineRead: XenoAtlas(atlas::decompress)가 읽는 방식 그대로 푼다.
// 깃발 묶음 8칸을 끝까지 처리한 뒤에야 풀린 크기를 확인한다. short: 입력이 먼저 끝남, bad: 참조가 이상함.
// 게임은 결과를 풀린 크기에 맞춰 자르거나 0 으로 채워 쓴다.
func lzEngineRead(b []byte) (out []byte, short, bad bool) {
	if len(b) <= 3 {
		return nil, true, false
	}
	total := int(binary.LittleEndian.Uint32(b))
	i := 4
	for {
		if i+1 > len(b) {
			return out, true, false
		}
		f := b[i]
		i++
		for k := 0; k < 8; k++ {
			if f&(1<<k) != 0 {
				if i+2 > len(b) {
					return out, true, false
				}
				v := int(b[i]) | int(b[i+1])<<8
				i += 2
				off, ln := v&0xFFF, v>>12+3
				if off == 0 || off > len(out) {
					return out, false, true
				}
				for j := 0; j < ln; j++ {
					out = append(out, out[len(out)-off])
				}
			} else {
				if i+1 > len(b) {
					return out, true, false
				}
				out = append(out, b[i])
				i++
			}
		}
		if len(out) >= total {
			return out, false, false
		}
	}
}

// lzEngineSees: 게임이 실제로 쓰게 되는 풀린 내용(크기에 맞춤)
func lzEngineSees(b []byte, n int) ([]byte, bool, bool) {
	o, short, bad := lzEngineRead(b)
	r := make([]byte, n)
	copy(r, o)
	return r, short, bad
}

// lzPatchLiterals: 원래 압축 흐름에서 버튼 글자가 「글자」로 들어 있으면 그 바이트만 바꾼다.
// 흐름 길이·모양이 그대로라 게임이 읽는 방식도 원본과 똑같다. 안 되면 nil.
func lzPatchLiterals(seg []byte, edits [][3]int, want []byte) []byte {
	if len(seg) < 4 {
		return nil
	}
	n := int(binary.LittleEndian.Uint32(seg))
	src := make([]int, 0, n) // 풀린 바이트마다 입력 위치(참조로 만든 것은 -1)
	i := 4
	for len(src) < n && i < len(seg) {
		f := seg[i]
		i++
		for k := 0; k < 8 && len(src) < n && i < len(seg); k++ {
			if f&1 != 0 {
				if i+1 >= len(seg) {
					return nil
				}
				v := int(seg[i]) | int(seg[i+1])<<8
				i += 2
				for j := 0; j < v>>12+3; j++ {
					src = append(src, -1)
				}
			} else {
				src = append(src, i)
				i++
			}
			f >>= 1
		}
	}
	out := append([]byte(nil), seg...)
	for _, e := range edits {
		if e[0] >= len(src) || src[e[0]] < 0 {
			return nil
		}
		out[src[e[0]]] = byte(e[2])
	}
	o1, s1, b1 := lzEngineSees(seg, n)
	o2, s2, b2 := lzEngineSees(out, n)
	_ = o1
	if b2 || b1 || s1 != s2 || !bytes.Equal(o2, want) {
		return nil
	}
	if u, err := lzUnpack(out); err != nil || !bytes.Equal(u, want) {
		return nil
	}
	return out
}

// ---- 구역 찾기 ----

func bfSpan(kind string, sec int, file []byte) (int, int, error) {
	switch kind {
	case "lz":
		return 0, len(file), nil
	case "field":
		if len(file) < 0x154 {
			return 0, 0, errors.New("필드 파일이 짧음")
		}
		var o [9]int
		for k := range o {
			o[k] = int(binary.LittleEndian.Uint32(file[0x130+4*k:]))
		}
		for k := 0; k < 8; k++ {
			if o[k] >= o[k+1] {
				return 0, 0, errors.New("필드 파일 구역 표가 이상함")
			}
		}
		if o[8] > len(file) {
			return 0, 0, errors.New("필드 파일 구역이 파일 밖")
		}
		return o[sec], o[sec+1], nil
	case "arch":
		if len(file) < 8 {
			return 0, 0, errors.New("묶음 파일이 짧음")
		}
		n := int(binary.LittleEndian.Uint32(file))
		if sec+1 > n || 8+4*n > len(file) {
			return 0, 0, errors.New("묶음 파일 구역 번호가 이상함")
		}
		a := int(binary.LittleEndian.Uint32(file[4+4*sec:]))
		b := int(binary.LittleEndian.Uint32(file[8+4*sec:]))
		if a >= b || b > len(file) {
			return 0, 0, errors.New("묶음 파일 구역 표가 이상함")
		}
		return a, b, nil
	}
	return 0, 0, errors.New("모르는 구역 종류")
}

func sha256Of(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

// ---- 보정 ----

// bfState: 디스크 상태
//
//	"original": 한글패치 1.4 그대로 · "fixed": 이미 고침 · "mixed": 일부만 · "unknown": 알아볼 수 없음
func bfState(path string, disc int) (string, error) {
	d, err := openBinDisc(path, false)
	if err != nil {
		return "", err
	}
	defer d.Close()
	var orig, fixed, other int
	for _, f := range buttonfixDoc().Files {
		if f.Disc != disc {
			continue
		}
		_, file, err := d.entry(f.Entry)
		if err != nil {
			other++
			continue
		}
		a, b, err := bfSpan(f.Kind, f.Section, file)
		if err != nil {
			other++
			continue
		}
		u, err := lzUnpack(file[a:b])
		if err != nil {
			other++
			continue
		}
		switch sha256Of(u) {
		case f.Before:
			orig++
		case f.After:
			fixed++
		default:
			other++
		}
	}
	switch {
	case other > 0:
		return "unknown", nil
	case orig > 0 && fixed > 0:
		return "mixed", nil
	case fixed > 0:
		return "fixed", nil
	}
	return "original", nil
}

// bfStreamsCurrent: 고친 구역들이 지금 방식으로 고친 것과 바이트까지 같은가
func bfStreamsCurrent(path string, disc int) bool {
	d, err := openBinDisc(path, false)
	if err != nil {
		return false
	}
	defer d.Close()
	for _, f := range buttonfixDoc().Files {
		if f.Disc != disc || f.Stream == "" {
			continue
		}
		_, file, err := d.entry(f.Entry)
		if err != nil {
			return false
		}
		a, b, err := bfSpan(f.Kind, f.Section, file)
		if err != nil || sha256Of(file[a:b]) != f.Stream {
			return false
		}
	}
	return true
}

// 보관 파일: 바꾼 섹터의 원래 모습(2352바이트)과 그 섹터 번호
var bfMagic = []byte("XAKO-BTNFIX1\x00\x00\x00\x00")

type bfSector struct {
	lba int64
	raw []byte
}

func writeBackup(path string, secs []bfSector) error {
	var buf bytes.Buffer
	buf.Write(bfMagic)
	binary.Write(&buf, binary.LittleEndian, uint32(len(secs)))
	for _, s := range secs {
		binary.Write(&buf, binary.LittleEndian, uint32(s.lba))
		buf.Write(s.raw)
	}
	sum := sha256.Sum256(buf.Bytes())
	buf.Write(sum[:])
	tmp := path + ".part"
	if err := os.WriteFile(tmp, buf.Bytes(), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func readBackup(path string) ([]bfSector, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(b) < len(bfMagic)+4+32 || !bytes.Equal(b[:len(bfMagic)], bfMagic) {
		return nil, errors.New("보관 파일 형식이 다름")
	}
	body, sum := b[:len(b)-32], b[len(b)-32:]
	if s := sha256.Sum256(body); !bytes.Equal(s[:], sum) {
		return nil, errors.New("보관 파일이 손상됨")
	}
	r := bytes.NewReader(body[len(bfMagic):])
	var n uint32
	binary.Read(r, binary.LittleEndian, &n)
	var out []bfSector
	for i := uint32(0); i < n; i++ {
		var lba uint32
		if err := binary.Read(r, binary.LittleEndian, &lba); err != nil {
			return nil, err
		}
		raw := make([]byte, rawSector)
		if _, err := io.ReadFull(r, raw); err != nil {
			return nil, err
		}
		out = append(out, bfSector{int64(lba), raw})
	}
	return out, nil
}

// buttonFixDisc: 디스크 path(한글패치 1.4 적용본, 디스크 번호 disc)를 제자리에서 고친다.
// backup 에 바꾸기 전 섹터를 남긴다(이미 있으면 그대로 둔다). 돌려주는 값: 바꾼 버튼 글자 수.
func buttonFixDisc(path string, disc int, backup string) (int, error) {
	st, err := bfState(path, disc)
	if err != nil {
		return 0, err
	}
	switch st {
	case "fixed":
		if bfStreamsCurrent(path, disc) {
			return 0, nil
		}
		// 예전 시험판(1.4.1 첫 시험판) 방식으로 고친 디스크: 보관해 둔 원래 섹터로 되돌린 뒤 지금 방식으로 다시 고친다
		if !exists(backup) {
			return 0, nil
		}
		if err := buttonUnfixDisc(path, disc, backup); err != nil {
			return 0, err
		}
		os.Remove(backup)
		return buttonFixDisc(path, disc, backup)
	case "unknown":
		return 0, errors.New("한글패치 1.4 디스크와 내용이 달라 고치지 않았습니다")
	}
	d, err := openBinDisc(path, true)
	if err != nil {
		return 0, err
	}
	defer d.Close()
	type plan struct {
		start int64
		file  []byte // 고친 파일 전체(사용자 데이터)
		from  int    // 바뀐 바이트 범위(파일 안)
		to    int
	}
	var plans []plan
	count := 0
	for _, f := range buttonfixDoc().Files {
		if f.Disc != disc {
			continue
		}
		start, file, err := d.entry(f.Entry)
		if err != nil {
			return 0, err
		}
		a, b, err := bfSpan(f.Kind, f.Section, file)
		if err != nil {
			return 0, err
		}
		u, err := lzUnpack(file[a:b])
		if err != nil {
			return 0, err
		}
		if sha256Of(u) == f.After {
			continue
		}
		if sha256Of(u) != f.Before || len(u) != f.Unpacked {
			return 0, fmt.Errorf("파일 %d 내용이 한글패치 1.4 와 다름", f.Entry)
		}
		for _, e := range f.Edits {
			p := e[0]
			if p < 1 || p >= len(u) || u[p-1] != 0xF8 || int(u[p]) != e[1] {
				return 0, fmt.Errorf("파일 %d 위치 %d 가 예상한 버튼 글자가 아님", f.Entry, p)
			}
			u[p] = byte(e[2])
			count++
		}
		if sha256Of(u) != f.After {
			return 0, fmt.Errorf("파일 %d 고친 결과가 예상과 다름", f.Entry)
		}
		nf := append([]byte(nil), file...)
		if p := lzPatchLiterals(file[a:b], f.Edits, u); p != nil {
			// 1순위: 원래 압축 흐름 그대로, 버튼 글자 바이트만 바꿈
			copy(nf[a:], p)
		} else {
			// 2순위: 다시 압축. 게임이 마지막 깃발 묶음까지 읽어도 자리 안에서 끝나게 맞춘다.
			_, origShort, _ := lzEngineRead(file[a:b])
			packed, whole := lzPackFit(u, b-a)
			if len(packed) > b-a {
				return 0, fmt.Errorf("파일 %d: 다시 압축한 크기(%d)가 원래 자리(%d)보다 큼", f.Entry, len(packed), b-a)
			}
			if chk, err := lzUnpack(packed); err != nil || !bytes.Equal(chk, u) {
				return 0, fmt.Errorf("파일 %d: 다시 압축한 것을 풀어 보니 다름", f.Entry)
			}
			copy(nf[a:], packed)
			for k := a + len(packed); k < b; k++ {
				nf[k] = 0 // 남는 자리: 게임은 마지막 깃발 묶음의 빈 칸을 이 0 으로 읽고, 풀린 크기를 넘는 몫은 버린다
			}
			seen, short, bad := lzEngineSees(nf[a:b], len(u))
			if bad || !bytes.Equal(seen, u) || (short && !(origShort && !whole)) {
				return 0, fmt.Errorf("파일 %d: 게임 방식으로 풀어 보니 맞지 않음", f.Entry)
			}
		}
		plans = append(plans, plan{start, nf, a, b})
	}
	if len(plans) == 0 {
		return 0, nil
	}
	// 바꿀 섹터 모으기
	touched := map[int64]bool{}
	for _, p := range plans {
		for s := p.from / userSize; s <= (p.to-1)/userSize; s++ {
			touched[p.start+int64(s)] = true
		}
	}
	lbas := make([]int64, 0, len(touched))
	for l := range touched {
		lbas = append(lbas, l)
	}
	sort.Slice(lbas, func(i, j int) bool { return lbas[i] < lbas[j] })
	if !exists(backup) {
		var secs []bfSector
		for _, l := range lbas {
			raw, err := d.rawSectors(l, 1)
			if err != nil {
				return 0, err
			}
			secs = append(secs, bfSector{l, raw})
		}
		if err := writeBackup(backup, secs); err != nil {
			return 0, fmt.Errorf("보관 파일을 쓰지 못함: %v", err)
		}
	}
	for _, p := range plans {
		for s := p.from / userSize; s <= (p.to-1)/userSize; s++ {
			lba := p.start + int64(s)
			raw, err := d.rawSectors(lba, 1)
			if err != nil {
				return 0, err
			}
			lo := s * userSize
			hi := lo + userSize
			if hi > len(p.file) {
				hi = len(p.file)
			}
			copy(raw[userOffset:], p.file[lo:hi])
			sealSector(raw)
			if _, err := d.f.WriteAt(raw, lba*rawSector); err != nil {
				return 0, err
			}
		}
	}
	if err := d.f.Sync(); err != nil {
		return 0, err
	}
	if st, err := bfState(path, disc); err != nil || st != "fixed" {
		return 0, fmt.Errorf("고친 뒤 확인 실패(%s)", st)
	}
	return count, nil
}

// buttonUnfixDisc: 보관해 둔 섹터로 되돌린다(한글패치 1.4 그대로가 됨).
func buttonUnfixDisc(path string, disc int, backup string) error {
	st, err := bfState(path, disc)
	if err != nil {
		return err
	}
	if st == "original" {
		return nil
	}
	secs, err := readBackup(backup)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	for _, s := range secs {
		if _, err := f.WriteAt(s.raw, s.lba*rawSector); err != nil {
			f.Close()
			return err
		}
	}
	if err := f.Close(); err != nil {
		return err
	}
	if st, err := bfState(path, disc); err != nil || st != "original" {
		return fmt.Errorf("되돌린 뒤 확인 실패(%s)", st)
	}
	return nil
}

// 끄기 파일: 게임 폴더에 이 파일이 있으면 보정을 하지 않고, 이미 고친 디스크는 되돌린다
const buttonFixOffFile = "한국어패치_버튼보정_끄기.txt"

func buttonBackupPath(game string, disc int) string {
	return filepath.Join(game, filepath.FromSlash(koStore), fmt.Sprintf("buttonfix_disc%d.bak", disc))
}

// fixButtonsAt: 데이터 폴더 dd 의 한국어 모드 디스크를 보정한다(또는 끄기 파일이 있으면 되돌린다).
// 모드 디스크는 KOR 폴더 디스크의 하드 링크일 수 있어 그 파일도 함께 바뀐다(크기·자리는 그대로).
func fixButtonsAt(game, dd string, quiet bool) {
	if dd == "" {
		return
	}
	say := func(f string, a ...any) {
		if !quiet {
			fmt.Printf(f, a...)
		}
	}
	off := exists(filepath.Join(game, buttonFixOffFile))
	for _, md := range koreanModsAt(dd, koDoc()) {
		for n := 1; n <= 2; n++ {
			bin := filepath.Join(md, fmt.Sprintf("disc%d.bin", n))
			bak := buttonBackupPath(game, n)
			if off {
				if st, _ := bfState(bin, n); st == "fixed" || st == "mixed" {
					if err := buttonUnfixDisc(bin, n, bak); err != nil {
						say("      버튼 보정을 되돌리지 못했습니다(CD%d): %v\n", n, err)
					} else {
						say("      버튼 보정을 껐습니다(CD%d 한글패치 원래대로)\n", n)
					}
				}
				continue
			}
			os.MkdirAll(filepath.Dir(bak), 0o755)
			k, err := buttonFixDisc(bin, n, bak)
			if err != nil {
				say("      대사 속 버튼 글자 보정을 하지 못했습니다(CD%d): %v\n", n, err)
			} else if k > 0 {
				say("      대사 속 버튼 글자를 북미판 배치로 고침(CD%d, %d곳)\n", n, k)
			}
		}
	}
}

// unfixButtonsAll: 패치를 지울 때, 고쳐 둔 디스크(데이터 폴더들의 한국어 모드, KOR·KOR_mod 폴더)를 한글패치 1.4 그대로 되돌린다.
// 보관 파일(xenoatlas_ko 폴더)을 지우기 전에 불러야 한다. 하드 링크로 이어진 파일은 한 번 되돌리면 함께 돌아온다.
func unfixButtonsAll(game string, dds []string) {
	var bins []string
	for _, dd := range dds {
		for _, md := range koreanModsAt(dd, koDoc()) {
			bins = append(bins, filepath.Join(md, "disc1.bin"), filepath.Join(md, "disc2.bin"))
		}
	}
	for _, sub := range []string{"KOR", "KOR_mod"} {
		ents, _ := os.ReadDir(filepath.Join(game, sub))
		for _, e := range ents {
			if !e.IsDir() && filepath.Ext(e.Name()) == ".bin" {
				bins = append(bins, filepath.Join(game, sub, e.Name()))
			}
		}
	}
	for _, bin := range bins {
		info, err := os.Stat(bin)
		if err != nil {
			continue
		}
		for n := 1; n <= 2; n++ {
			if info.Size() != discSpecs[n-1].korSize {
				continue
			}
			if st, _ := bfState(bin, n); st == "fixed" || st == "mixed" {
				if err := buttonUnfixDisc(bin, n, buttonBackupPath(game, n)); err != nil {
					fmt.Printf("  버튼 글자 보정을 되돌리지 못함(%s): %v\n", bin, err)
				} else {
					fmt.Printf("  버튼 글자 보정을 되돌림: %s\n", bin)
				}
			}
		}
	}
}
