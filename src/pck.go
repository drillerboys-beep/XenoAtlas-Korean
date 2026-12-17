package main

// Godot 4 PCK(GDPC v2) 읽기·쓰기와 GDScript 바이너리(.gdc) 상수 교체

import (
	"bytes"
	"crypto/md5"
	"crypto/sha1"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"

	"github.com/klauspost/compress/zstd"
)

type pckEntry struct {
	pos  int64 // 목록 안에서 (위치, 크기, md5) 가 시작하는 곳
	off  uint64
	size uint64
	md5  [16]byte
}

type pckFile struct {
	path     string
	fileBase uint64
	entries  map[string]pckEntry
	order    []string
}

func openPck(path string) (*pckFile, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	head := make([]byte, 32)
	if _, err := io.ReadFull(f, head); err != nil {
		return nil, err
	}
	if string(head[:4]) != "GDPC" || binary.LittleEndian.Uint32(head[4:]) != 2 || binary.LittleEndian.Uint32(head[20:]) != 0 {
		return nil, fmt.Errorf("XenoAtlas.pck 형식이 예상과 다릅니다(GDPC v2 아님)")
	}
	p := &pckFile{path: path, fileBase: binary.LittleEndian.Uint64(head[24:]), entries: map[string]pckEntry{}}
	if _, err := f.Seek(64, io.SeekCurrent); err != nil {
		return nil, err
	}
	var n uint32
	if err := binary.Read(f, binary.LittleEndian, &n); err != nil {
		return nil, err
	}
	pos := int64(32 + 64 + 4)
	for i := uint32(0); i < n; i++ {
		var ln uint32
		if err := binary.Read(f, binary.LittleEndian, &ln); err != nil {
			return nil, err
		}
		name := make([]byte, ln)
		if _, err := io.ReadFull(f, name); err != nil {
			return nil, err
		}
		pos += 4 + int64(ln)
		rest := make([]byte, 16+16+4)
		if _, err := io.ReadFull(f, rest); err != nil {
			return nil, err
		}
		e := pckEntry{pos: pos, off: binary.LittleEndian.Uint64(rest[0:]), size: binary.LittleEndian.Uint64(rest[8:])}
		copy(e.md5[:], rest[16:32])
		pos += int64(len(rest))
		key := strings.TrimRight(string(name), "\x00")
		p.entries[key] = e
		p.order = append(p.order, key)
	}
	return p, nil
}

func (p *pckFile) read(name string) ([]byte, error) {
	e, ok := p.entries[name]
	if !ok {
		return nil, fmt.Errorf("XenoAtlas.pck 안에 %s 파일이 없습니다. 버전이 다릅니다", name)
	}
	f, err := os.Open(p.path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data := make([]byte, e.size)
	if _, err := f.ReadAt(data, int64(p.fileBase+e.off)); err != nil {
		return nil, err
	}
	if md5.Sum(data) != e.md5 {
		return nil, fmt.Errorf("XenoAtlas.pck 안 파일이 손상되었습니다(MD5 불일치): %s", name)
	}
	return data, nil
}

// 원본 pck를 복사하고 바뀐 파일만 끝에 덧붙인 뒤 목록(위치·크기·MD5)을 고친다
func writePck(src *pckFile, dst string, repl map[string][]byte, order []string) error {
	tmp := dst + ".tmp"
	in, err := os.Open(src.path)
	if err != nil {
		return err
	}
	out, err := os.Create(tmp)
	if err != nil {
		in.Close()
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		in.Close()
		out.Close()
		return err
	}
	in.Close()
	end, _ := out.Seek(0, io.SeekEnd)
	for _, name := range order {
		data := repl[name]
		pad := (32 - end%32) % 32
		if _, err := out.Write(make([]byte, pad)); err != nil {
			out.Close()
			return err
		}
		end += pad
		at := end
		if _, err := out.Write(data); err != nil {
			out.Close()
			return err
		}
		end += int64(len(data))
		rec := make([]byte, 32)
		binary.LittleEndian.PutUint64(rec[0:], uint64(at)-src.fileBase)
		binary.LittleEndian.PutUint64(rec[8:], uint64(len(data)))
		sum := md5.Sum(data)
		copy(rec[16:], sum[:])
		if _, err := out.WriteAt(rec, src.entries[name].pos); err != nil {
			out.Close()
			return err
		}
	}
	if err := out.Close(); err != nil {
		return err
	}
	os.Remove(dst)
	if err := os.Rename(tmp, dst); err != nil {
		return err
	}
	chk, err := openPck(dst)
	if err != nil {
		return err
	}
	for _, name := range order {
		got, err := chk.read(name)
		if err != nil || !bytes.Equal(got, repl[name]) {
			return fmt.Errorf("한국어 pck 검증 실패: %s", name)
		}
	}
	return nil
}

// ---------------------------------------------------------------- .gdc

var zdec, _ = zstd.NewReader(nil)
var zenc, _ = zstd.NewWriter(nil, zstd.WithEncoderLevel(zstd.SpeedBestCompression))

type uiEdit struct {
	I        int       `json:"i"`
	Sha      string    `json:"sha"`
	Set      *string   `json:"set"`
	Append   string    `json:"append"`
	Retarget *retarget `json:"retarget"`
	Splice   *splice   `json:"splice"`
	Builds   []string  `json:"builds"` // 비어 있으면 모든 빌드, 아니면 이 빌드들에만
}

// 편집을 이 빌드에 적용할지: 알려진 빌드면 Builds 를 따르고, 모르는 빌드면 모두 시도한다(내용으로 찾아 맞는 것만 들어감)
func (e uiEdit) forBuild(build string, known bool) bool {
	if len(e.Builds) == 0 || !known {
		return true
	}
	for _, b := range e.Builds {
		if b == build {
			return true
		}
	}
	return false
}

// retarget: 정수 상수 하나를 쓰는 여러 토큰 가운데 몇 개만 새 정수 상수를 보게 한다.
// (한 스크립트 안에서 같은 값의 상수는 하나로 묶여 있어 값을 바꾸면 모든 곳이 바뀌므로)
type retarget struct {
	Tokens []int `json:"tokens"`
	Int    int64 `json:"int"`
}

// splice: 원래 스크립트의 토큰 번호 At 앞에 토큰을 끼워 넣는다.
// 끼워 넣는 토큰은 원래 스크립트의 토큰(Like)을 본떠 만들고, 문자열 상수(S)·정수 상수(Int)·식별자(ID)만 바꾼다.
// LineCol 이 있으면 끼워 넣은 토큰이 새 줄이 되고, 그 줄의 들여쓰기는 토큰 LineCol 의 줄과 같다.
// Script 는 원래 스크립트(.gdc) 전체의 SHA-256 — 토큰 번호가 맞는지 확인한다.
type splice struct {
	Script  string      `json:"script_sha256"`
	At      int         `json:"at"`
	LineCol *int        `json:"line_col_of"`
	Toks    []spliceTok `json:"toks"`
}

type spliceTok struct {
	Like int     `json:"like"`
	S    *string `json:"s"`
	ID   *string `json:"id"`
	Int  *int64  `json:"int"` // 정수 상수(본뜬 토큰도 상수여야 함)
}

func sha16(s string) string {
	h := sha1.Sum([]byte(s))
	return hex.EncodeToString(h[:])[:16]
}

// 상수 하나를 읽고 (문자열이면 값, 다음 위치) 를 돌려준다
func gdcVariant(b []byte, o int) (string, bool, int, error) {
	if o+4 > len(b) {
		return "", false, 0, fmt.Errorf("스크립트가 짧습니다")
	}
	t := binary.LittleEndian.Uint32(b[o:])
	o += 4
	ty, flag := t&0xff, t>>16
	switch ty {
	case 0:
		return "", false, o, nil
	case 1:
		return "", false, o + 4, nil
	case 2, 3:
		if flag&1 != 0 {
			return "", false, o + 8, nil
		}
		return "", false, o + 4, nil
	case 4, 21, 22:
		n := int(binary.LittleEndian.Uint32(b[o:]))
		o += 4
		s := string(b[o : o+n])
		o += n + (4-n%4)%4
		return s, ty == 4, o, nil
	case 5, 6:
		return "", false, o + 8, nil
	case 9:
		return "", false, o + 12, nil
	case 20:
		return "", false, o + 16, nil
	}
	return "", false, 0, fmt.Errorf("스크립트 상수 형식(%d)을 읽을 수 없습니다", ty)
}

// 정수 상수의 값 (아니면 ok=false)
func gdcInt(b []byte, o int) (int64, bool) {
	if o+8 > len(b) {
		return 0, false
	}
	t := binary.LittleEndian.Uint32(b[o:])
	if t&0xff != 2 {
		return 0, false
	}
	if t>>16&1 != 0 {
		return int64(binary.LittleEndian.Uint64(b[o+4:])), true
	}
	return int64(int32(binary.LittleEndian.Uint32(b[o+4:]))), true
}

func encInt(v int64) []byte {
	if v >= -2147483648 && v <= 2147483647 {
		out := make([]byte, 8)
		binary.LittleEndian.PutUint32(out[0:], 2)
		binary.LittleEndian.PutUint32(out[4:], uint32(int32(v)))
		return out
	}
	out := make([]byte, 12)
	binary.LittleEndian.PutUint32(out[0:], 2|1<<16)
	binary.LittleEndian.PutUint64(out[4:], uint64(v))
	return out
}

func encStr(s string) []byte {
	b := []byte(s)
	out := make([]byte, 8, 8+len(b)+4)
	binary.LittleEndian.PutUint32(out[0:], 4)
	binary.LittleEndian.PutUint32(out[4:], uint32(len(b)))
	out = append(out, b...)
	out = append(out, make([]byte, (4-len(b)%4)%4)...)
	return out
}

// ---- .gdc 전체를 읽어 고친 뒤 다시 쓰기 (Godot 4.4 토큰 버퍼, 버전 100)

type gdcFile struct {
	ver        uint32
	compressed bool
	idRaw      [][]byte
	ids        []string
	cRaw       [][]byte
	cStr       []*string
	cInt       []*int64
	lines      [][2]uint32
	cols       [][2]uint32
	toks       [][2]uint32 // (종류 | 번호<<8, 끝 줄)
}

func gdcParse(raw []byte, name string) (*gdcFile, error) {
	if len(raw) < 12 || string(raw[:4]) != "GDSC" {
		return nil, fmt.Errorf("스크립트 형식이 예상과 다릅니다: %s", name)
	}
	g := &gdcFile{ver: binary.LittleEndian.Uint32(raw[4:])}
	dsize := binary.LittleEndian.Uint32(raw[8:])
	body := raw[12:]
	if dsize != 0 {
		g.compressed = true
		var err error
		body, err = zdec.DecodeAll(raw[12:], make([]byte, 0, dsize))
		if err != nil || len(body) != int(dsize) {
			return nil, fmt.Errorf("스크립트 압축을 풀지 못했습니다: %s", name)
		}
	}
	short := fmt.Errorf("스크립트가 짧습니다: %s", name)
	if len(body) < 20 {
		return nil, short
	}
	ic := int(binary.LittleEndian.Uint32(body[0:]))
	cc := int(binary.LittleEndian.Uint32(body[4:]))
	lc := int(binary.LittleEndian.Uint32(body[8:]))
	tc := int(binary.LittleEndian.Uint32(body[16:]))
	o := 20
	for i := 0; i < ic; i++ {
		if o+4 > len(body) {
			return nil, short
		}
		n := int(binary.LittleEndian.Uint32(body[o:]))
		if o+4+4*n > len(body) {
			return nil, short
		}
		rs := make([]rune, n)
		for k := 0; k < n; k++ {
			rs[k] = rune(binary.LittleEndian.Uint32(body[o+4+4*k:]) ^ 0xb6b6b6b6)
		}
		g.idRaw = append(g.idRaw, body[o:o+4+4*n])
		g.ids = append(g.ids, string(rs))
		o += 4 + 4*n
	}
	for i := 0; i < cc; i++ {
		s := o
		v, isStr, no, err := gdcVariant(body, o)
		if err != nil {
			return nil, fmt.Errorf("%s: %v", name, err)
		}
		g.cRaw = append(g.cRaw, body[s:no])
		if isStr {
			vv := v
			g.cStr = append(g.cStr, &vv)
		} else {
			g.cStr = append(g.cStr, nil)
		}
		if iv, ok := gdcInt(body, s); ok {
			g.cInt = append(g.cInt, &iv)
		} else {
			g.cInt = append(g.cInt, nil)
		}
		o = no
	}
	if o+16*lc > len(body) {
		return nil, short
	}
	for i := 0; i < lc; i++ {
		g.lines = append(g.lines, [2]uint32{binary.LittleEndian.Uint32(body[o+8*i:]), binary.LittleEndian.Uint32(body[o+8*i+4:])})
	}
	o += 8 * lc
	for i := 0; i < lc; i++ {
		g.cols = append(g.cols, [2]uint32{binary.LittleEndian.Uint32(body[o+8*i:]), binary.LittleEndian.Uint32(body[o+8*i+4:])})
	}
	o += 8 * lc
	for k := 0; k < tc; k++ {
		if o >= len(body) {
			return nil, short
		}
		var t uint32
		if body[o]&0x80 != 0 {
			if o+4 > len(body) {
				return nil, short
			}
			t = binary.LittleEndian.Uint32(body[o:]) &^ 0x80
			o += 4
		} else {
			t = uint32(body[o])
			o++
		}
		if o+4 > len(body) {
			return nil, short
		}
		g.toks = append(g.toks, [2]uint32{t, binary.LittleEndian.Uint32(body[o:])})
		o += 4
	}
	if o != len(body) {
		return nil, fmt.Errorf("스크립트 끝이 맞지 않습니다: %s", name)
	}
	return g, nil
}

func (g *gdcFile) bytes() []byte {
	var b bytes.Buffer
	var u [4]byte
	put := func(v uint32) { binary.LittleEndian.PutUint32(u[:], v); b.Write(u[:]) }
	put(uint32(len(g.idRaw)))
	put(uint32(len(g.cRaw)))
	put(uint32(len(g.lines)))
	put(0)
	put(uint32(len(g.toks)))
	for _, r := range g.idRaw {
		b.Write(r)
	}
	for _, r := range g.cRaw {
		b.Write(r)
	}
	for _, l := range g.lines {
		put(l[0])
		put(l[1])
	}
	for _, c := range g.cols {
		put(c[0])
		put(c[1])
	}
	// Godot 4.4 는 토큰을 읽을 때 1바이트 형식이어도 4바이트를 읽어 그 위쪽 비트를 이름·상수 번호로 쓴다.
	// 그래서 1바이트 형식으로 쓰면 0번 이름·상수가 줄 번호로 잘못 읽힌다. 엔진이 만든 파일처럼 늘 4바이트 형식으로 쓴다.
	for _, t := range g.toks {
		put(t[0] | 0x80)
		put(t[1])
	}
	body := b.Bytes()
	out := make([]byte, 12)
	copy(out, "GDSC")
	binary.LittleEndian.PutUint32(out[4:], g.ver)
	if g.compressed {
		binary.LittleEndian.PutUint32(out[8:], uint32(len(body)))
		return append(out, zenc.EncodeAll(body, nil)...)
	}
	return append(out, body...)
}

func (g *gdcFile) strConst(s string) int {
	for i, v := range g.cStr {
		if v != nil && *v == s {
			return i
		}
	}
	g.cRaw = append(g.cRaw, encStr(s))
	vv := s
	g.cStr = append(g.cStr, &vv)
	g.cInt = append(g.cInt, nil)
	return len(g.cRaw) - 1
}

func (g *gdcFile) intConst(v int64) int {
	g.cRaw = append(g.cRaw, encInt(v))
	g.cStr = append(g.cStr, nil)
	vv := v
	g.cInt = append(g.cInt, &vv)
	return len(g.cRaw) - 1
}

func (g *gdcFile) ident(name string) int {
	for i, v := range g.ids {
		if v == name {
			return i
		}
	}
	rs := []rune(name)
	r := make([]byte, 4+4*len(rs))
	binary.LittleEndian.PutUint32(r, uint32(len(rs)))
	for k, c := range rs {
		binary.LittleEndian.PutUint32(r[4+4*k:], uint32(c)^0xb6b6b6b6)
	}
	g.idRaw = append(g.idRaw, r)
	g.ids = append(g.ids, name)
	return len(g.idRaw) - 1
}

const tokIdentifier, tokLiteral = 2, 3

// gdcPatch: 스크립트 하나에 번역·수정을 넣는다.
// 문자열 상수는 원래 문구의 해시(Sha)로 찾는다: 빌드가 바뀌어 상수 번호가 달라져도 같은 문구면 찾아 넣는다.
// strict(이 패치가 확인한 빌드)면 하나라도 못 찾을 때 멈추고, 아니면(모르는 새 빌드) 못 찾은 것만 건너뛰고 수를 돌려준다.
func gdcPatch(raw []byte, edits []uiEdit, hangul, name, build string, strict bool) ([]byte, int, error) {
	g, err := gdcParse(raw, name)
	if err != nil {
		return nil, 0, err
	}
	differ := func(what string, i int) error {
		return fmt.Errorf("XenoAtlas 스크립트가 예상과 다릅니다: %s %s %d\n  XenoAtlas 버전이 다르거나 이미 다른 수정이 들어간 파일입니다", name, what, i)
	}
	skipped := 0
	miss := func(err error) error {
		if strict {
			return err
		}
		skipped++
		return nil
	}
	var bySha map[string]int
	find := func(e uiEdit) int {
		if e.I >= 0 && e.I < len(g.cStr) && g.cStr[e.I] != nil && sha16(*g.cStr[e.I]) == e.Sha {
			return e.I
		}
		if bySha == nil {
			bySha = map[string]int{}
			for i, c := range g.cStr {
				if c != nil {
					bySha[sha16(*c)] = i
				}
			}
		}
		if i, ok := bySha[e.Sha]; ok {
			return i
		}
		return -1
	}
	orig := append([][2]uint32(nil), g.toks...)
	rawSha := sha256Hex(raw)
	var splices []*splice
	for _, e := range edits {
		if !e.forBuild(build, strict) {
			continue
		}
		switch {
		case e.Splice != nil:
			if rawSha != e.Splice.Script {
				if err := miss(differ("스크립트", 0)); err != nil {
					return nil, 0, err
				}
				continue
			}
			splices = append(splices, e.Splice)
			continue
		case e.Retarget != nil:
			ok := e.I >= 0 && e.I < len(g.cRaw) && g.cInt[e.I] != nil && "int:"+strconv.FormatInt(*g.cInt[e.I], 10) == e.Sha
			for _, t := range e.Retarget.Tokens {
				if !ok || t < 0 || t >= len(g.toks) || g.toks[t][0]&0x7f != tokLiteral || int(g.toks[t][0]>>8) != e.I {
					ok = false
				}
			}
			if !ok {
				if err := miss(differ("상수", e.I)); err != nil {
					return nil, 0, err
				}
				continue
			}
			to := g.intConst(e.Retarget.Int)
			for _, t := range e.Retarget.Tokens {
				g.toks[t][0] = tokLiteral | uint32(to)<<8
			}
			continue
		}
		i := find(e)
		if i < 0 {
			if err := miss(differ("상수", e.I)); err != nil {
				return nil, 0, err
			}
			continue
		}
		switch {
		case e.Set != nil:
			g.cRaw[i] = encStr(*e.Set)
			v := *e.Set
			g.cStr[i] = &v
		case e.Append == "hangul_ksx1001":
			v := *g.cStr[i] + hangul
			g.cRaw[i] = encStr(v)
			g.cStr[i] = &v
		default:
			return nil, 0, fmt.Errorf("알 수 없는 번역 항목: %s 상수 %d", name, e.I)
		}
		if bySha != nil {
			bySha = nil // 문구가 바뀌었으니 다음 찾기 때 다시 만든다
		}
	}
	if len(splices) > 0 {
		// 넣을 토큰을 먼저 모두 만든다 (원래 토큰 번호 기준)
		type job struct {
			sp   *splice
			toks [][2]uint32
		}
		var jobs []job
		for _, sp := range splices {
			if sp.At <= 0 || sp.At >= len(orig) {
				return nil, 0, differ("토큰", sp.At)
			}
			line := orig[sp.At-1][1]
			var nt [][2]uint32
			for _, st := range sp.Toks {
				if st.Like < 0 || st.Like >= len(orig) {
					return nil, 0, differ("토큰", st.Like)
				}
				t := orig[st.Like][0]
				switch {
				case st.S != nil:
					if t&0x7f != tokLiteral {
						return nil, 0, differ("토큰", st.Like)
					}
					t = tokLiteral | uint32(g.strConst(*st.S))<<8
				case st.Int != nil:
					if t&0x7f != tokLiteral {
						return nil, 0, differ("토큰", st.Like)
					}
					t = tokLiteral | uint32(g.intConst(*st.Int))<<8
				case st.ID != nil:
					if t&0x7f != tokIdentifier {
						return nil, 0, differ("토큰", st.Like)
					}
					t = tokIdentifier | uint32(g.ident(*st.ID))<<8
				}
				nt = append(nt, [2]uint32{t, line})
			}
			jobs = append(jobs, job{sp, nt})
		}
		sort.Slice(jobs, func(a, b int) bool { return jobs[a].sp.At > jobs[b].sp.At })
		for _, jb := range jobs {
			at, k := jb.sp.At, len(jb.toks)
			if jb.sp.LineCol != nil {
				// 새 줄: 다음 줄 번호부터 하나씩 민다
				var col uint32
				found := false
				for _, c := range g.cols {
					if int(c[0]) == *jb.sp.LineCol {
						col, found = c[1], true
					}
				}
				var nl uint32
				for _, l := range g.lines {
					if int(l[0]) == at {
						nl = l[1]
					}
				}
				if !found || nl == 0 {
					return nil, 0, differ("줄", at)
				}
				for i := range g.lines {
					if g.lines[i][1] >= nl {
						g.lines[i][1]++
					}
				}
				for i := range g.toks {
					if g.toks[i][1] >= nl {
						g.toks[i][1]++
					}
				}
				for i := range jb.toks {
					jb.toks[i][1] = nl
				}
				for i := range g.lines {
					if int(g.lines[i][0]) >= at {
						g.lines[i][0] += uint32(k)
					}
				}
				for i := range g.cols {
					if int(g.cols[i][0]) >= at {
						g.cols[i][0] += uint32(k)
					}
				}
				g.lines = append(g.lines, [2]uint32{uint32(at), nl})
				g.cols = append(g.cols, [2]uint32{uint32(at), col})
				sort.Slice(g.lines, func(a, b int) bool { return g.lines[a][0] < g.lines[b][0] })
				sort.Slice(g.cols, func(a, b int) bool { return g.cols[a][0] < g.cols[b][0] })
			} else {
				for i := range g.lines {
					if int(g.lines[i][0]) >= at {
						g.lines[i][0] += uint32(k)
					}
				}
				for i := range g.cols {
					if int(g.cols[i][0]) >= at {
						g.cols[i][0] += uint32(k)
					}
				}
			}
			g.toks = append(g.toks[:at], append(jb.toks, g.toks[at:]...)...)
		}
	}
	return g.bytes(), skipped, nil
}
