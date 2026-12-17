package main

// 패드 버튼 아이콘: XenoAtlas는 엑스박스 패드의 보기(View)·메뉴(Menu) 버튼을 영문 약자 「VW」「MN」으로
// 그려 알아보기 어렵다. 같은 모양의 알(ST 칸)을 바탕으로 실제 버튼 모양(겹친 네모, 가로줄 셋)을 그린다.

import (
	_ "embed"
	"image"
	"math"
	"path/filepath"
	"strings"
)

const capST, capVW, capMN = 86, 87, 88

//go:embed data/caps_ps_x8_la.png
var capsPSx8 []byte

//go:embed data/caps_ps_x4_la.png
var capsPSx4 []byte

// PS 기호 캡(ps_circle·ps_square·ps_triangle·ps_cross): 대사 글꼴의 도트를 키운 모양 대신 매끈한 선으로 미리 그린 칸
var capsPSCells = []int{95, 96, 97, 98}

// 알의 흰 테두리 안쪽(글자 자리)을 찾는다
func capInner(img *image.NRGBA, x0, y0, cw, ch int) []bool {
	white := make([]bool, cw*ch)
	for y := 0; y < ch; y++ {
		for x := 0; x < cw; x++ {
			o := img.PixOffset(x0+x, y0+y)
			p := img.Pix[o : o+4]
			white[y*cw+x] = p[0] > 170 && p[1] > 170 && p[3] > 128
		}
	}
	// 가장 큰 흰 덩어리 = 테두리
	lab := make([]int, cw*ch)
	best, bestN, next := 0, 0, 1
	for i := range white {
		if !white[i] || lab[i] != 0 {
			continue
		}
		n := 0
		st := []int{i}
		lab[i] = next
		for len(st) > 0 {
			j := st[len(st)-1]
			st = st[:len(st)-1]
			n++
			x, y := j%cw, j/cw
			for dy := -1; dy <= 1; dy++ {
				for dx := -1; dx <= 1; dx++ {
					nx, ny := x+dx, y+dy
					if nx < 0 || ny < 0 || nx >= cw || ny >= ch {
						continue
					}
					k := ny*cw + nx
					if white[k] && lab[k] == 0 {
						lab[k] = next
						st = append(st, k)
					}
				}
			}
		}
		if n > bestN {
			best, bestN = next, n
		}
		next++
	}
	ring := make([]bool, cw*ch)
	for i := range lab {
		ring[i] = lab[i] == best
	}
	// 칸 가장자리에서 테두리를 넘지 않고 닿는 곳 = 바깥, 나머지 = 안쪽
	out := make([]bool, cw*ch)
	var st []int
	for x := 0; x < cw; x++ {
		st = append(st, x, (ch-1)*cw+x)
	}
	for y := 0; y < ch; y++ {
		st = append(st, y*cw, y*cw+cw-1)
	}
	for len(st) > 0 {
		j := st[len(st)-1]
		st = st[:len(st)-1]
		if ring[j] || out[j] {
			continue
		}
		out[j] = true
		x, y := j%cw, j/cw
		if x > 0 {
			st = append(st, j-1)
		}
		if x < cw-1 {
			st = append(st, j+1)
		}
		if y > 0 {
			st = append(st, j-cw)
		}
		if y < ch-1 {
			st = append(st, j+cw)
		}
	}
	inner := make([]bool, cw*ch)
	for i := range inner {
		inner[i] = !ring[i] && !out[i]
	}
	// 글자 가장자리 번짐까지 덮도록 한 칸 넓힌다(테두리는 빼고)
	grow := make([]bool, cw*ch)
	for y := 0; y < ch; y++ {
		for x := 0; x < cw; x++ {
			if ring[y*cw+x] {
				continue
			}
			for dy := -1; dy <= 1 && !grow[y*cw+x]; dy++ {
				for dx := -1; dx <= 1; dx++ {
					nx, ny := x+dx, y+dy
					if nx >= 0 && ny >= 0 && nx < cw && ny < ch && inner[ny*cw+nx] {
						grow[y*cw+x] = true
						break
					}
				}
			}
		}
	}
	return grow
}

// 둥근 네모까지의 부호 거리(안쪽 음수)
func sdRoundRect(px, py, cx, cy, hw, hh, r float64) float64 {
	qx := math.Abs(px-cx) - (hw - r)
	qy := math.Abs(py-cy) - (hh - r)
	ox, oy := math.Max(qx, 0), math.Max(qy, 0)
	return math.Hypot(ox, oy) + math.Min(math.Max(qx, qy), 0) - r
}

// 한 점에서 아이콘이 흰색인지 (u: 128칸 기준 배율)
func capSymbol(kind string, px, py, cx, cy, u float64) bool {
	switch kind {
	case "view":
		hw, hh, off, r, lw := 18*u, 13.5*u, 10*u, 5*u, 6*u
		bx, by := cx-off/2, cy-off/2
		fx, fy := cx+off/2, cy+off/2
		front := sdRoundRect(px, py, fx, fy, hw, hh, r)
		if math.Abs(front+lw/2) <= lw/2 {
			return true
		}
		if front < 0 {
			return false // 앞 네모가 뒤 네모를 가린다
		}
		back := sdRoundRect(px, py, bx, by, hw, hh, r)
		return math.Abs(back+lw/2) <= lw/2
	case "menu":
		half, lw, gap := 19*u, 7*u, 12*u
		for k := -1; k <= 1; k++ {
			if sdRoundRect(px, py, cx, cy+float64(k)*gap, half, lw/2, lw/2) <= 0 {
				return true
			}
		}
	}
	return false
}

// redrawPadCaps: prompt_caps 그림(32칸 줄)에서 보기·메뉴 버튼 칸을 다시 그린다.
func redrawPadCaps(img *image.NRGBA, cw, ch int) {
	const cols = 32
	sx, sy := (capST%cols)*cw, (capST/cols)*ch
	inner := capInner(img, sx, sy, cw, ch)
	// 안쪽 보라색: 안쪽 영역 중 가장 어두운 쪽의 대표값
	var pr, pg, pb, n float64
	minx, maxx, miny, maxy := cw, -1, ch, -1
	for y := 0; y < ch; y++ {
		for x := 0; x < cw; x++ {
			if !inner[y*cw+x] {
				continue
			}
			if x < minx {
				minx = x
			}
			if x > maxx {
				maxx = x
			}
			if y < miny {
				miny = y
			}
			if y > maxy {
				maxy = y
			}
			o := img.PixOffset(sx+x, sy+y)
			if img.Pix[o] < 120 {
				pr += float64(img.Pix[o])
				pg += float64(img.Pix[o+1])
				pb += float64(img.Pix[o+2])
				n++
			}
		}
	}
	if n == 0 || maxx < 0 {
		return
	}
	pr, pg, pb = pr/n, pg/n, pb/n
	cx, cy := float64(minx+maxx+1)/2, float64(miny+maxy+1)/2
	u := float64(cw) / 128
	const S = 8
	for _, c := range []struct {
		idx  int
		kind string
	}{{capVW, "view"}, {capMN, "menu"}} {
		dx, dy := (c.idx%cols)*cw, (c.idx/cols)*ch
		for y := 0; y < ch; y++ {
			so := img.PixOffset(sx, sy+y)
			do := img.PixOffset(dx, dy+y)
			copy(img.Pix[do:do+cw*4], img.Pix[so:so+cw*4])
		}
		for y := 0; y < ch; y++ {
			for x := 0; x < cw; x++ {
				if !inner[y*cw+x] {
					continue
				}
				cov := 0
				for j := 0; j < S; j++ {
					for i := 0; i < S; i++ {
						if capSymbol(c.kind, float64(x)+(float64(i)+0.5)/S, float64(y)+(float64(j)+0.5)/S, cx, cy, u) {
							cov++
						}
					}
				}
				f := float64(cov) / (S * S)
				o := img.PixOffset(dx+x, dy+y)
				img.Pix[o] = uint8(math.Round(pr*(1-f) + 238*f))
				img.Pix[o+1] = uint8(math.Round(pg*(1-f) + 238*f))
				img.Pix[o+2] = uint8(math.Round(pb*(1-f) + 238*f))
				img.Pix[o+3] = 255
			}
		}
	}
}

// installPadCaps: pck 안의 버튼 아이콘 그림을 꺼내 고친 뒤 hd_text 폴더에 둔다(게임은 그 폴더를 먼저 읽는다).
func installPadCaps(game string, pck *pckFile) []string {
	var written []string
	for _, v := range []struct {
		tag    string
		cw, ch int
	}{{"x8", 128, 104}, {"x4", 64, 52}} {
		prefix := ".godot/imported/prompt_caps_" + v.tag + ".png-"
		for _, k := range pck.order {
			if !strings.HasPrefix(k, prefix) || !strings.HasSuffix(k, ".ctex") {
				continue
			}
			tb, err := pck.read(k)
			if err != nil {
				break
			}
			img, err := ctexImage(tb)
			if err != nil || img.Bounds().Dx() != 32*v.cw {
				break
			}
			redrawPadCaps(img, v.cw, v.ch)
			src := capsPSx8
			if v.tag == "x4" {
				src = capsPSx4
			}
			at := laAtlas(src, "caps_ps_"+v.tag)
			for k, c := range capsPSCells {
				paintCellAt(img, at, k, len(capsPSCells), c, 32, v.cw, v.ch, colorPair{Core: [3]float64{238, 238, 238}, Ring: [3]float64{49, 32, 131}})
			}
			// 엔진이 이 이름으로 읽으므로, 보관 폴더에 두고 실행하는 동안만 제자리에 놓는다(launch.go)
			rel := koStore + "/prompt_caps_" + v.tag + ".png"
			savePNG(filepath.Join(game, filepath.FromSlash(rel)), img)
			written = append(written, rel)
			break
		}
	}
	return written
}
