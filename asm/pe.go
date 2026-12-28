package asm

import (
	"encoding/binary"
	"sort"
	"strings"
)

const (
	peBase  = 0x140000000
	pePage  = 0x1000
	peFile  = 0x200
	peFirst = 0x1000
)

type peLib struct {
	name string
	syms []int
}

func (a *assembler) peLibs() []peLib {
	var libs []peLib
	idx := map[string]int{}
	for i, im := range a.imps {
		k := strings.ToLower(im.lib)
		j, ok := idx[k]
		if !ok {
			j = len(libs)
			idx[k] = j
			libs = append(libs, peLib{name: im.lib})
		}
		libs[j].syms = append(libs[j].syms, i)
	}
	return libs
}

// The import section starts with one 8-byte slot per extern, in declaration
// order, so `extern` names map to fixed addresses. Each library gets a
// contiguous table, which the loader wants, so slots are grouped by library.
func (a *assembler) layoutPE(n func(int) uint64) {
	va := uint64(peBase + peFirst)
	for i := 0; i < numSec; i++ {
		a.bases[i] = va
		va += alignUp(n(i), pePage)
	}
	a.impVA = va
	// Regroup imports by library with a null slot after each group.
	slot := 0
	for _, l := range a.peLibs() {
		for _, s := range l.syms {
			a.impIdx[a.imps[s].name] = slot
			slot++
		}
		slot++
	}
}

func (a *assembler) writePE(entry uint64) ([]byte, error) {
	le := binary.LittleEndian
	type sect struct {
		name  string
		va    uint64
		vsize uint64
		data  []byte
		flags uint32
	}
	var ss []sect
	add := func(name string, va, vsize uint64, data []byte, flags uint32) {
		if vsize > 0 {
			ss = append(ss, sect{name, va - peBase, vsize, data, flags})
		}
	}
	add(".text", a.bases[secText], uint64(len(a.secs[secText])), a.secs[secText], 0x60000020)
	add(".rdata", a.bases[secRodata], uint64(len(a.secs[secRodata])), a.secs[secRodata], 0x40000040)
	add(".data", a.bases[secData], uint64(len(a.secs[secData])), a.secs[secData], 0xC0000040)
	add(".bss", a.bases[secBSS], uint64(a.bss), nil, 0xC0000080)
	va := a.impVA
	var dirImport, dirIAT, dirReloc [2]uint32
	if libs := a.peLibs(); len(libs) > 0 {
		rva := uint32(a.impVA - peBase)
		slots := 0
		for _, l := range libs {
			slots += len(l.syms) + 1
		}
		iatSize := uint32(slots * 8)
		descOff := iatSize
		iltOff := descOff + uint32(len(libs)+1)*20
		strOff := iltOff + iatSize
		tab := make([]byte, iatSize)
		var desc, strs []byte
		slot := uint32(0)
		for _, l := range libs {
			desc = le.AppendUint32(desc, rva+iltOff+slot*8)
			desc = le.AppendUint32(desc, 0)
			desc = le.AppendUint32(desc, 0)
			desc = le.AppendUint32(desc, rva+strOff+uint32(len(strs)))
			desc = le.AppendUint32(desc, rva+slot*8)
			strs = append(strs, l.name...)
			strs = append(strs, 0)
			for _, s := range l.syms {
				if len(strs)%2 == 1 {
					strs = append(strs, 0)
				}
				le.PutUint64(tab[slot*8:], uint64(rva+strOff+uint32(len(strs))))
				strs = append(strs, 0, 0)
				strs = append(strs, a.imps[s].name...)
				strs = append(strs, 0)
				slot++
			}
			slot++
		}
		desc = append(desc, make([]byte, 20)...)
		b := append(append(append(append([]byte{}, tab...), desc...), tab...), strs...)
		add(".idata", a.impVA, uint64(len(b)), b, 0xC0000040)
		dirImport = [2]uint32{rva + descOff, uint32(len(desc))}
		dirIAT = [2]uint32{rva, iatSize}
		va += alignUp(uint64(len(b)), pePage)
	}
	// Windows on ARM insists on ASLR, so there is always a relocation table.
	var rel []byte
	var at []uint32
	for _, r := range a.relocs {
		at = append(at, uint32(a.bases[r.sec]-peBase)+uint32(r.off))
	}
	sort.Slice(at, func(i, j int) bool { return at[i] < at[j] })
	for i := 0; i < len(at); {
		page := at[i] &^ 0xfff
		j := i
		for j < len(at) && at[j]&^0xfff == page {
			j++
		}
		cnt := j - i
		rel = le.AppendUint32(rel, page)
		rel = le.AppendUint32(rel, uint32(8+(cnt+cnt%2)*2))
		for ; i < j; i++ {
			rel = le.AppendUint16(rel, 10<<12|uint16(at[i]&0xfff))
		}
		if cnt%2 == 1 {
			rel = le.AppendUint16(rel, 0)
		}
	}
	if len(rel) == 0 {
		rel = le.AppendUint32(rel, peFirst)
		rel = le.AppendUint32(rel, 12)
		rel = le.AppendUint32(rel, 0)
	}
	add(".reloc", va, uint64(len(rel)), rel, 0x42000040)
	dirReloc = [2]uint32{uint32(va - peBase), uint32(len(rel))}
	imageSize := alignUp(va-peBase+uint64(len(rel)), pePage)

	h := make([]byte, 64)
	h[0], h[1] = 'M', 'Z'
	h[60] = 64
	h = append(h, 'P', 'E', 0, 0)
	mach := uint16(0x8664)
	if a.opt.Target.Arch == "arm64" {
		mach = 0xAA64
	}
	h = le.AppendUint16(h, mach)
	h = le.AppendUint16(h, uint16(len(ss)))
	h = append(h, make([]byte, 12)...)
	h = le.AppendUint16(h, 112+16*8)
	h = le.AppendUint16(h, 0x22)
	hdr := uint32(alignUp(uint64(len(h)+112+128+40*len(ss)), peFile))
	h = le.AppendUint16(h, 0x20b)
	h = append(h, 1, 0)
	h = le.AppendUint32(h, uint32(alignUp(uint64(len(a.secs[secText])), peFile)))
	h = le.AppendUint32(h, 0)
	h = le.AppendUint32(h, 0)
	h = le.AppendUint32(h, uint32(entry-peBase))
	h = le.AppendUint32(h, peFirst)
	h = le.AppendUint64(h, peBase)
	h = le.AppendUint32(h, pePage)
	h = le.AppendUint32(h, peFile)
	for _, v := range []uint16{6, 0, 0, 0, 6, 0} {
		h = le.AppendUint16(h, v)
	}
	h = le.AppendUint32(h, 0)
	h = le.AppendUint32(h, uint32(imageSize))
	h = le.AppendUint32(h, hdr)
	h = le.AppendUint32(h, 0)
	sub := uint16(3)
	if a.opt.GUI {
		sub = 2
	}
	h = le.AppendUint16(h, sub)
	h = le.AppendUint16(h, 0x8160) // high-entropy ASLR, dynamic base, NX, terminal server aware
	for _, v := range []uint64{0x100000, 0x1000, 0x100000, 0x1000} {
		h = le.AppendUint64(h, v)
	}
	h = le.AppendUint32(h, 0)
	h = le.AppendUint32(h, 16)
	for i := 0; i < 16; i++ {
		var d [2]uint32
		switch i {
		case 1:
			d = dirImport
		case 5:
			d = dirReloc
		case 12:
			d = dirIAT
		}
		h = le.AppendUint32(h, d[0])
		h = le.AppendUint32(h, d[1])
	}
	off := hdr
	for _, s := range ss {
		var nm [8]byte
		copy(nm[:], s.name)
		h = append(h, nm[:]...)
		h = le.AppendUint32(h, uint32(s.vsize))
		h = le.AppendUint32(h, uint32(s.va))
		raw := uint32(alignUp(uint64(len(s.data)), peFile))
		h = le.AppendUint32(h, raw)
		if raw == 0 {
			h = le.AppendUint32(h, 0)
		} else {
			h = le.AppendUint32(h, off)
		}
		off += raw
		h = append(h, make([]byte, 12)...)
		h = le.AppendUint32(h, s.flags)
	}
	h = append(h, make([]byte, int(hdr)-len(h))...)
	for _, s := range ss {
		h = append(h, s.data...)
		h = append(h, make([]byte, int(alignUp(uint64(len(s.data)), peFile))-len(s.data))...)
	}
	return h, nil
}
