package asm

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math/bits"
)

const (
	machBase  = 0x100000000
	machPage  = 0x4000
	machFirst = 0x1000 // room for load commands
)

func (a *assembler) layoutMachO(n func(int) uint64) {
	a.bases[secText] = machBase + machFirst
	a.bases[secRodata] = alignUp(a.bases[secText]+n(secText), 4096)
	end := a.bases[secRodata] + n(secRodata)
	a.bases[secData] = alignUp(end, machPage)
	// .data, then import slots, then .bss, all in __DATA.
	a.impVA = alignUp(a.bases[secData]+n(secData), 8)
	a.bases[secBSS] = alignUp(a.impVA+uint64(len(a.imps))*8, uint64(a.align[secBSS]))
}

func uleb(b []byte, v uint64) []byte {
	for {
		c := byte(v & 0x7f)
		v >>= 7
		if v != 0 {
			b = append(b, c|0x80)
			continue
		}
		return append(b, c)
	}
}

func (a *assembler) writeMachO(entry uint64) ([]byte, error) {
	le := binary.LittleEndian
	arm := a.opt.Target.Arch == "arm64"
	text, ro, data := a.secs[secText], a.secs[secRodata], a.secs[secData]
	textEnd := alignUp(a.bases[secRodata]+uint64(len(ro)), machPage)
	if len(ro) == 0 {
		textEnd = alignUp(a.bases[secText]+uint64(len(text)), machPage)
	}
	dataVA := a.bases[secData]
	textSize := textEnd - machBase
	if textEnd != dataVA {
		textSize = dataVA - machBase
	}
	impSize := uint64(len(a.imps)) * 8
	dataFile := uint64(0)
	if len(data) > 0 || impSize > 0 {
		dataFile = alignUp(a.impVA+impSize-dataVA, machPage)
	}
	dataMem := alignUp(a.bases[secBSS]+uint64(a.bss)-dataVA, machPage)
	hasData := dataFile > 0 || a.bss > 0
	if !hasData {
		dataMem = 0
	}
	linkVA := dataVA + dataMem
	linkOff := textSize + dataFile

	// Rebase and bind opcodes. Segment index 2 is __DATA.
	var rebase, bind []byte
	for i, r := range a.relocs {
		if i == 0 {
			rebase = append(rebase, 0x11)
		}
		rebase = append(rebase, 0x22)
		rebase = uleb(rebase, a.bases[r.sec]+uint64(r.off)-dataVA)
		rebase = append(rebase, 0x51)
	}
	if rebase != nil {
		rebase = append(rebase, 0)
	}
	libs := []string{"/usr/lib/libSystem.B.dylib"}
	ord := map[string]int{libs[0]: 1}
	for i, im := range a.imps {
		if ord[im.lib] == 0 {
			libs = append(libs, im.lib)
			ord[im.lib] = len(libs)
		}
		if i == 0 {
			bind = append(bind, 0x51)
		}
		bind = append(bind, 0x20)
		bind = uleb(bind, uint64(ord[im.lib]))
		bind = append(bind, 0x40, '_')
		bind = append(bind, im.name...)
		bind = append(bind, 0, 0x72)
		bind = uleb(bind, a.impVA+uint64(i)*8-dataVA)
		bind = append(bind, 0x90)
	}
	if bind != nil {
		bind = append(bind, 0)
	}
	pad8 := func(b []byte) []byte { return append(b, make([]byte, (8-len(b)%8)%8)...) }
	rebase, bind = pad8(rebase), pad8(bind)
	link := append(append([]byte{}, rebase...), bind...)
	strtab := []byte{' ', 0, 0, 0, 0, 0, 0, 0}
	strOff := linkOff + uint64(len(link))
	link = append(link, strtab...)
	link = append(link, make([]byte, (16-len(link)%16)%16)...)
	sigOff := linkOff + uint64(len(link))
	id := a.opt.Name
	if id == "" {
		id = "schism"
	}
	slots := (sigOff + 4095) / 4096
	const cdFixed = 88
	cdLen := uint64(cdFixed+len(id)+1) + slots*32
	sigLen := 20 + cdLen
	linkSize := sigOff + sigLen - linkOff

	var lc []byte
	ncmd := uint32(0)
	u32 := func(vs ...uint32) {
		for _, v := range vs {
			lc = le.AppendUint32(lc, v)
		}
	}
	u64 := func(vs ...uint64) {
		for _, v := range vs {
			lc = le.AppendUint64(lc, v)
		}
	}
	name := func(s string) {
		var b [16]byte
		copy(b[:], s)
		lc = append(lc, b[:]...)
	}
	type section struct {
		name, seg string
		va, size  uint64
		off       uint32
		align     int64
		flags     uint32
	}
	segment := func(nm string, va, vs, off, fs uint64, maxp, prot, flags uint32, sects []section) {
		ncmd++
		u32(0x19, uint32(72+80*len(sects)))
		name(nm)
		u64(va, vs, off, fs)
		u32(maxp, prot, uint32(len(sects)), flags)
		for _, s := range sects {
			name(s.name)
			name(s.seg)
			u64(s.va, s.size)
			u32(s.off, uint32(bits.TrailingZeros64(uint64(s.align))), 0, 0, s.flags, 0, 0, 0)
		}
	}
	str := func(cmd uint32, fixed []uint32, s string) {
		ncmd++
		hdr := 8 + 4*len(fixed)
		total := int(alignUp(uint64(hdr+len(s)+1), 8))
		u32(cmd, uint32(total))
		u32(fixed...)
		lc = append(lc, s...)
		lc = append(lc, make([]byte, total-hdr-len(s))...)
	}
	segment("__PAGEZERO", 0, machBase, 0, 0, 0, 0, 0, nil)
	ts := []section{{"__text", "__TEXT", a.bases[secText], uint64(len(text)), machFirst, a.align[secText], 0x80000400}}
	if len(ro) > 0 {
		ts = append(ts, section{"__const", "__TEXT", a.bases[secRodata], uint64(len(ro)), uint32(a.bases[secRodata] - machBase), a.align[secRodata], 0})
	}
	segment("__TEXT", machBase, textSize, 0, textSize, 5, 5, 0, ts)
	if hasData {
		var ds []section
		if len(data) > 0 {
			ds = append(ds, section{"__data", "__DATA", dataVA, uint64(len(data)), uint32(textSize), a.align[secData], 0})
		}
		if impSize > 0 {
			ds = append(ds, section{"__got", "__DATA", a.impVA, impSize, uint32(textSize + a.impVA - dataVA), 8, 0})
		}
		if a.bss > 0 {
			ds = append(ds, section{"__bss", "__DATA", a.bases[secBSS], uint64(a.bss), 0, a.align[secBSS], 1})
		}
		segment("__DATA", dataVA, dataMem, textSize, dataFile, 3, 3, 0, ds)
	}
	segment("__LINKEDIT", linkVA, alignUp(linkSize, machPage), linkOff, linkSize, 1, 1, 0, nil)
	dyld := func(off uint64, b []byte) (uint32, uint32) {
		if len(b) == 0 {
			return 0, 0
		}
		return uint32(off), uint32(len(b))
	}
	ro1, rs1 := dyld(linkOff, rebase)
	bo1, bs1 := dyld(linkOff+uint64(len(rebase)), bind)
	ncmd++
	u32(0x80000022, 48, ro1, rs1, bo1, bs1, 0, 0, 0, 0, 0, 0)
	ncmd++
	u32(2, 24, 0, 0, uint32(strOff), uint32(len(strtab)))
	ncmd++
	u32(0xb, 80)
	lc = append(lc, make([]byte, 72)...)
	str(0xe, []uint32{12}, "/usr/lib/dyld")
	ncmd++
	u32(0x1b, 24)
	sum := sha256.New()
	for _, s := range a.secs {
		sum.Write(s)
	}
	uuid := sum.Sum(nil)[:16]
	uuid[6] = uuid[6]&0x0f | 0x50
	uuid[8] = uuid[8]&0x3f | 0x80
	lc = append(lc, uuid...)
	ncmd++
	u32(0x32, 24, 1, 11<<16, 11<<16, 0)
	ncmd++
	u32(0x80000028, 24)
	u64(entry-machBase, 0)
	for _, l := range libs {
		str(0xc, []uint32{24, 2, 0x10000, 0x10000}, l)
	}
	ncmd++
	u32(0x1d, 16, uint32(sigOff), uint32(sigLen))
	if 32+len(lc) > machFirst {
		return nil, fmt.Errorf("too many libraries: the Mach-O header is full")
	}

	cpu, sub := uint32(0x01000007), uint32(3)
	if arm {
		cpu, sub = 0x0100000c, 0
	}
	out := []byte{}
	for _, v := range []uint32{0xfeedfacf, cpu, sub, 2, ncmd, uint32(len(lc)), 0x200085, 0} {
		out = le.AppendUint32(out, v)
	}
	out = append(out, lc...)
	put := func(off uint64, b []byte) {
		if len(b) == 0 {
			return
		}
		out = append(out, make([]byte, off-uint64(len(out)))...)
		out = append(out, b...)
	}
	put(machFirst, text)
	put(a.bases[secRodata]-machBase, ro)
	put(textSize, data)
	out = append(out, make([]byte, linkOff-uint64(len(out)))...)
	out = append(out, link...)

	// Ad-hoc code signature: Apple silicon refuses to run anything without one.
	be := binary.BigEndian
	sig := []byte{}
	w := func(vs ...uint32) {
		for _, v := range vs {
			sig = be.AppendUint32(sig, v)
		}
	}
	w(0xfade0cc0, uint32(sigLen), 1, 0, 20)
	w(0xfade0c02, uint32(cdLen), 0x20400, 0x20002, uint32(cdFixed+len(id)+1), cdFixed, 0, uint32(slots), uint32(sigOff))
	sig = append(sig, 32, 2, 0, 12)
	w(0, 0, 0, 0)
	sig = be.AppendUint64(sig, 0)
	sig = be.AppendUint64(sig, 0)
	sig = be.AppendUint64(sig, textSize)
	sig = be.AppendUint64(sig, 1)
	sig = append(sig, id...)
	sig = append(sig, 0)
	for i := uint64(0); i < sigOff; i += 4096 {
		h := sha256.Sum256(out[i:min(i+4096, sigOff)])
		sig = append(sig, h[:]...)
	}
	return append(out, sig...), nil
}
