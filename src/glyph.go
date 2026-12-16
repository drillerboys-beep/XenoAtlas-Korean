package main

// 세방고딕으로 글자 칸 그리기, XenoAtlas 일본어 글꼴 텍스처(WebP) 읽기

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/draw"
	"math"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
	"golang.org/x/image/webp"
)

type renderSpec struct {
	Cell        [2]int     `json:"cell"`
	Cols        int        `json:"cols"`
	Em          int        `json:"em"`
	Base        int        `json:"base"`
	X0          int        `json:"x0"`
	Ring        float64    `json:"ring"`
	Texel       int        `json:"texel"`
	Supersample int        `json:"supersample"`
	Core        [3]float64 `json:"core"`
	RingRGB     [3]float64 `json:"ring_rgb"`
}

type colorPair struct {
	Core [3]float64 `json:"core"`
	Ring [3]float64 `json:"ring"`
}

// renderCells: 글자마다 한 칸(cellW×cellH)을 그린다. 속(core)과 테두리(ring)를 원작 글꼴처럼 두 색으로 칠한다.
// ' ' 는 빈 칸.
func renderCells(chars []rune, otf *opentype.Font, cellW, cellH, em, base, x0 int, ringTex float64, K int,
	core, ring [3]float64, cols int) (*image.NRGBA, error) {
	face, err := opentype.NewFace(otf, &opentype.FaceOptions{Size: float64(em * K), DPI: 72, Hinting: font.HintingNone})
	if err != nil {
		return nil, err
	}
	defer face.Close()
	n := len(chars)
	rows := (n + cols - 1) / cols
	out := image.NewNRGBA(image.Rect(0, 0, cols*cellW, rows*cellH))
	W, H := cellW*K, cellH*K
	r := ringTex * float64(K)
	ri := int(r)
	ws := make([]int, 2*ri+1) // 줄(dy)마다 테두리가 닿는 가로 반폭
	for dy := -ri; dy <= ri; dy++ {
		ws[dy+ri] = -1
		for dx := ri; dx >= 0; dx-- {
			if float64(dy*dy+dx*dx) <= r*r+1e-6 {
				ws[dy+ri] = dx
				break
			}
		}
	}
	mask := image.NewAlpha(image.Rect(0, 0, W, H))
	m := make([]float32, W*H)
	core01 := make([]bool, W*H)
	pre := make([]int32, H*(W+1))
	ringm := make([]float32, W*H)
	for i, ch := range chars {
		cx, cy := (i%cols)*cellW, (i/cols)*cellH
		if ch == ' ' {
			continue
		}
		for j := range mask.Pix {
			mask.Pix[j] = 0
		}
		d := font.Drawer{Dst: mask, Src: image.Opaque, Face: face, Dot: fixed.P(x0*K, base*K)}
		d.DrawString(string(ch))
		for j, v := range mask.Pix {
			m[j] = float32(v) / 255
			core01[j] = m[j] > 0.5
		}
		for y := 0; y < H; y++ {
			row := pre[y*(W+1):]
			row[0] = 0
			for x := 0; x < W; x++ {
				c := int32(0)
				if core01[y*W+x] {
					c = 1
				}
				row[x+1] = row[x] + c
			}
		}
		for y := 0; y < H; y++ {
			for x := 0; x < W; x++ {
				hit := false
				for dy := -ri; dy <= ri && !hit; dy++ {
					yy := y + dy
					w := ws[dy+ri]
					if yy < 0 || yy >= H || w < 0 {
						continue
					}
					lo, hi := x-w, x+w
					if lo < 0 {
						lo = 0
					}
					if hi > W-1 {
						hi = W - 1
					}
					row := pre[yy*(W+1):]
					if row[hi+1]-row[lo] > 0 {
						hit = true
					}
				}
				if hit {
					ringm[y*W+x] = 1
				} else {
					ringm[y*W+x] = 0
				}
			}
		}
		kk := float32(K * K)
		for py := 0; py < cellH; py++ {
			for px := 0; px < cellW; px++ {
				var cs, rs float32
				for sy := 0; sy < K; sy++ {
					base := (py*K+sy)*W + px*K
					for sx := 0; sx < K; sx++ {
						cs += m[base+sx]
						rs += ringm[base+sx]
					}
				}
				cm, rm := cs/kk, rs/kk
				a := cm
				if rm > a {
					a = rm
				}
				var f float32
				if a > 0 {
					f = cm / a
				}
				o := out.PixOffset(cx+px, cy+py)
				for c := 0; c < 3; c++ {
					v := ring[c]*float64(1-f) + core[c]*float64(f)
					out.Pix[o+c] = uint8(math.RoundToEven(v))
				}
				out.Pix[o+3] = uint8(math.RoundToEven(float64(a) * 255))
			}
		}
	}
	return out, nil
}

// Godot .ctex(GST2) 안의 무손실 WebP 그림을 꺼낸다
func ctexImage(data []byte) (*image.NRGBA, error) {
	if len(data) < 16 || string(data[:4]) != "GST2" {
		return nil, fmt.Errorf("일본어 글꼴 텍스처 형식이 예상과 다릅니다")
	}
	i := bytes.Index(data, []byte("RIFF"))
	if i < 0 || string(data[i+8:i+12]) != "WEBP" {
		return nil, fmt.Errorf("일본어 글꼴 텍스처에서 그림을 찾지 못했습니다")
	}
	size := int(binary.LittleEndian.Uint32(data[i+4:])) + 8
	img, err := webp.Decode(bytes.NewReader(data[i : i+size]))
	if err != nil {
		return nil, fmt.Errorf("일본어 글꼴 텍스처를 읽지 못했습니다: %v", err)
	}
	if n, ok := img.(*image.NRGBA); ok {
		return n, nil
	}
	b := img.Bounds()
	n := image.NewNRGBA(b)
	draw.Draw(n, b, img, b.Min, draw.Src)
	return n, nil
}

func putCell(dst *image.NRGBA, src *image.NRGBA, si, di, cols, cw, ch int) {
	sx, sy := (si%cols)*cw, (si/cols)*ch
	dx, dy := (di%cols)*cw, (di/cols)*ch
	for y := 0; y < ch; y++ {
		so := src.PixOffset(sx, sy+y)
		do := dst.PixOffset(dx, dy+y)
		copy(dst.Pix[do:do+cw*4], src.Pix[so:so+cw*4])
	}
}
