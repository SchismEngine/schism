package asm

import "encoding/binary"

const elfBase = 0x400000

func (a *assembler) elfPage() uint64 {
	if a.opt.Target.Arch == "arm64" {
		return 0x10000 // some ARM kernels use 64K pages
	}
	return 0x1000
}

// elfHeaders counts program headers: one per populated segment plus GNU_STACK.
func elfHeaders(n func(int) uint64) uint64 {
	c := uint64(2)
	if n(secRodata) > 0 {
		c++
	}
	if n(secData)+n(secBSS) > 0 {
		c++
	}
	return c
}

// The file is packed with no padding: each segment's address is congruent to
// its file offset, so the kernel can map the same page twice.
func (a *assembler) layoutELF(n, al func(int) uint64) {
	pg := a.elfPage()
	off := alignUp(64+56*elfHeaders(n), al(secText))
	a.bases[secText] = elfBase + off
	off += n(secText)
	end := elfBase + off
	off = alignUp(off, al(secRodata))
	a.bases[secRodata] = alignUp(end, pg) + off%pg
	if n(secRodata) > 0 {
		end = a.bases[secRodata] + n(secRodata)
	}
	off = alignUp(off+n(secRodata), al(secData))
	a.bases[secData] = alignUp(end, pg) + off%pg
	if n(secData) == 0 {
		a.bases[secData] = alignUp(end, pg) // nothing to load, so no offset to match
	}
	a.bases[secBSS] = alignUp(a.bases[secData]+n(secData), al(secBSS))
}

func (a *assembler) writeELF(entry uint64) ([]byte, error) {
	n := func(i int) uint64 {
		if i == secBSS {
			return uint64(a.bss)
		}
		return uint64(len(a.secs[i]))
	}
	pg := a.elfPage()
	le := binary.LittleEndian
	mach := uint16(62)
	if a.opt.Target.Arch == "arm64" {
		mach = 183
	}
	ph := elfHeaders(n)
	h := []byte{0x7f, 'E', 'L', 'F', 2, 1, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0}
	h = le.AppendUint16(h, 2)
	h = le.AppendUint16(h, mach)
	h = le.AppendUint32(h, 1)
	h = le.AppendUint64(h, entry)
	h = le.AppendUint64(h, 64)
	h = le.AppendUint64(h, 0)
	h = le.AppendUint32(h, 0)
	h = le.AppendUint16(h, 64)
	h = le.AppendUint16(h, 56)
	h = le.AppendUint16(h, uint16(ph))
	h = le.AppendUint16(h, 64)
	h = le.AppendUint16(h, 0)
	h = le.AppendUint16(h, 0)
	seg := func(typ, flags uint32, off, va, fsz, msz, align uint64) {
		h = le.AppendUint32(h, typ)
		h = le.AppendUint32(h, flags)
		for _, v := range []uint64{off, va, va, fsz, msz, align} {
			h = le.AppendUint64(h, v)
		}
	}
	textOff := a.bases[secText] - elfBase
	roOff := alignUp(textOff+n(secText), uint64(a.align[secRodata]))
	dOff := alignUp(roOff+n(secRodata), uint64(a.align[secData]))
	seg(1, 5, 0, elfBase, textOff+n(secText), textOff+n(secText), pg)
	if n(secRodata) > 0 {
		seg(1, 4, roOff, a.bases[secRodata], n(secRodata), n(secRodata), pg)
	}
	if n(secData) == 0 {
		dOff = 0
	}
	if n(secData)+n(secBSS) > 0 {
		seg(1, 6, dOff, a.bases[secData], n(secData), a.bases[secBSS]+n(secBSS)-a.bases[secData], pg)
	}
	seg(0x6474e551, 6, 0, 0, 0, 0, 16)
	put := func(off uint64, b []byte) {
		if len(b) == 0 {
			return
		}
		h = append(h, make([]byte, off-uint64(len(h)))...)
		h = append(h, b...)
	}
	put(textOff, a.secs[secText])
	put(roOff, a.secs[secRodata])
	put(dOff, a.secs[secData])
	return h, nil
}
