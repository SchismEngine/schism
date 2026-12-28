package asm

import (
	"encoding/binary"
	"fmt"
	"strconv"
	"strings"
)

type xreg struct {
	class byte // 'g' general, 'h' high byte, 'x' xmm, 's' segment
	size  int
	num   int
}

var x64Regs = map[string]xreg{}

var x64Nops = [][]byte{{}, {0x90}, {0x66, 0x90}, {0x0f, 0x1f, 0}, {0x0f, 0x1f, 0x40, 0}, {0x0f, 0x1f, 0x44, 0, 0},
	{0x66, 0x0f, 0x1f, 0x44, 0, 0}, {0x0f, 0x1f, 0x80, 0, 0, 0, 0}, {0x0f, 0x1f, 0x84, 0, 0, 0, 0, 0},
	{0x66, 0x0f, 0x1f, 0x84, 0, 0, 0, 0, 0}}

type xop struct {
	kind  byte // 'r' register, 'm' memory, 'i' immediate
	reg   xreg
	size  int // bytes; 0 = unknown
	imm   Value
	base  int // -1 none, 16 rip
	index int
	scale int
	seg   int // segment prefix byte or 0
	short bool
}

func init() {
	for i, n := range []string{"ax", "cx", "dx", "bx", "sp", "bp", "si", "di"} {
		x64Regs["r"+n] = xreg{'g', 8, i}
		x64Regs["e"+n] = xreg{'g', 4, i}
		x64Regs[n] = xreg{'g', 2, i}
	}
	for i, n := range []string{"al", "cl", "dl", "bl", "spl", "bpl", "sil", "dil"} {
		x64Regs[n] = xreg{'g', 1, i}
	}
	for i, n := range []string{"ah", "ch", "dh", "bh"} {
		x64Regs[n] = xreg{'h', 1, i + 4}
	}
	for i := 8; i < 16; i++ {
		n := "r" + strconv.Itoa(i)
		x64Regs[n] = xreg{'g', 8, i}
		x64Regs[n+"d"] = xreg{'g', 4, i}
		x64Regs[n+"w"] = xreg{'g', 2, i}
		x64Regs[n+"b"] = xreg{'g', 1, i}
	}
	for i := 0; i < 16; i++ {
		x64Regs["xmm"+strconv.Itoa(i)] = xreg{'x', 16, i}
	}
	x64Regs["fs"] = xreg{'s', 2, 4}
	x64Regs["gs"] = xreg{'s', 2, 5}
	x64Regs["rip"] = xreg{'p', 8, 0}
	buildX64()
}

var xsizes = map[string]int{"byte": 1, "word": 2, "dword": 4, "qword": 8, "oword": 16, "xmmword": 16}

func (a *assembler) xoperand(ts []token) (xop, error) {
	o := xop{base: -1, index: -1}
	for len(ts) > 0 && ts[0].k == tIdent {
		w := strings.ToLower(ts[0].s)
		if n, ok := xsizes[w]; ok && len(ts) > 1 {
			o.size = n
		} else if w == "short" && len(ts) > 1 {
			o.short = true
		} else if !((w == "ptr" || w == "near" || w == "rel") && len(ts) > 1) {
			break
		}
		ts = ts[1:]
	}
	if len(ts) == 0 {
		return o, fmt.Errorf("missing operand")
	}
	if ts[0].k == tIdent {
		if r, ok := x64Regs[strings.ToLower(ts[0].s)]; ok {
			if r.class == 's' && len(ts) > 2 && ts[1].s == ":" && ts[2].s == "[" {
				m, err := a.xmem(ts[2:], o)
				m.seg = 0x60 + r.num
				return m, err
			}
			if len(ts) > 1 {
				return o, fmt.Errorf("unexpected %s after register %s", ts[1], ts[0].s)
			}
			o.kind, o.reg, o.size = 'r', r, r.size
			return o, nil
		}
	}
	if ts[0].k == tPunct && ts[0].s == "[" {
		return a.xmem(ts, o)
	}
	v, err := a.eval(ts)
	o.kind, o.imm = 'i', v
	return o, err
}

func (a *assembler) xmem(ts []token, o xop) (xop, error) {
	o.kind = 'm'
	if ts[len(ts)-1].k != tPunct || ts[len(ts)-1].s != "]" {
		return o, fmt.Errorf("missing ]")
	}
	ts = ts[1 : len(ts)-1]
	if len(ts) > 0 && ts[0].k == tIdent && strings.EqualFold(ts[0].s, "rel") {
		ts = ts[1:]
	}
	if len(ts) > 2 && ts[0].k == tIdent && ts[1].s == ":" {
		r, ok := x64Regs[strings.ToLower(ts[0].s)]
		if !ok || r.class != 's' {
			return o, fmt.Errorf("%s is not a usable segment register", ts[0].s)
		}
		o.seg = 0x60 + r.num
		ts = ts[2:]
	}
	if len(ts) == 0 {
		return o, fmt.Errorf("empty address")
	}
	var rest []token
	start, depth := 0, 0
	sign := token{k: tPunct, s: "+"}
	type rterm struct {
		r     xreg
		scale int
	}
	var regs []rterm
	flush := func(end int) error {
		term := ts[start:end]
		ri := -1
		for i, t := range term {
			if t.k == tIdent {
				if _, ok := x64Regs[strings.ToLower(t.s)]; ok {
					ri = i
				}
			}
		}
		if ri < 0 {
			rest = append(append(rest, sign), term...)
			return nil
		}
		if sign.s == "-" {
			return fmt.Errorf("a register cannot be subtracted in an address")
		}
		r := x64Regs[strings.ToLower(term[ri].s)]
		sc := 1
		if len(term) > 1 {
			var ex []token
			switch {
			case ri == 0 && term[1].s == "*":
				ex = term[2:]
			case ri == len(term)-1 && term[ri-1].s == "*":
				ex = term[:ri-1]
			default:
				return fmt.Errorf("an index register is written reg*scale")
			}
			v, err := a.evalNum(ex)
			if err != nil {
				return err
			}
			if v != 1 && v != 2 && v != 4 && v != 8 {
				return fmt.Errorf("scale must be 1, 2, 4 or 8, not %d", v)
			}
			sc = int(v)
		}
		if r.class != 'p' && (r.class != 'g' || r.size != 8) {
			return fmt.Errorf("addresses need 64-bit registers, not %s", term[ri].s)
		}
		regs = append(regs, rterm{r, sc})
		return nil
	}
	for i, t := range ts {
		if t.k != tPunct {
			continue
		}
		switch t.s {
		case "(":
			depth++
		case ")":
			depth--
		case "+", "-":
			if depth > 0 || i > start && ts[i-1].k == tPunct && ts[i-1].s != ")" && ts[i-1].s != "$" && ts[i-1].s != "$$" {
				continue
			}
			if i > start {
				if err := flush(i); err != nil {
					return o, err
				}
			}
			sign, start = t, i+1
		}
	}
	if start >= len(ts) {
		return o, fmt.Errorf("the address ends with an operator")
	}
	if err := flush(len(ts)); err != nil {
		return o, err
	}
	for _, r := range regs {
		if r.r.class == 'p' {
			if len(regs) > 1 {
				return o, fmt.Errorf("rip cannot be combined with other registers")
			}
			o.base = 16
			continue
		}
		if r.scale == 1 && o.base < 0 {
			o.base = r.r.num
		} else if o.index < 0 {
			o.index, o.scale = r.r.num, r.scale
		} else if r.scale == 1 && o.scale == 1 && o.base < 0 {
			o.base = r.r.num
		} else {
			return o, fmt.Errorf("an address has at most one base and one index register")
		}
	}
	if o.index == 4 {
		if o.scale != 1 || o.base == 4 {
			return o, fmt.Errorf("rsp cannot be an index register")
		}
		o.base, o.index = o.index, o.base
	}
	if len(rest) > 0 {
		v, err := a.eval(rest)
		if err != nil {
			return o, err
		}
		o.imm = v
	}
	if o.imm.Rel == 1 && !o.imm.Undef && (o.base >= 0 && o.base != 16 || o.index >= 0) && !a.abs32ok(o.imm.V) {
		return o, fmt.Errorf("a label plus a register does not fit in an instruction on %s; use `lea reg, [label]` first", a.opt.Target.OS)
	}
	return o, nil
}

type xtmpl struct {
	ops    []string
	prefix []byte
	opc    []byte
	w      bool
	o16    bool
	modrm  int // -1 none, 0-7 /digit, 8 /r
	plusr  bool
	imm    string // ib iw id iq cb cd
	text   string
}

func patSize(p string) int {
	p = strings.TrimSuffix(p, "!")
	switch p {
	case "al", "cl":
		return 1
	case "ax", "dx":
		return 2
	case "eax":
		return 4
	case "rax":
		return 8
	case "xmm":
		return 16
	}
	if i := strings.IndexByte(p, '/'); i >= 0 {
		p = p[i+1:]
	}
	n, _ := strconv.Atoi(strings.TrimLeft(p, "rmi"))
	return n / 8
}

func signExt(v int64, n int) int64 {
	s := uint(64 - n*8)
	return v << s >> s
}

// match reports whether operand o can be encoded as pattern p.
func (a *assembler) xmatch(o *xop, p string, opsize int) bool {
	switch p {
	case "al", "ax", "eax", "rax":
		return o.kind == 'r' && o.reg.class == 'g' && o.reg.num == 0 && o.size == patSize(p)
	case "cl":
		return o.kind == 'r' && o.reg.class == 'g' && o.reg.num == 1 && o.size == 1
	case "dx":
		return o.kind == 'r' && o.reg.class == 'g' && o.reg.num == 2 && o.size == 2
	case "fs", "gs":
		return o.kind == 'r' && o.reg.class == 's' && o.reg.num == map[string]int{"fs": 4, "gs": 5}[p]
	case "xmm":
		return o.kind == 'r' && o.reg.class == 'x'
	case "m":
		return o.kind == 'm'
	case "1":
		return o.kind == 'i' && o.imm == Value{V: 1}
	case "imm8", "imm16", "imm32":
		if o.kind != 'i' || o.imm.Rel != 0 && !(p == "imm32" && a.abs32ok(o.imm.V)) {
			return false
		}
		return fits(o.imm.V, patSize("i"+p[3:])) && (o.size == 0 || o.size == patSize("i"+p[3:]))
	case "imm8s":
		if opsize == 0 {
			opsize = 8
		}
		if o.kind != 'i' || o.imm.Rel != 0 || o.size > 1 || !fits(o.imm.V, opsize) {
			return false
		}
		v := signExt(o.imm.V, opsize)
		return v >= -128 && v <= 127
	case "imm32s":
		return o.kind == 'i' && (o.imm.Rel == 0 || a.abs32ok(o.imm.V)) && o.imm.V == int64(int32(o.imm.V))
	case "imm32z":
		return o.kind == 'i' && o.imm.Rel == 0 && o.imm.V >= 0 && o.imm.V < 1<<32
	case "imm64":
		return o.kind == 'i'
	case "rel8":
		return o.kind == 'i'
	case "rel32":
		return o.kind == 'i' && !o.short
	}
	need := strings.HasSuffix(p, "!")
	n := patSize(p)
	p = strings.TrimSuffix(p, "!")
	if o.kind == 'r' {
		if o.reg.class == 'x' {
			return strings.HasPrefix(p, "xmm")
		}
		return p[0] == 'r' && o.reg.class != 's' && o.reg.class != 'p' && o.size == n
	}
	if o.kind == 'm' {
		return (strings.Contains(p, "m") && !strings.HasPrefix(p, "xmm") || strings.Contains(p, "/m")) && (o.size == n || o.size == 0 && !need)
	}
	return false
}

func (a *assembler) x64(s *stmt) ([]byte, error) {
	mn, args := s.op, s.args
	var pre []byte
	for {
		p := map[string]byte{"lock": 0xf0, "rep": 0xf3, "repe": 0xf3, "repz": 0xf3, "repne": 0xf2, "repnz": 0xf2}[mn]
		if p == 0 {
			break
		}
		pre = append(pre, p)
		if len(args) == 0 || args[0].k != tIdent {
			return nil, fmt.Errorf("%s needs an instruction after it", mn)
		}
		mn, args = strings.ToLower(args[0].s), args[1:]
	}
	tm, ok := x64Table[mn]
	if !ok {
		return nil, fmt.Errorf("unknown instruction %q", mn)
	}
	var ops []xop
	for _, p := range splitComma(args) {
		o, err := a.xoperand(p)
		if err != nil {
			return nil, err
		}
		ops = append(ops, o)
	}
	var first, best []byte
	var firstErr error
	memSize := 0
	arity := false
	for _, t := range tm {
		if len(t.ops) != len(ops) {
			continue
		}
		arity = true
		good, ms := true, 0
		for i, p := range t.ops {
			if !a.xmatch(&ops[i], p, patSize(t.ops[0])) {
				good = false
				break
			}
			if ops[i].kind == 'm' && ops[i].size == 0 {
				ms = patSize(p)
			}
		}
		if !good {
			continue
		}
		b, err := a.xencode(t, ops, pre)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		if ms > 0 {
			if memSize > 0 && memSize != ms {
				return nil, fmt.Errorf("operand size is ambiguous; write byte, word, dword or qword before the [address]")
			}
			memSize = ms
		}
		if first == nil {
			first = b
		}
		if best == nil && len(b) >= s.lastLen {
			best = b
		}
	}
	if best != nil {
		return best, nil
	}
	if first != nil {
		return first, nil
	}
	if firstErr != nil {
		return nil, firstErr
	}
	if !arity {
		return nil, fmt.Errorf("%s does not take %d operand(s)", mn, len(ops))
	}
	return nil, fmt.Errorf("%s cannot take these operands (%s)", mn, describeX(ops))
}

func describeX(ops []xop) string {
	var s []string
	for _, o := range ops {
		switch o.kind {
		case 'r':
			s = append(s, map[byte]string{'g': fmt.Sprintf("%d-bit register", o.size*8), 'h': "high-byte register", 'x': "xmm register", 's': "segment register", 'p': "rip"}[o.reg.class])
		case 'm':
			if o.size > 0 {
				s = append(s, fmt.Sprintf("%d-bit memory", o.size*8))
			} else {
				s = append(s, "memory")
			}
		case 'i':
			if o.imm.Rel == 1 {
				s = append(s, "address")
			} else {
				s = append(s, fmt.Sprintf("constant %d", o.imm.V))
			}
		}
	}
	return strings.Join(s, ", ")
}

func (a *assembler) xencode(t *xtmpl, ops []xop, pre []byte) ([]byte, error) {
	var rm, reg, imm *xop
	for i := range ops {
		o, p := &ops[i], t.ops[i]
		switch {
		case o.kind == 'i':
			if p != "1" {
				imm = o
			}
		case strings.Contains(p, "m") && p != "xmm" || o.kind == 'm':
			rm = o
		case p == "al" || p == "ax" || p == "eax" || p == "rax" || p == "cl" || p == "dx" || p == "fs" || p == "gs":
		default:
			if reg == nil {
				reg = o
			} else {
				rm = o // two plain registers: the second is r/m
			}
		}
	}
	if t.modrm < 8 && t.modrm >= 0 && rm == nil {
		rm, reg = reg, nil
	}
	rex, needRex, high := 0, false, false
	if t.w {
		rex |= 8
	}
	for i := range ops {
		if o := &ops[i]; o.kind == 'r' {
			if o.reg.class == 'h' {
				high = true
			} else if o.reg.class == 'g' && o.size == 1 && o.reg.num >= 4 {
				needRex = true
			}
		}
	}
	out := append([]byte{}, pre...)
	if rm != nil && rm.kind == 'm' && rm.seg != 0 {
		out = append(out, byte(rm.seg))
	}
	if t.o16 {
		out = append(out, 0x66)
	}
	out = append(out, t.prefix...)
	var tail []byte
	ripAt := -1
	opc := append([]byte{}, t.opc...)
	if t.plusr {
		opc[len(opc)-1] += byte(reg.reg.num & 7)
		rex |= reg.reg.num >> 3
	} else if t.modrm >= 0 {
		rf := t.modrm
		if rf == 8 {
			rf = reg.reg.num & 7
			rex |= reg.reg.num >> 3 << 2
		}
		if rm.kind == 'r' {
			tail = append(tail, byte(0xc0|rf<<3|rm.reg.num&7))
			rex |= rm.reg.num >> 3
		} else {
			d := rm.imm.V
			switch {
			case rm.base == 16 || rm.base < 0 && rm.index < 0 && (rm.imm.Rel == 1 || rm.imm.Undef):
				tail = append(tail, byte(rf<<3|5))
				ripAt = len(tail)
				tail = append(tail, 0, 0, 0, 0)
			case d != int64(int32(d)):
				return nil, fmt.Errorf("displacement %#x does not fit in 32 bits", d)
			case rm.index < 0 && rm.base < 0:
				tail = append(tail, byte(rf<<3|4), 0x25)
				tail = binary.LittleEndian.AppendUint32(tail, uint32(d))
			default:
				mod := 2
				if rm.imm.Rel == 0 && !(rm.imm.Undef) {
					if d == 0 && rm.base&7 != 5 {
						mod = 0
					} else if d >= -128 && d <= 127 {
						mod = 1
					}
				}
				if rm.base < 0 {
					mod = 0
				}
				if rm.index >= 0 || rm.base&7 == 4 {
					ss := map[int]int{0: 0, 1: 0, 2: 1, 4: 2, 8: 3}[rm.scale]
					ix, bs := 4, 5
					if rm.index >= 0 {
						ix = rm.index
						rex |= ix >> 3 << 1
					}
					if rm.base >= 0 {
						bs = rm.base
						rex |= bs >> 3
					}
					tail = append(tail, byte(mod<<6|rf<<3|4), byte(ss<<6|(ix&7)<<3|bs&7))
				} else {
					tail = append(tail, byte(mod<<6|rf<<3|rm.base&7))
					rex |= rm.base >> 3
				}
				if mod == 1 {
					tail = append(tail, byte(d))
				} else if mod == 2 || rm.base < 0 {
					tail = binary.LittleEndian.AppendUint32(tail, uint32(d))
				}
			}
		}
	}
	if rex != 0 || needRex {
		if high {
			return nil, fmt.Errorf("ah, bh, ch and dh cannot be used together with r8-r15, sil, dil or 64-bit operands")
		}
		out = append(out, byte(0x40|rex))
	}
	out = append(out, opc...)
	if ripAt >= 0 {
		ripAt += len(out)
	}
	out = append(out, tail...)
	n := map[string]int{"ib": 1, "iw": 2, "id": 4, "iq": 8, "cb": 1, "cd": 4}[t.imm]
	end := a.stAddr + int64(len(out)+n)
	if ripAt >= 0 {
		d := rm.imm.V
		if rm.base != 16 || rm.imm.Rel == 1 {
			d -= end
		}
		if rm.imm.Undef {
			d = 0
		}
		if d != int64(int32(d)) {
			return nil, fmt.Errorf("target is more than 2 GB away")
		}
		binary.LittleEndian.PutUint32(out[ripAt:], uint32(d))
	}
	if n > 0 {
		v := imm.imm.V
		if t.imm[0] == 'c' {
			v -= end
			if imm.imm.Undef {
				v = 0
			}
			if t.imm == "cb" && (v < -128 || v > 127) || v != int64(int32(v)) {
				return nil, fmt.Errorf("jump target is %d bytes away, too far for this form", v)
			}
		}
		if t.imm == "iq" && imm.imm.Rel == 1 && !imm.imm.Undef {
			if err := a.pointer(len(a.secs[a.sec]) + len(out)); err != nil {
				return nil, err
			}
		}
		var b [8]byte
		binary.LittleEndian.PutUint64(b[:], uint64(v))
		out = append(out, b[:n]...)
	}
	if len(out) > 15 {
		return nil, fmt.Errorf("instruction is longer than 15 bytes")
	}
	return out, nil
}
