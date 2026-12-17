package main

// SUITE로 미리 그려 둔 글자 그림(2채널: 속색 비율·불투명도)을 원작 글꼴 색으로 칠해 붙이기,
// XenoAtlas 글꼴 텍스처(WebP) 읽기

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"math"
	"strings"

	"golang.org/x/image/webp"
)

type colorPair struct {
	Core [3]float64 `json:"core"`
	Ring [3]float64 `json:"ring"`
}

// 내장한 2채널 PNG를 읽는다 (R=속색 비율, A=불투명도)
func laAtlas(b []byte, name string) *image.NRGBA {
	img, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		fail("내장 글자 그림을 읽지 못했습니다(%s): %v", name, err)
	}
	if n, ok := img.(*image.NRGBA); ok {
		return n
	}
	r := img.Bounds()
	n := image.NewNRGBA(r)
	draw.Draw(n, r, img, r.Min, draw.Src)
	return n
}

// paintCell: 글자 그림 칸 si 를 dst 의 칸 di 에 속색·테두리색으로 칠해 넣는다 (칸 전체를 덮어씀)
func paintCell(dst, src *image.NRGBA, si, di, cols, cw, ch int, c colorPair) {
	paintCellAt(dst, src, si, cols, di, cols, cw, ch, c)
}

// paintCellAt: 글자 그림(한 줄 sCols 칸)의 si 칸을 dst(한 줄 dCols 칸)의 di 칸에
func paintCellAt(dst, src *image.NRGBA, si, sCols, di, dCols, cw, ch int, c colorPair) {
	sx, sy := (si%sCols)*cw, (si/sCols)*ch
	dx, dy := (di%dCols)*cw, (di/dCols)*ch
	var lut [256][3]uint8
	for f := 0; f < 256; f++ {
		for k := 0; k < 3; k++ {
			v := c.Ring[k]*(1-float64(f)/255) + c.Core[k]*float64(f)/255
			lut[f][k] = uint8(math.RoundToEven(v))
		}
	}
	rr := [3]uint8{uint8(c.Ring[0]), uint8(c.Ring[1]), uint8(c.Ring[2])}
	for y := 0; y < ch; y++ {
		so := src.PixOffset(sx, sy+y)
		do := dst.PixOffset(dx, dy+y)
		for x := 0; x < cw; x++ {
			f, a := src.Pix[so+4*x], src.Pix[so+4*x+3]
			p := dst.Pix[do+4*x : do+4*x+4]
			if a == 0 {
				p[0], p[1], p[2], p[3] = rr[0], rr[1], rr[2], 0
				continue
			}
			p[0], p[1], p[2], p[3] = lut[f][0], lut[f][1], lut[f][2], a
		}
	}
}

// Godot .ctex(GST2) 안의 무손실 WebP 그림을 꺼낸다
func ctexImage(data []byte) (*image.NRGBA, error) {
	if len(data) < 16 || string(data[:4]) != "GST2" {
		return nil, fmt.Errorf("글꼴 텍스처 형식이 예상과 다릅니다")
	}
	i := bytes.Index(data, []byte("RIFF"))
	if i < 0 || string(data[i+8:i+12]) != "WEBP" {
		return nil, fmt.Errorf("글꼴 텍스처에서 그림을 찾지 못했습니다")
	}
	size := int(binary.LittleEndian.Uint32(data[i+4:])) + 8
	img, err := webp.Decode(bytes.NewReader(data[i : i+size]))
	if err != nil {
		return nil, fmt.Errorf("글꼴 텍스처를 읽지 못했습니다: %v", err)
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

// pck 안의 가져온 텍스처(.ctex) 하나를 이름 앞부분으로 찾아 그림으로
func pckTexture(pck *pckFile, prefix string) *image.NRGBA {
	for _, k := range pck.order {
		if strings.HasPrefix(k, prefix) && strings.HasSuffix(k, ".ctex") {
			tb, err := pck.read(k)
			must(err)
			img, err := ctexImage(tb)
			must(err)
			return img
		}
	}
	fail("XenoAtlas.pck 안에서 글꼴 텍스처(%s)를 찾지 못했습니다.", prefix)
	return nil
}
