package main

import (
	"debug/pe"
	"encoding/binary"
	"fmt"
	"unicode/utf16"
)

// 실행기 아이콘: 설치할 때 사용자 PC의 XenoAtlas.exe 에서 아이콘을 읽어 「제노기어스 아틀라스 한국어판.exe」에 입힌다.
// (XenoAtlas 그림은 배포 파일에 넣지 않는다. 읽기는 여기서 PE 리소스를 직접 풀고, 쓰기는 윈도우 UpdateResource)

type peIcons struct {
	group     []byte            // RT_GROUP_ICON 자료(GRPICONDIR)
	groupName uint32            // 그룹 ID (이름이 없을 때)
	groupStr  string            // 그룹 이름 (이름 붙은 그룹, 예: GODOT_ICON)
	icons     map[uint16][]byte // RT_ICON ID → 그림 자료
	lang      uint16
}

const (
	rtIcon      = 3
	rtGroupIcon = 14
)

// readExeIcons: 첫 번째 아이콘 그룹과 그 그룹이 가리키는 아이콘들을 읽는다.
func readExeIcons(path string) (*peIcons, error) {
	f, err := pe.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	sec := f.Section(".rsrc")
	if sec == nil {
		return nil, fmt.Errorf(".rsrc 없음")
	}
	data, err := sec.Data()
	if err != nil {
		return nil, err
	}
	base := sec.VirtualAddress
	type ent struct {
		id    uint32
		named bool
		off   uint32
		dir   bool
	}
	readDir := func(off uint32) ([]ent, error) {
		if int(off)+16 > len(data) {
			return nil, fmt.Errorf("리소스 디렉터리 범위 밖")
		}
		n := int(binary.LittleEndian.Uint16(data[off+12:])) + int(binary.LittleEndian.Uint16(data[off+14:]))
		var out []ent
		for i := 0; i < n; i++ {
			p := off + 16 + uint32(i*8)
			if int(p)+8 > len(data) {
				return nil, fmt.Errorf("리소스 항목 범위 밖")
			}
			name := binary.LittleEndian.Uint32(data[p:])
			to := binary.LittleEndian.Uint32(data[p+4:])
			out = append(out, ent{id: name & 0x7fffffff, named: name&0x80000000 != 0, off: to & 0x7fffffff, dir: to&0x80000000 != 0})
		}
		return out, nil
	}
	leaf := func(off uint32) ([]byte, error) { // IMAGE_RESOURCE_DATA_ENTRY
		if int(off)+16 > len(data) {
			return nil, fmt.Errorf("자료 항목 범위 밖")
		}
		rva := binary.LittleEndian.Uint32(data[off:])
		size := binary.LittleEndian.Uint32(data[off+4:])
		s := rva - base
		if rva < base || int(s)+int(size) > len(data) {
			return nil, fmt.Errorf("자료 범위 밖")
		}
		return data[s : s+size], nil
	}
	// 형식 → 이름 → 언어
	first := func(e ent) (lang uint16, b []byte, err error) {
		if !e.dir {
			return 0, nil, fmt.Errorf("이름 단계가 디렉터리가 아님")
		}
		langs, err := readDir(e.off)
		if err != nil || len(langs) == 0 {
			return 0, nil, fmt.Errorf("언어 단계 없음")
		}
		b, err = leaf(langs[0].off)
		return uint16(langs[0].id), b, err
	}
	top, err := readDir(0)
	if err != nil {
		return nil, err
	}
	var icons, groups []ent
	for _, t := range top {
		if t.named || !t.dir {
			continue
		}
		switch t.id {
		case rtIcon:
			icons, err = readDir(t.off)
		case rtGroupIcon:
			groups, err = readDir(t.off)
		}
		if err != nil {
			return nil, err
		}
	}
	if len(groups) == 0 || len(icons) == 0 {
		return nil, fmt.Errorf("아이콘 없음")
	}
	g := groups[0]
	gname := ""
	if g.named {
		o := int(g.id)
		if o+2 > len(data) {
			return nil, fmt.Errorf("그룹 이름 범위 밖")
		}
		n := int(binary.LittleEndian.Uint16(data[o:]))
		if o+2+2*n > len(data) {
			return nil, fmt.Errorf("그룹 이름 범위 밖")
		}
		u := make([]uint16, n)
		for i := range u {
			u[i] = binary.LittleEndian.Uint16(data[o+2+2*i:])
		}
		gname = string(utf16.Decode(u))
	}
	lang, gb, err := first(g)
	if err != nil {
		return nil, err
	}
	if len(gb) < 6 {
		return nil, fmt.Errorf("아이콘 그룹이 짧음")
	}
	cnt := int(binary.LittleEndian.Uint16(gb[4:]))
	if len(gb) < 6+cnt*14 {
		return nil, fmt.Errorf("아이콘 그룹 크기가 맞지 않음")
	}
	byID := map[uint32]ent{}
	for _, e := range icons {
		if !e.named {
			byID[e.id] = e
		}
	}
	out := &peIcons{group: append([]byte(nil), gb...), groupName: g.id, groupStr: gname, icons: map[uint16][]byte{}, lang: lang}
	for i := 0; i < cnt; i++ {
		id := binary.LittleEndian.Uint16(gb[6+i*14+12:])
		e, ok := byID[uint32(id)]
		if !ok {
			return nil, fmt.Errorf("아이콘 %d 없음", id)
		}
		_, b, err := first(e)
		if err != nil {
			return nil, err
		}
		out.icons[id] = append([]byte(nil), b...)
	}
	return out, nil
}
