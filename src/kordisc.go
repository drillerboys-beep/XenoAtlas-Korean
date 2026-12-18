package main

// 가이드 2단계 자동화: KOR 폴더에 한글패치 1.4 적용 디스크가 없으면
// 사용자의 북미판 원본 bin 에 사용자가 받은 한글패치 xdelta(USA-KOR-CD1/2.xdelta)를 직접 적용해 만든다.
// xdelta 파일은 압축을 푼 폴더에 있어도, 받은 zip 안에 그대로 있어도 된다. 이 프로그램에는 xdelta 가 들어 있지 않다.

import (
	"archive/zip"
	"bufio"
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

type discSpec struct {
	usaMD5, korMD5   string
	usaSize, korSize int64
	fixMD5           string // 대사 속 버튼 글자를 북미판 배치로 고친 한글패치 1.4 (buttonfix.go)
}

var discSpecs = [2]discSpec{
	{"110ece1c6b0fdcd443df340fa7db30f4", "37cb975dd2ff5661cac9dfa2cc6a1b61", 718738272, 718484256, "fbfc4e16f1d0db5f7ddabf2e0e51f6ce"},
	{"f942f416066a6473226b21a1504416f3", "e1dc2089ca292cbb581c05c121b499b9", 688700880, 724263120, "9b3738f3b145e1c628d32feab079944c"},
}

func korBinName(n int) string { return fmt.Sprintf("Xenogears KOR (Disc %d).bin", n) }

// 한글패치에 든 cue 와 같은 내용
func korCue(n int) string {
	return "FILE \"" + korBinName(n) + "\" BINARY\r\n  TRACK 01 MODE2/2352\r\n    INDEX 01 00:00:00\r\n"
}

// findKorDisc: 한글패치 1.4 적용본(버튼 글자 보정판 포함)을 찾는다
func findKorDisc(dirs []string, sp discSpec) string {
	return findDisc(dirs, sp.korSize, sp.korMD5, sp.fixMD5)
}

// 폴더들에서 크기가 size 이고 MD5 가 want 중 하나인 bin 을 찾는다(크기가 맞는 것만 MD5 를 잰다)
func findDisc(dirs []string, size int64, want ...string) string {
	for _, d := range dirs {
		ents, err := os.ReadDir(d)
		if err != nil {
			continue
		}
		for _, e := range ents {
			if e.IsDir() || !strings.EqualFold(filepath.Ext(e.Name()), ".bin") {
				continue
			}
			info, err := e.Info()
			if err != nil || info.Size() != size {
				continue
			}
			p := filepath.Join(d, e.Name())
			m := md5File(p)
			for _, w := range want {
				if w != "" && m == w {
					return p
				}
			}
		}
	}
	return ""
}

// 폴더에 크기가 size 인 bin 이 있는지 (KOR 에 사용자가 직접 만든 디스크가 있으면 건드리지 않는다)
func hasBinOfSize(dir string, size int64) bool {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, e := range ents {
		if e.IsDir() || !strings.EqualFold(filepath.Ext(e.Name()), ".bin") {
			continue
		}
		if info, err := e.Info(); err == nil && info.Size() == size {
			return true
		}
	}
	return false
}

func hasAnyBin(dir string) bool {
	ents, _ := os.ReadDir(dir)
	for _, e := range ents {
		if !e.IsDir() && strings.EqualFold(filepath.Ext(e.Name()), ".bin") {
			return true
		}
	}
	return false
}

// xdelta 를 찾을 폴더: 게임 폴더·그 위 두 단계 폴더·받은 파일(Downloads) 폴더와 각각의 바로 아래 폴더(깊이 1)
func deltaDirs(game string) []string {
	var out []string
	seen := map[string]bool{}
	add := func(d string) {
		if a, err := filepath.Abs(d); err == nil && !seen[a] {
			seen[a] = true
			out = append(out, a)
		}
	}
	skip := map[string]bool{"data": true, "godot": true, "assets": true, "atlas": true, "packs": true, "_rollback": true,
		"licenses": true, "movie_subtitles": true, "orchestral": true, "xenoatlas_ko": true, "mac": true}
	bases := []string{game, filepath.Dir(game), filepath.Dir(filepath.Dir(game))}
	if home, err := os.UserHomeDir(); err == nil { // 받은 파일 폴더에 그대로 둔 한글패치 zip
		bases = append(bases, filepath.Join(home, "Downloads"))
	}
	for _, base := range bases {
		add(base)
		ents, err := os.ReadDir(base)
		if err != nil {
			continue
		}
		for _, e := range ents {
			if e.IsDir() && !skip[strings.ToLower(e.Name())] {
				add(filepath.Join(base, e.Name()))
			}
		}
	}
	return out
}

type deltaSrc struct {
	desc string                        // 사용자에게 보일 위치
	open func() (io.ReadCloser, error) // xdelta 내용을 처음부터 읽는다
}

// 디스크 번호 n 의 xdelta 후보들 (낱개 파일 먼저, 그다음 zip 안)
func findDeltas(game string, n int) []deltaSrc {
	suffix := fmt.Sprintf("kor-cd%d.xdelta", n)
	var files, zips []deltaSrc
	for _, d := range deltaDirs(game) {
		ents, err := os.ReadDir(d)
		if err != nil {
			continue
		}
		for _, e := range ents {
			if e.IsDir() {
				continue
			}
			name := strings.ToLower(e.Name())
			p := filepath.Join(d, e.Name())
			if strings.HasSuffix(name, suffix) {
				files = append(files, deltaSrc{p, func() (io.ReadCloser, error) { return os.Open(p) }})
			}
			if strings.HasSuffix(name, ".zip") {
				zr, err := zip.OpenReader(p)
				if err != nil {
					continue
				}
				for _, f := range zr.File {
					// 한글패치 zip 의 이름은 CP949 일 수 있어 끝의 영문 부분만 본다
					if strings.HasSuffix(strings.ToLower(f.Name), suffix) {
						zf := f
						zp := p
						zips = append(zips, deltaSrc{zp + " 안의 " + filepath.Base(strings.ReplaceAll(zf.Name, "\\", "/")),
							func() (io.ReadCloser, error) {
								zr2, err := zip.OpenReader(zp)
								if err != nil {
									return nil, err
								}
								for _, g := range zr2.File {
									if g.Name == zf.Name {
										rc, err := g.Open()
										if err != nil {
											zr2.Close()
											return nil, err
										}
										return struct {
											io.Reader
											io.Closer
										}{rc, closers{rc, zr2}}, nil
									}
								}
								zr2.Close()
								return nil, fmt.Errorf("zip 안에서 사라짐")
							}})
					}
				}
				zr.Close()
			}
		}
	}
	return append(files, zips...)
}

type closers []io.Closer

func (c closers) Close() error {
	for _, x := range c {
		x.Close()
	}
	return nil
}

// applyDelta: src(북미판) + xdelta → dst. MD5 가 한글패치 1.4 와 같을 때만 dst 를 남긴다.
func applyDelta(src string, d deltaSrc, dst string, sp discSpec, label string) (err error) {
	defer func() { // 손상된 패치 때문에 설치 전체가 멈추지 않게
		if r := recover(); r != nil {
			os.Remove(dst + ".part")
			err = fmt.Errorf("패치 파일을 읽는 중 오류(%v)", r)
		}
	}()
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	rc, err := d.open()
	if err != nil {
		return err
	}
	defer rc.Close()
	tmp := dst + ".part"
	out, err := os.Create(tmp)
	if err != nil {
		return err
	}
	h := md5.New()
	bw := bufio.NewWriterSize(out, 4<<20)
	last := -1
	err = vcdiffApply(in, rc, io.MultiWriter(bw, h), func(done int64) {
		p := int(done * 100 / sp.korSize)
		if p/10 != last/10 {
			last = p
			fmt.Printf("\r      %s 만드는 중... %3d%%", label, p)
		}
	})
	if err == nil {
		err = bw.Flush()
	}
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	fmt.Println()
	if err != nil {
		os.Remove(tmp)
		return err
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != sp.korMD5 {
		os.Remove(tmp)
		return fmt.Errorf("결과가 한글패치 1.4 적용본과 다릅니다(xdelta 판본이 다를 수 있음)")
	}
	os.Remove(dst)
	if err := os.Rename(tmp, dst); err != nil {
		return err
	}
	if info, err := os.Stat(dst); err == nil { // 디스크 확인에서 다시 재지 않게
		md5Cache[fmt.Sprintf("%s|%d|%d", dst, info.Size(), info.ModTime().UnixNano())] = sp.korMD5
	}
	return nil
}

// fillDiscs: Discs 폴더에 북미판 원본이 없는데 가까운 곳(게임 폴더·그 위 폴더·받은 파일 폴더)에 있으면 Discs 에 둔다.
// 같은 드라이브면 하드 링크(용량이 늘지 않음), 아니면 복사. 원본 파일은 그대로 둔다.
// 게임이 디스크를 이미 읽어 두었으면(첫 실행을 마친 PC) 하지 않는다.
func fillDiscs(game string) {
	if dd := gameDataDir(game, false); dd != "" && exists(filepath.Join(dd, "game", "disc1.json")) && exists(filepath.Join(dd, "game", "disc2.json")) {
		return
	}
	discs := filepath.Join(game, "Discs")
	dirs := append([]string{game}, deltaDirs(game)...)
	for i, sp := range discSpecs {
		n := i + 1
		if hasBinOfSize(discs, sp.usaSize) {
			continue
		}
		src := findDisc(dirs, sp.usaSize, sp.usaMD5)
		if src == "" {
			continue
		}
		name := fmt.Sprintf("Xenogears (USA) (Disc %d)", n)
		label := fmt.Sprintf("CD%d", n)
		if os.MkdirAll(discs, 0o755) != nil {
			continue
		}
		if err := copyDisc(src, filepath.Join(discs, name+".bin"), label, false); err != nil {
			fmt.Printf("      %s: 북미판을 Discs 폴더에 두지 못했습니다: %v\n", label, err)
			continue
		}
		os.WriteFile(filepath.Join(discs, name+".cue"), []byte("FILE \""+name+".bin\" BINARY\r\n  TRACK 01 MODE2/2352\r\n    INDEX 01 00:00:00\r\n"), 0o644)
		fmt.Printf("      %s: 북미판 원본을 찾아 Discs 폴더에 둠 (%s)  ✔\n", label, src)
	}
}

// makeKOR: KOR 폴더에 없는 한글패치 디스크를 만든다. 만든 디스크 수를 돌려준다.
func makeKOR(game string) (made int) {
	kor := filepath.Join(game, "KOR")
	// 북미판·한글패치 적용본을 찾을 곳: Discs·게임 폴더 먼저, 그다음 xdelta 를 찾는 곳들(위 폴더·받은 파일 폴더 등)
	discDirs := append([]string{filepath.Join(game, "Discs"), game}, deltaDirs(game)...)
	for i, sp := range discSpecs {
		n := i + 1
		if hasBinOfSize(kor, sp.korSize) || hasBinOfSize(filepath.Join(game, "KOR_mod"), sp.korSize) {
			continue // 이미 있음 (맞는지는 디스크 확인에서 알려 줌)
		}
		label := fmt.Sprintf("CD%d", n)
		dst := filepath.Join(kor, korBinName(n))
		cue := filepath.Join(kor, strings.TrimSuffix(korBinName(n), ".bin")+".cue")
		// 한글패치를 적용해 둔 디스크가 이미 다른 곳에 있으면 그것을 KOR 에 둔다(같은 드라이브면 하드 링크라 용량이 늘지 않음)
		if have := findKorDisc(discDirs, sp); have != "" {
			if err := os.MkdirAll(kor, 0o755); err == nil {
				if err := copyDisc(have, dst, label, false); err == nil && os.WriteFile(cue, []byte(korCue(n)), 0o644) == nil {
					fmt.Printf("      %s: 한글패치 적용본을 찾아 넣음 (%s) → %s  ✔\n", label, have, filepath.Join("KOR", korBinName(n)))
					made++
					continue
				}
			}
		}
		usa := findDisc(discDirs, sp.usaSize, sp.usaMD5)
		if usa == "" {
			if hasAnyBin(filepath.Join(game, "Discs")) {
				fmt.Printf("      %s: Discs 폴더의 bin 가운데 북미판 표준 덤프와 같은 %s 디스크가 없어 한글패치를 자동으로 적용하지 못했습니다.\n", label, label)
				fmt.Println("          (디스크를 다시 뜨거나, 가이드 「막힐 때」의 「한글패치를 직접 적용하고 싶음」을 따라 하세요)")
			} else {
				fmt.Printf("      %s: 북미판 원본 %s bin 파일을 찾지 못했습니다. → XenoAtlas 폴더 안 Discs 폴더에 넣고 다시 실행하세요.\n", label, label)
			}
			continue
		}
		ds := findDeltas(game, n)
		if len(ds) == 0 {
			fmt.Printf("      %s: 한글패치 파일(Xenogears.zip)을 찾지 못했습니다. → Xenogears.zip 을 XenoAtlas 폴더 안에 넣고 다시 실행하세요.\n", label)
			continue
		}
		if err := os.MkdirAll(kor, 0o755); err != nil {
			fmt.Printf("      %s: KOR 폴더를 만들지 못했습니다: %v\n", label, err)
			continue
		}
		ok := false
		for _, d := range ds {
			fmt.Printf("      %s: %s + %s\n", label, filepath.Base(usa), d.desc)
			if err := applyDelta(usa, d, dst, sp, label); err != nil {
				fmt.Printf("      %s: 적용하지 못했습니다 - %v\n", label, err)
				continue
			}
			ok = true
			break
		}
		if !ok {
			continue
		}
		if err := os.WriteFile(cue, []byte(korCue(n)), 0o644); err != nil {
			fmt.Printf("      %s: cue 를 쓰지 못했습니다: %v\n", label, err)
			continue
		}
		fmt.Printf("      %s: %s  ✔\n", label, filepath.Join("KOR", korBinName(n)))
		made++
	}
	return
}
