package main

// VCDIFF(RFC 3284) 디코더 — xdelta3 로 만든 패치(.xdelta)를 적용한다.
// 한글패치의 USA-KOR-CD1/2.xdelta 는 2차 압축 없이 만들어져 있어 기본 VCDIFF 만으로 풀린다.
// xdelta3 의 창별 Adler-32(VCD_ADLER32)가 있으면 창마다 검사한다.

import (
	"bufio"
	"errors"
	"fmt"
	"hash/adler32"
	"io"
)

const (
	vcdSource  = 0x01
	vcdTarget  = 0x02
	vcdAdler32 = 0x04
)

type vcInst struct {
	typ, size, mode byte // typ: 0 NOOP, 1 ADD, 2 RUN, 3 COPY
}

var vcTable [256][2]vcInst

func init() {
	// RFC 3284 5.6 기본 코드 표
	i := 0
	set := func(a, b vcInst) { vcTable[i] = [2]vcInst{a, b}; i++ }
	set(vcInst{2, 0, 0}, vcInst{})
	for s := 0; s <= 17; s++ {
		set(vcInst{1, byte(s), 0}, vcInst{})
	}
	for m := 0; m < 9; m++ {
		set(vcInst{3, 0, byte(m)}, vcInst{})
		for s := 4; s <= 18; s++ {
			set(vcInst{3, byte(s), byte(m)}, vcInst{})
		}
	}
	for m := 0; m < 6; m++ {
		for a := 1; a <= 4; a++ {
			for c := 4; c <= 6; c++ {
				set(vcInst{1, byte(a), 0}, vcInst{3, byte(c), byte(m)})
			}
		}
	}
	for m := 6; m < 9; m++ {
		for a := 1; a <= 4; a++ {
			set(vcInst{1, byte(a), 0}, vcInst{3, 4, byte(m)})
		}
	}
	for m := 0; m < 9; m++ {
		set(vcInst{3, 4, byte(m)}, vcInst{1, 1, 0})
	}
	if i != 256 {
		panic("vcdiff code table")
	}
}

type vcReader struct{ r *bufio.Reader }

func (v vcReader) byte() (byte, error) { return v.r.ReadByte() }

func (v vcReader) varint() (uint64, error) {
	var x uint64
	for n := 0; n < 10; n++ {
		c, err := v.r.ReadByte()
		if err != nil {
			return 0, err
		}
		x = x<<7 | uint64(c&0x7f)
		if c&0x80 == 0 {
			return x, nil
		}
	}
	return 0, errors.New("VCDIFF 정수가 너무 깁니다")
}

func sliceVarint(b []byte, p *int) (uint64, error) {
	var x uint64
	for n := 0; n < 10; n++ {
		if *p >= len(b) {
			return 0, errors.New("VCDIFF 구역이 짧습니다")
		}
		c := b[*p]
		*p++
		x = x<<7 | uint64(c&0x7f)
		if c&0x80 == 0 {
			return x, nil
		}
	}
	return 0, errors.New("VCDIFF 정수가 너무 깁니다")
}

// vcdiffApply: src(원본, 임의 접근)에 delta 를 적용해 dst 로 쓴다. progress(쓴 바이트) 는 nil 이어도 된다.
func vcdiffApply(src io.ReaderAt, delta io.Reader, dst io.Writer, progress func(int64)) error {
	v := vcReader{bufio.NewReaderSize(delta, 1<<20)}
	var magic [4]byte
	if _, err := io.ReadFull(v.r, magic[:]); err != nil {
		return err
	}
	if magic[0] != 0xd6 || magic[1] != 0xc3 || magic[2] != 0xc4 || magic[3] != 0 {
		return errors.New("xdelta(VCDIFF) 패치 파일이 아닙니다")
	}
	ind, err := v.byte()
	if err != nil {
		return err
	}
	if ind&1 != 0 {
		return errors.New("2차 압축을 쓴 xdelta 패치라 풀 수 없습니다")
	}
	if ind&2 != 0 {
		return errors.New("자체 코드 표를 쓴 xdelta 패치라 풀 수 없습니다")
	}
	if ind&4 != 0 {
		n, err := v.varint()
		if err != nil {
			return err
		}
		if _, err := io.CopyN(io.Discard, v.r, int64(n)); err != nil {
			return err
		}
	}
	var written int64
	var srcBuf, tgt, data, inst, addr []byte
	for {
		wi, err := v.byte()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if wi&vcdTarget != 0 {
			return errors.New("대상 창을 참조하는 xdelta 패치는 지원하지 않습니다")
		}
		var segLen, segPos uint64
		if wi&vcdSource != 0 {
			if segLen, err = v.varint(); err != nil {
				return err
			}
			if segPos, err = v.varint(); err != nil {
				return err
			}
		}
		if _, err = v.varint(); err != nil { // delta encoding 길이
			return err
		}
		tlen, err := v.varint()
		if err != nil {
			return err
		}
		di, err := v.byte()
		if err != nil {
			return err
		}
		if di != 0 {
			return errors.New("구역 압축을 쓴 xdelta 패치라 풀 수 없습니다")
		}
		dl, err := v.varint()
		if err != nil {
			return err
		}
		il, err := v.varint()
		if err != nil {
			return err
		}
		al, err := v.varint()
		if err != nil {
			return err
		}
		var sum uint32
		if wi&vcdAdler32 != 0 {
			var b [4]byte
			if _, err := io.ReadFull(v.r, b[:]); err != nil {
				return err
			}
			sum = uint32(b[0])<<24 | uint32(b[1])<<16 | uint32(b[2])<<8 | uint32(b[3])
		}
		grow := func(b []byte, n uint64) []byte {
			if uint64(cap(b)) < n {
				return make([]byte, n)
			}
			return b[:n]
		}
		// 손상된 패치가 터무니없는 크기를 요구해도 멈추지 않게 (xdelta3 의 창은 수십 MB 를 넘지 않는다)
		const vcMax = 1 << 30
		if dl > vcMax || il > vcMax || al > vcMax || tlen > vcMax || segLen > vcMax {
			return errors.New("xdelta 패치가 손상되었습니다(창 크기)")
		}
		data, inst, addr = grow(data, dl), grow(inst, il), grow(addr, al)
		for _, s := range [][]byte{data, inst, addr} {
			if _, err := io.ReadFull(v.r, s); err != nil {
				return err
			}
		}
		srcBuf = grow(srcBuf, segLen)
		if segLen > 0 {
			if _, err := src.ReadAt(srcBuf, int64(segPos)); err != nil && err != io.EOF {
				return fmt.Errorf("원본 디스크를 읽지 못했습니다: %v", err)
			}
		}
		tgt = grow(tgt, tlen)[:0]
		var near [4]uint64
		var same [3 * 256]uint64
		nextNear := 0
		dp, ip, ap := 0, 0, 0
		here := func() uint64 { return segLen + uint64(len(tgt)) }
		for ip < len(inst) {
			code := inst[ip]
			ip++
			for _, in := range vcTable[code] {
				if in.typ == 0 {
					continue
				}
				size := uint64(in.size)
				if size == 0 {
					if size, err = sliceVarint(inst, &ip); err != nil {
						return err
					}
				}
				if size > tlen-uint64(len(tgt)) {
					return errors.New("xdelta 패치가 손상되었습니다(창 넘침)")
				}
				switch in.typ {
				case 1: // ADD
					if uint64(dp)+size > uint64(len(data)) {
						return errors.New("xdelta 패치가 손상되었습니다(ADD)")
					}
					tgt = append(tgt, data[dp:dp+int(size)]...)
					dp += int(size)
				case 2: // RUN
					if dp >= len(data) {
						return errors.New("xdelta 패치가 손상되었습니다(RUN)")
					}
					c := data[dp]
					dp++
					for k := uint64(0); k < size; k++ {
						tgt = append(tgt, c)
					}
				case 3: // COPY
					var a uint64
					m := in.mode
					switch {
					case m == 0:
						a, err = sliceVarint(addr, &ap)
					case m == 1:
						var x uint64
						x, err = sliceVarint(addr, &ap)
						a = here() - x
					case m < 6:
						var x uint64
						x, err = sliceVarint(addr, &ap)
						a = near[m-2] + x
					default:
						if ap >= len(addr) {
							return errors.New("xdelta 패치가 손상되었습니다(주소)")
						}
						a = same[int(m-6)*256+int(addr[ap])]
						ap++
					}
					if err != nil {
						return err
					}
					near[nextNear] = a
					nextNear = (nextNear + 1) % 4
					same[a%(3*256)] = a
					if a >= here() {
						return errors.New("xdelta 패치가 손상되었습니다(COPY)")
					}
					switch {
					case a+size <= segLen: // 원본에서 통째로
						tgt = append(tgt, srcBuf[a:a+size]...)
					case a >= segLen && a-segLen+size <= uint64(len(tgt)): // 이미 만든 부분에서 통째로
						s := a - segLen
						tgt = append(tgt, tgt[s:s+size]...)
					default: // 겹치거나 걸치는 복사는 한 바이트씩
						for k := uint64(0); k < size; k++ {
							p := a + k
							if p < segLen {
								tgt = append(tgt, srcBuf[p])
							} else {
								tgt = append(tgt, tgt[p-segLen])
							}
						}
					}
				}
			}
		}
		if uint64(len(tgt)) != tlen {
			return errors.New("xdelta 패치가 손상되었습니다(창 길이)")
		}
		if wi&vcdAdler32 != 0 && adler32.Checksum(tgt) != sum {
			return errors.New("패치 결과가 검사값과 다릅니다(원본 디스크가 다르거나 패치 파일이 손상됨)")
		}
		if _, err := dst.Write(tgt); err != nil {
			return err
		}
		written += int64(len(tgt))
		if progress != nil {
			progress(written)
		}
	}
}
