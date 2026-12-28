package asm

import (
	"encoding/binary"
	"fmt"
	"math"
	"math/bits"
	"strconv"
	"strings"
)

type areg struct {
	kind byte // 'x' 'w' general, 'b' 'h' 's' 'd' 'q' scalar fp, 'v' vector
	num  uint32
	sp   bool // the stack pointer rather than the zero register
	arr  string
	lane int // -1 unless v0.s[1]
}

type aop struct {
	kind byte // 'r' register, 'i' value, 's' shift or extend, 'm' memory, 'l' register list, 'n' bare name
	reg  areg
	imm  Value
	f    float64
	isF  bool
	name string
	amt  int64
	hasN bool // shift amount written
	// memory
	base  areg
	index *areg
	mod   *aop
	pre   bool
	hasI  bool
	lo12  bool // value came from :lo12: or @PAGEOFF
	page  bool // @PAGE
	list  []areg
}

func a64Reg(s string) (areg, bool) {
	r := areg{lane: -1}
	switch s {
	case "sp":
		return areg{'x', 31, true, "", -1}, true
	case "wsp":
		return areg{'w', 31, true, "", -1}, true
	case "xzr":
		return areg{'x', 31, false, "", -1}, true
	case "wzr":
		return areg{'w', 31, false, "", -1}, true
	case "lr":
		return areg{'x', 30, false, "", -1}, true
	case "fp":
		return areg{'x', 29, false, "", -1}, true
	}
	if len(s) < 2 {
		return r, false
	}
	n, arr, _ := strings.Cut(s[1:], ".")
	v, err := strconv.Atoi(n)
	if err != nil || v < 0 || v > 31 || len(n) > 1 && n[0] == '0' {
		return r, false
	}
	r.kind, r.num = s[0], uint32(v)
	switch s[0] {
	case 'x', 'w':
		return r, v < 31 && arr == ""
	case 'b', 'h', 's', 'd', 'q':
		return r, arr == ""
	case 'v':
		r.arr = arr
		switch arr {
		case "8b", "16b", "4h", "8h", "2s", "4s", "1d", "2d", "b", "h", "s", "d":
			return r, true
		}
	}
	return r, false
}

var a64Shift = map[string]uint32{"lsl": 0, "lsr": 1, "asr": 2, "ror": 3}
var a64Ext = map[string]uint32{"uxtb": 0, "uxth": 1, "uxtw": 2, "uxtx": 3, "sxtb": 4, "sxth": 5, "sxtw": 6, "sxtx": 7}
var a64CC = map[string]uint32{"eq": 0, "ne": 1, "cs": 2, "hs": 2, "cc": 3, "lo": 3, "mi": 4, "pl": 5, "vs": 6, "vc": 7,
	"hi": 8, "ls": 9, "ge": 10, "lt": 11, "gt": 12, "le": 13, "al": 14, "nv": 15}

func isP(t token, s string) bool { return t.k == tPunct && t.s == s }

func (a *assembler) aoperand(ts []token) (aop, error) {
	var o aop
	if len(ts) == 0 {
		return o, fmt.Errorf("missing operand")
	}
	if ts[0].k == tIdent {
		n := strings.ToLower(ts[0].s)
		if r, ok := a64Reg(n); ok {
			o.kind, o.reg = 'r', r
			if len(ts) == 4 && isP(ts[1], "[") && isP(ts[3], "]") && r.kind == 'v' && ts[2].k == tInt {
				o.reg.lane = int(ts[2].n)
				return o, nil
			}
			if len(ts) != 1 {
				return o, fmt.Errorf("unexpected %s after register %s", ts[1], ts[0].s)
			}
			return o, nil
		}
		_, sh := a64Shift[n]
		_, ex := a64Ext[n]
		if (sh || ex || n == "msl") && a.cur[n] == (Value{}) {
			o.kind, o.name = 's', n
			if len(ts) > 1 {
				rest := ts[1:]
				if isP(rest[0], "#") {
					rest = rest[1:]
				}
				v, err := a.evalNum(rest)
				if err != nil {
					return o, err
				}
				o.amt, o.hasN = v, true
			}
			return o, nil
		}
		if len(ts) == 1 {
			_, isCur := a.cur[a.qualify(ts[0].s)]
			_, isSym := a.syms[a.qualify(ts[0].s)]
			_, isImp := a.impIdx[ts[0].s]
			_, cc := a64CC[n]
			_, sr := a64SysReg[n]
			_, br := a64Barrier[n]
			if (cc || sr || br || strings.HasPrefix(n, "pld") || strings.HasPrefix(n, "pst") || strings.HasPrefix(n, "s3_")) && !isCur && !isSym && !isImp {
				o.kind, o.name = 'n', n
				return o, nil
			}
		}
	}
	if isP(ts[0], "{") {
		o.kind = 'l'
		end := len(ts) - 1
		o.reg.lane = -1
		if isP(ts[end], "]") && end >= 3 && ts[end-1].k == tInt {
			o.reg.lane = int(ts[end-1].n)
			end -= 3
		}
		if !isP(ts[end], "}") {
			return o, fmt.Errorf("missing }")
		}
		for _, p := range splitComma(ts[1:end]) {
			if len(p) == 3 && p[0].k == tIdent && isP(p[1], "-") && p[2].k == tIdent {
				x, ok1 := a64Reg(strings.ToLower(p[0].s))
				y, ok2 := a64Reg(strings.ToLower(p[2].s))
				if !ok1 || !ok2 || x.kind != 'v' || y.arr != x.arr {
					return o, fmt.Errorf("a register list holds vector registers")
				}
				for n := (y.num - x.num) & 31; ; n-- {
					o.list = append(o.list, x)
					x.num = (x.num + 1) & 31
					if n == 0 {
						break
					}
				}
				continue
			}
			if len(p) != 1 || p[0].k != tIdent {
				return o, fmt.Errorf("a register list holds vector registers")
			}
			r, ok := a64Reg(strings.ToLower(p[0].s))
			if !ok || r.kind != 'v' {
				return o, fmt.Errorf("a register list holds vector registers")
			}
			o.list = append(o.list, r)
		}
		for i, r := range o.list {
			if i > 0 && (r.num != (o.list[i-1].num+1)&31 || r.arr != o.list[0].arr) {
				return o, fmt.Errorf("registers in a list must be consecutive and share an arrangement")
			}
		}
		if len(o.list) == 0 || len(o.list) > 4 {
			return o, fmt.Errorf("a register list holds one to four registers")
		}
		return o, nil
	}
	if isP(ts[0], "[") {
		return a.amem(ts)
	}
	if isP(ts[0], "#") {
		ts = ts[1:]
	}
	o.kind = 'i'
	if len(ts) == 1 && ts[0].k == tFloat || len(ts) == 2 && isP(ts[0], "-") && ts[1].k == tFloat {
		o.isF, o.f = true, ts[len(ts)-1].f
		if len(ts) == 2 {
			o.f = -o.f
		}
		return o, nil
	}
	if len(ts) > 3 && isP(ts[0], ":") && ts[1].k == tIdent && isP(ts[2], ":") {
		if ts[1].s != "lo12" {
			return o, fmt.Errorf("unknown relocation :%s:", ts[1].s)
		}
		o.lo12, ts = true, ts[3:]
	}
	for i := range ts {
		if isP(ts[i], "@") && i+1 < len(ts) && ts[i+1].k == tIdent {
			switch ts[i+1].s {
			case "PAGE":
				o.page = true
			case "PAGEOFF":
				o.lo12 = true
			default:
				return o, fmt.Errorf("unknown relocation @%s", ts[i+1].s)
			}
			ts = append(append([]token{}, ts[:i]...), ts[i+2:]...)
			break
		}
	}
	v, err := a.eval(ts)
	if o.lo12 {
		v = Value{V: v.V & 0xfff, Undef: v.Undef}
	}
	o.imm = v
	return o, err
}

func (a *assembler) amem(ts []token) (aop, error) {
	o := aop{kind: 'm'}
	if isP(ts[len(ts)-1], "!") {
		o.pre = true
		ts = ts[:len(ts)-1]
	}
	if !isP(ts[len(ts)-1], "]") {
		return o, fmt.Errorf("missing ]")
	}
	p := splitComma(ts[1 : len(ts)-1])
	if len(p) < 1 || len(p) > 3 {
		return o, fmt.Errorf("an address is [base], [base, offset] or [base, index, shift]")
	}
	b, err := a.aoperand(p[0])
	if err != nil {
		return o, err
	}
	if b.kind != 'r' || b.reg.kind != 'x' || b.reg.num == 31 && !b.reg.sp {
		return o, fmt.Errorf("the base of an address must be a 64-bit register or sp")
	}
	o.base = b.reg
	if len(p) > 1 {
		x, err := a.aoperand(p[1])
		if err != nil {
			return o, err
		}
		switch x.kind {
		case 'r':
			o.index = &x.reg
		case 'i':
			if x.isF || x.imm.Rel != 0 {
				return o, fmt.Errorf("an offset must be a number; use :lo12:label for the low bits of an address")
			}
			o.imm, o.hasI, o.lo12 = x.imm, true, x.lo12
		default:
			return o, fmt.Errorf("bad address offset")
		}
	}
	if len(p) > 2 {
		x, err := a.aoperand(p[2])
		if err != nil {
			return o, err
		}
		if x.kind != 's' || o.index == nil {
			return o, fmt.Errorf("bad index modifier")
		}
		o.mod = &x
	}
	return o, nil
}

// bitmask encodes v as an AArch64 logical immediate (N:immr:imms).
func bitmask(v uint64, sf bool) (uint32, bool) {
	if !sf {
		if v>>32 != 0 && v>>32 != 0xffffffff {
			return 0, false
		}
		v &= 0xffffffff
		v |= v << 32
	}
	if v == 0 || v == ^uint64(0) {
		return 0, false
	}
	size := 64
	for size > 2 {
		h := size / 2
		m := uint64(1)<<h - 1
		if v&m != v>>h&m {
			break
		}
		size = h
	}
	m := ^uint64(0) >> (64 - size)
	e := v & m
	ones := bits.OnesCount64(e)
	for r := 0; r < size; r++ {
		base := uint64(1)<<ones - 1
		rot := base
		if r > 0 {
			rot = (base>>r | base<<(size-r)) & m
		}
		if rot == e {
			n := uint32(0)
			if size == 64 {
				n = 1
			}
			imms := uint32(^(size*2-1))&0x3f | uint32(ones-1)
			return n<<12 | uint32(r)<<6 | imms, true
		}
	}
	return 0, false
}

func fpImm8(f float64) (uint32, bool) {
	b := math.Float64bits(f)
	exp := int(b>>52&0x7ff) - 1023
	if b&(1<<48-1) != 0 || exp < -3 || exp > 4 {
		return 0, false
	}
	return uint32(b>>63)<<7 | uint32((exp+7)&7)<<4 | uint32(b>>48&15), true
}

var a64SysReg = map[string]uint32{"nzcv": 0x5a10, "fpcr": 0x5a20, "fpsr": 0x5a21, "tpidr_el0": 0x5e82, "tpidrro_el0": 0x5e83,
	"cntfrq_el0": 0x5f00, "cntpct_el0": 0x5f01, "cntvct_el0": 0x5f02, "ctr_el0": 0x5801, "dczid_el0": 0x5807, "midr_el1": 0x4000,
	"mpidr_el1": 0x4005, "currentel": 0x4212, "daif": 0x5a11, "rndr": 0x5920, "vbar_el1": 0x4600, "sctlr_el1": 0x4080,
	"ttbr0_el1": 0x4100, "ttbr1_el1": 0x4101, "tcr_el1": 0x4102, "esr_el1": 0x4290, "far_el1": 0x4300, "elr_el1": 0x4201, "spsr_el1": 0x4200, "sp_el0": 0x4208}

var a64Barrier = map[string]uint32{"sy": 15, "st": 14, "ld": 13, "ish": 11, "ishst": 10, "ishld": 9, "nsh": 7, "nshst": 6, "nshld": 5, "osh": 3, "oshst": 2, "oshld": 1}

var a64Plain = map[string]uint32{"nop": 0xd503201f, "yield": 0xd503203f, "wfe": 0xd503205f, "wfi": 0xd503207f, "sev": 0xd503209f,
	"sevl": 0xd50320bf, "isb": 0xd5033fdf, "eret": 0xd69f03e0, "paciasp": 0xd503233f, "autiasp": 0xd50323bf, "clrex": 0xd5033f5f, "csdb": 0xd503229f}

type aenc struct {
	a   *assembler
	mn  string
	ops []aop
}

func (e *aenc) bad(f string, args ...any) error { return fmt.Errorf(e.mn+": "+f, args...) }

func (a *assembler) arm64(s *stmt) ([]byte, error) {
	e := &aenc{a: a, mn: s.op}
	for _, p := range splitComma(s.args) {
		o, err := a.aoperand(p)
		if err != nil {
			return nil, err
		}
		e.ops = append(e.ops, o)
	}
	ws, err := e.encode()
	if err != nil {
		return nil, err
	}
	// Pseudo-instructions never shrink between passes, so addresses settle.
	for len(ws)*4 < s.lastLen {
		ws = append(ws, 0xd503201f)
	}
	var out []byte
	for _, w := range ws {
		out = binary.LittleEndian.AppendUint32(out, w)
	}
	return out, nil
}

func (e *aenc) n(k int) bool { return len(e.ops) == k }

// kinds checks the operand list against a pattern: r gpr, f scalar fp, v vector,
// i immediate, s shift/extend, m memory, l list, n name.
func (e *aenc) is(pat string) bool {
	if len(pat) != len(e.ops) {
		return false
	}
	for i := range pat {
		o := &e.ops[i]
		k := o.kind
		if k == 'r' {
			switch o.reg.kind {
			case 'v':
				k = 'v'
			case 'x', 'w':
			default:
				k = 'f'
			}
		}
		if k != pat[i] {
			return false
		}
	}
	return true
}

// gprs checks that operands idx are general registers of one width and none is sp.
func (e *aenc) gprs(idx ...int) (uint32, error) {
	k := e.ops[idx[0]].reg.kind
	for _, i := range idx {
		r := e.ops[i].reg
		if r.kind != k {
			return 0, e.bad("registers must all be the same width")
		}
		if r.sp {
			return 0, e.bad("sp cannot be used here")
		}
	}
	return b32(k == 'x') << 31, nil
}

func b32(b bool) uint32 {
	if b {
		return 1
	}
	return 0
}

func (e *aenc) r(i int) uint32 { return e.ops[i].reg.num }

func (e *aenc) immIn(i int, lo, hi int64) (uint32, error) {
	o := e.ops[i]
	if o.isF {
		return 0, e.bad("expected an integer")
	}
	if o.imm.Rel != 0 && !o.imm.Undef {
		return 0, e.bad("expected a number, found an address")
	}
	if o.imm.V < lo || o.imm.V > hi {
		return 0, e.bad("%d is out of range (%d to %d)", o.imm.V, lo, hi)
	}
	return uint32(o.imm.V), nil
}

func one(w uint32, err error) ([]uint32, error) {
	if err != nil {
		return nil, err
	}
	return []uint32{w}, nil
}

func (e *aenc) branch(i int, nbits uint) (uint32, error) {
	v := e.ops[i].imm
	if v.Undef {
		return 0, nil
	}
	d := v.V - e.a.stAddr
	if d&3 != 0 {
		return 0, e.bad("target is not aligned to an instruction")
	}
	d >>= 2
	if d < -(1<<(nbits-1)) || d >= 1<<(nbits-1) {
		return 0, e.bad("target is too far away (%d bytes)", d*4)
	}
	return uint32(d) & (1<<nbits - 1), nil
}

func (e *aenc) encode() ([]uint32, error) {
	mn := e.mn
	if w, ok := a64Plain[mn]; ok && e.n(0) {
		return []uint32{w}, nil
	}
	if cc, ok := strings.CutPrefix(mn, "b."); ok {
		c, ok := a64CC[cc]
		if !ok {
			return nil, e.bad("unknown condition")
		}
		if !e.is("i") {
			return nil, e.bad("needs one target")
		}
		d, err := e.branch(0, 19)
		return one(0x54000000|d<<5|c, err)
	}
	if len(mn) == 3 && mn[0] == 'b' {
		if _, ok := a64CC[mn[1:]]; ok && e.is("i") {
			e.mn = "b." + mn[1:]
			return e.encode()
		}
	}
	for _, f := range []func() ([]uint32, bool, error){e.integer, e.control, e.memory, e.floating, e.vector} {
		w, ok, err := f()
		if err != nil {
			return nil, err
		}
		if ok {
			return w, nil
		}
	}
	if a64Known[mn] {
		return nil, e.bad("these operands do not match any form of this instruction")
	}
	return nil, fmt.Errorf("unknown instruction %q", mn)
}

// a64Known lists mnemonics so that a wrong operand reads differently from a wrong name.
var a64Known = map[string]bool{}

func init() {
	for _, s := range strings.Fields(`add adds sub subs cmp cmn neg negs and ands orr eor bic bics orn eon tst mvn mov movz movk movn
 lsl lsr asr ror adc adcs sbc sbcs ngc mul mneg madd msub smull umull smaddl umaddl smulh umulh sdiv udiv csel csinc csinv csneg cset csetm cinc cinv cneg
 ccmp ccmn clz cls rbit rev rev16 rev32 ubfm sbfm bfm ubfx sbfx ubfiz sbfiz bfi bfxil bfc extr uxtb uxth sxtb sxth sxtw adr adrp adrl
 b bl br blr ret cbz cbnz tbz tbnz svc hvc smc brk hlt mrs msr dmb dsb ldr ldrb ldrh ldrsb ldrsh ldrsw str strb strh ldp stp ldpsw ldnp stnp
 ldur stur ldurb sturb ldurh sturh ldxr stxr ldaxr stlxr ldar stlr ldarb stlrb ldxrb stxrb swp swpal cas casal ldadd ldaddal prfm
 fmov fadd fsub fmul fdiv fsqrt fabs fneg fcmp fcmpe fcsel fmadd fmsub fnmadd fnmsub fmin fmax fminnm fmaxnm fcvt scvtf ucvtf fcvtzs fcvtzu
 frintn frintp frintm frintz frinta dup movi ld1 st1 umov smov ins addv crc32b crc32h crc32w crc32x`) {
		a64Known[s] = true
	}
}

func (e *aenc) integer() ([]uint32, bool, error) {
	yes := func(w uint32, err error) ([]uint32, bool, error) { return []uint32{w}, true, err }
	mn, ops := e.mn, e.ops
	zr := func(k byte) aop { return aop{kind: 'r', reg: areg{kind: k, num: 31, lane: -1}} }
	if len(ops) == 0 || ops[0].kind != 'r' || ops[0].reg.kind != 'x' && ops[0].reg.kind != 'w' {
		return nil, false, nil
	}
	k0 := ops[0].reg.kind
	alias := func(name string, o ...aop) ([]uint32, bool, error) {
		w, ok, err := (&aenc{e.a, name, o}).integer()
		if err == nil && !ok {
			err = e.bad("these operands do not match any form of this instruction")
		}
		return w, ok, err
	}
	switch mn {
	case "cmp", "cmn":
		return alias(map[string]string{"cmp": "subs", "cmn": "adds"}[mn], append([]aop{zr(k0)}, ops...)...)
	case "neg", "negs":
		if len(ops) >= 2 {
			return alias(map[string]string{"neg": "sub", "negs": "subs"}[mn], append([]aop{ops[0], zr(k0)}, ops[1:]...)...)
		}
	case "tst":
		return alias("ands", append([]aop{zr(k0)}, ops...)...)
	case "mvn":
		if len(ops) >= 2 {
			return alias("orn", append([]aop{ops[0], zr(k0)}, ops[1:]...)...)
		}
	case "ngc":
		if e.is("rr") {
			return alias("sbc", ops[0], zr(k0), ops[1])
		}
	case "add", "adds", "sub", "subs":
		op := b32(mn[0] == 's')<<30 | b32(len(mn) == 4)<<29
		if len(ops) < 3 || len(ops) > 4 {
			return nil, false, nil
		}
		sf := b32(k0 == 'x') << 31
		if ops[1].kind != 'r' || ops[1].reg.kind != k0 {
			return nil, true, e.bad("registers must all be the same width")
		}
		if ops[2].kind == 'i' {
			if ops[0].reg.num == 31 && !ops[0].reg.sp && len(mn) == 3 || ops[1].reg.num == 31 && !ops[1].reg.sp {
				return nil, true, e.bad("the immediate form cannot use the zero register here")
			}
			if ops[0].reg.sp && len(mn) == 4 {
				return nil, true, e.bad("the flag-setting form cannot write sp")
			}
			v := ops[2].imm.V
			if ops[2].isF || ops[2].imm.Rel != 0 && !ops[2].imm.Undef {
				return nil, true, e.bad("expected a number; use adrl to form an address")
			}
			sh := uint32(0)
			if len(ops) == 4 {
				if ops[3].kind != 's' || ops[3].name != "lsl" || ops[3].amt != 0 && ops[3].amt != 12 {
					return nil, true, e.bad("an immediate can only be shifted by lsl #12")
				}
				sh = uint32(ops[3].amt / 12)
			}
			if v < 0 {
				v = -v
				op ^= 1 << 30
			}
			if sh == 0 && v > 0xfff && v&0xfff == 0 {
				v, sh = v>>12, 1
			}
			if v > 0xfff {
				return nil, true, e.bad("%d cannot be encoded (0 to 4095, optionally shifted left by 12); load it into a register first", ops[2].imm.V)
			}
			return yes(sf|op|0x11000000|sh<<22|uint32(v)<<10|e.r(1)<<5|e.r(0), nil)
		}
		if ops[2].kind != 'r' || ops[2].reg.kind != 'x' && ops[2].reg.kind != 'w' || ops[2].reg.sp {
			return nil, false, nil
		}
		base := sf | op | 0x0b000000 | e.r(2)<<16 | e.r(1)<<5 | e.r(0)
		_, isExt := uint32(0), false
		var ext uint32
		if len(ops) == 4 {
			if ops[3].kind != 's' {
				return nil, false, nil
			}
			ext, isExt = a64Ext[ops[3].name]
		}
		sp := ops[0].reg.sp || ops[1].reg.sp
		if isExt || sp {
			if !isExt {
				ext = 2 + sf>>31
				if len(ops) == 4 && ops[3].name != "lsl" {
					return nil, true, e.bad("sp can only be combined with lsl or an extend")
				}
			}
			amt := int64(0)
			if len(ops) == 4 {
				amt = ops[3].amt
			}
			if amt < 0 || amt > 4 {
				return nil, true, e.bad("extend shift must be 0 to 4")
			}
			if ext&3 == 3 != (ops[2].reg.kind == 'x') {
				return nil, true, e.bad("the extend does not match the register width")
			}
			if ops[0].reg.num == 31 && !ops[0].reg.sp && len(mn) == 3 || ops[1].reg.num == 31 && !ops[1].reg.sp {
				return nil, true, e.bad("the extended form cannot use the zero register here")
			}
			return yes(base|1<<21|ext<<13|uint32(amt)<<10, nil)
		}
		if ops[2].reg.kind != k0 {
			return nil, true, e.bad("registers must all be the same width")
		}
		if len(ops) == 4 {
			t := a64Shift[ops[3].name]
			if t == 3 || ops[3].amt < 0 || ops[3].amt >= int64(32<<(sf>>31)) {
				return nil, true, e.bad("bad shift")
			}
			base |= t<<22 | uint32(ops[3].amt)<<10
		}
		return yes(base, nil)
	case "and", "ands", "orr", "eor", "bic", "bics", "orn", "eon":
		d := map[string]uint32{"and": 0, "bic": 1, "orr": 2, "orn": 3, "eor": 4, "eon": 5, "ands": 6, "bics": 7}[mn]
		opc, neg := d>>1, d&1
		if e.is("rri") {
			if ops[1].reg.kind != k0 || ops[1].reg.sp || ops[0].reg.sp && opc == 3 {
				return nil, true, e.bad("bad register")
			}
			v := uint64(ops[2].imm.V)
			if ops[2].isF || ops[2].imm.Rel != 0 && !ops[2].imm.Undef {
				return nil, true, e.bad("expected a number")
			}
			if neg == 1 {
				v = ^v
			}
			if ops[2].imm.Undef {
				v = 1
			}
			m, ok := bitmask(v, k0 == 'x')
			if !ok {
				return nil, true, e.bad("%#x is not a repeating bit pattern this instruction can hold; load it into a register first", uint64(ops[2].imm.V))
			}
			return yes(b32(k0 == 'x')<<31|opc<<29|0x12000000|m<<10|e.r(1)<<5|e.r(0), nil)
		}
		if e.is("rrr") || e.is("rrrs") {
			sf, err := e.gprs(0, 1, 2)
			w := sf | opc<<29 | 0x0a000000 | neg<<21 | e.r(2)<<16 | e.r(1)<<5 | e.r(0)
			if len(ops) == 4 {
				t, ok := a64Shift[ops[3].name]
				if !ok || ops[3].amt < 0 || ops[3].amt >= int64(32<<(sf>>31)) {
					return nil, true, e.bad("bad shift")
				}
				w |= t<<22 | uint32(ops[3].amt)<<10
			}
			return yes(w, err)
		}
	case "mov":
		if e.is("rr") {
			if ops[0].reg.sp || ops[1].reg.sp {
				return alias("add", ops[0], ops[1], aop{kind: 'i'})
			}
			return alias("orr", ops[0], zr(k0), ops[1])
		}
		if e.is("ri") {
			return e.movImm()
		}
	case "movz", "movk", "movn":
		if e.is("ri") || e.is("ris") {
			sf, err := e.gprs(0)
			if err != nil {
				return nil, true, err
			}
			v, err := e.immIn(1, 0, 65535)
			hw := uint32(0)
			if len(ops) == 3 {
				if ops[2].name != "lsl" || ops[2].amt&15 != 0 || ops[2].amt < 0 || ops[2].amt >= int64(32<<(sf>>31)) {
					return nil, true, e.bad("the shift must be lsl #0, #16, #32 or #48")
				}
				hw = uint32(ops[2].amt / 16)
			}
			return yes(sf|map[string]uint32{"movn": 0, "movz": 2, "movk": 3}[mn]<<29|0x12800000|hw<<21|v<<5|e.r(0), err)
		}
	case "lsl", "lsr", "asr", "ror":
		if e.is("rrr") {
			sf, err := e.gprs(0, 1, 2)
			return yes(sf|0x1ac02000|e.r(2)<<16|a64Shift[mn]<<10|e.r(1)<<5|e.r(0), err)
		}
		if e.is("rri") {
			w := int64(32)
			if k0 == 'x' {
				w = 64
			}
			n, err := e.immIn(2, 0, w-1)
			if err != nil {
				return nil, true, err
			}
			I := func(v int64) aop { return aop{kind: 'i', imm: Value{V: v}} }
			switch mn {
			case "lsl":
				return alias("ubfm", ops[0], ops[1], I((w-int64(n))%w), I(w-1-int64(n)))
			case "lsr":
				return alias("ubfm", ops[0], ops[1], I(int64(n)), I(w-1))
			case "asr":
				return alias("sbfm", ops[0], ops[1], I(int64(n)), I(w-1))
			}
			return alias("extr", ops[0], ops[1], ops[1], I(int64(n)))
		}
	case "ubfm", "sbfm", "bfm", "ubfx", "sbfx", "bfxil", "ubfiz", "sbfiz", "bfi":
		if e.is("rrii") {
			sf, err := e.gprs(0, 1)
			if err != nil {
				return nil, true, err
			}
			w := int64(32 << (sf >> 31))
			x, err := e.immIn(2, 0, w-1)
			if err != nil {
				return nil, true, err
			}
			y, err := e.immIn(3, 0, w)
			if err != nil {
				return nil, true, err
			}
			opc := uint32(1)
			if mn[0] == 'u' {
				opc = 2
			} else if mn[0] == 's' {
				opc = 0
			}
			immr, imms := x, y
			if !strings.HasSuffix(mn, "bfm") {
				if y < 1 || int64(x+y) > w {
					return nil, true, e.bad("the bit field does not fit in the register")
				}
				if strings.HasSuffix(mn, "x") || mn == "bfxil" {
					imms = x + y - 1
				} else {
					immr, imms = uint32((w-int64(x))%w), y-1
				}
			}
			if int64(imms) >= w {
				return nil, true, e.bad("bit position out of range")
			}
			return yes(sf|opc<<29|0x13000000|sf>>9|immr<<16|imms<<10|e.r(1)<<5|e.r(0), nil)
		}
	case "extr":
		if e.is("rrri") {
			sf, err := e.gprs(0, 1, 2)
			if err != nil {
				return nil, true, err
			}
			n, err := e.immIn(3, 0, int64(32<<(sf>>31))-1)
			return yes(sf|0x13800000|sf>>9|e.r(2)<<16|n<<10|e.r(1)<<5|e.r(0), err)
		}
	case "uxtb", "uxth", "sxtb", "sxth", "sxtw":
		if e.is("rr") {
			if ops[1].reg.kind != 'w' || ops[0].reg.sp || ops[1].reg.sp || mn[0] == 'u' && k0 != 'w' || mn == "sxtw" && k0 != 'x' {
				return nil, true, e.bad("the source must be a w register")
			}
			imms := map[byte]uint32{'b': 7, 'h': 15, 'w': 31}[mn[3]]
			opc := b32(mn[0] == 'u') << 30
			sf := b32(k0 == 'x') << 31
			return yes(sf|opc|0x13000000|sf>>9|imms<<10|e.r(1)<<5|e.r(0), nil)
		}
	case "adc", "adcs", "sbc", "sbcs":
		if e.is("rrr") {
			sf, err := e.gprs(0, 1, 2)
			return yes(sf|b32(mn[0] == 's')<<30|b32(len(mn) == 4)<<29|0x1a000000|e.r(2)<<16|e.r(1)<<5|e.r(0), err)
		}
	case "udiv", "sdiv":
		if e.is("rrr") {
			sf, err := e.gprs(0, 1, 2)
			return yes(sf|0x1ac00800|b32(mn[0] == 's')<<10|e.r(2)<<16|e.r(1)<<5|e.r(0), err)
		}
	case "crc32b", "crc32h", "crc32w", "crc32x":
		if e.is("rrr") {
			sz := map[byte]uint32{'b': 0, 'h': 1, 'w': 2, 'x': 3}[mn[5]]
			if k0 != 'w' || ops[1].reg.kind != 'w' || (sz == 3) != (ops[2].reg.kind == 'x') {
				return nil, true, e.bad("bad register width")
			}
			return yes(0x1ac04000|sz>>1&(sz&1)<<31|sz<<10|e.r(2)<<16|e.r(1)<<5|e.r(0), nil)
		}
	case "mul", "mneg":
		if e.is("rrr") {
			return alias(map[string]string{"mul": "madd", "mneg": "msub"}[mn], ops[0], ops[1], ops[2], zr(k0))
		}
	case "madd", "msub":
		if e.is("rrrr") {
			sf, err := e.gprs(0, 1, 2, 3)
			return yes(sf|0x1b000000|b32(mn == "msub")<<15|e.r(2)<<16|e.r(3)<<10|e.r(1)<<5|e.r(0), err)
		}
	case "smull", "umull":
		if e.is("rrr") {
			return alias(mn[:1]+"maddl", ops[0], ops[1], ops[2], zr('x'))
		}
	case "smaddl", "umaddl", "smsubl", "umsubl":
		if e.is("rrrr") {
			if k0 != 'x' || ops[1].reg.kind != 'w' || ops[2].reg.kind != 'w' || ops[3].reg.kind != 'x' {
				return nil, true, e.bad("takes x, w, w, x registers")
			}
			return yes(0x9b200000|b32(mn[0] == 'u')<<23|b32(mn[2] == 's')<<15|e.r(2)<<16|e.r(3)<<10|e.r(1)<<5|e.r(0), nil)
		}
	case "smulh", "umulh":
		if e.is("rrr") {
			sf, err := e.gprs(0, 1, 2)
			if err == nil && sf == 0 {
				err = e.bad("needs 64-bit registers")
			}
			return yes(0x9b407c00|b32(mn[0] == 'u')<<23|e.r(2)<<16|e.r(1)<<5|e.r(0), err)
		}
	case "csel", "csinc", "csinv", "csneg":
		if e.is("rrrn") {
			c, ok := a64CC[ops[3].name]
			if !ok {
				return nil, true, e.bad("unknown condition %q", ops[3].name)
			}
			sf, err := e.gprs(0, 1, 2)
			d := map[string]uint32{"csel": 0, "csinc": 1 << 10, "csinv": 1 << 30, "csneg": 1<<30 | 1<<10}[mn]
			return yes(sf|0x1a800000|d|e.r(2)<<16|c<<12|e.r(1)<<5|e.r(0), err)
		}
	case "cset", "csetm", "cinc", "cinv", "cneg":
		if e.is("rn") || e.is("rrn") {
			c, ok := a64CC[ops[len(ops)-1].name]
			if !ok || c >= 14 {
				return nil, true, e.bad("bad condition")
			}
			inv := aop{kind: 'n', name: map[uint32]string{0: "ne", 1: "eq", 2: "cc", 3: "cs", 4: "pl", 5: "mi", 6: "vc", 7: "vs", 8: "ls", 9: "hi", 10: "lt", 11: "ge", 12: "le", 13: "gt"}[c]}
			to := map[string]string{"cset": "csinc", "csetm": "csinv", "cinc": "csinc", "cinv": "csinv", "cneg": "csneg"}[mn]
			if strings.HasPrefix(mn, "cset") == (len(ops) == 2) {
				src := zr(k0)
				if len(ops) == 3 {
					src = ops[1]
				}
				return alias(to, ops[0], src, src, inv)
			}
		}
	case "ccmp", "ccmn":
		if e.is("rrin") || e.is("riin") {
			c, ok := a64CC[ops[3].name]
			if !ok {
				return nil, true, e.bad("unknown condition")
			}
			f, err := e.immIn(2, 0, 15)
			if err != nil {
				return nil, true, err
			}
			sf, err := e.gprs(0)
			w := sf | 0x3a400000 | b32(mn == "ccmp")<<30 | c<<12 | e.r(0)<<5 | f
			if err == nil && ops[1].kind == 'r' {
				_, err = e.gprs(0, 1)
				return yes(w|e.r(1)<<16, err)
			}
			if err != nil {
				return nil, true, err
			}
			v, err := e.immIn(1, 0, 31)
			return yes(w|1<<11|v<<16, err)
		}
	case "clz", "cls", "rbit", "rev", "rev16", "rev32":
		if e.is("rr") {
			sf, err := e.gprs(0, 1)
			op := map[string]uint32{"rbit": 0, "rev16": 1, "rev32": 2, "rev": 2 + sf>>31, "clz": 4, "cls": 5}[mn]
			if err == nil && mn == "rev32" && sf == 0 {
				err = e.bad("needs 64-bit registers; use rev for 32-bit ones")
			}
			return yes(sf|0x5ac00000|op<<10|e.r(1)<<5|e.r(0), err)
		}
	case "adr", "adrp", "adrl":
		if !e.is("ri") {
			return nil, false, nil
		}
		if k0 != 'x' || ops[0].reg.sp {
			return nil, true, e.bad("needs a 64-bit register")
		}
		t, pc := ops[1].imm.V, e.a.stAddr
		if ops[1].imm.Undef {
			t = pc
		}
		if mn == "adr" {
			d := t - pc
			if d < -(1<<20) || d >= 1<<20 {
				return nil, true, e.bad("target is more than 1 MB away; use adrl")
			}
			return yes(0x10000000|uint32(d&3)<<29|uint32(d>>2&0x7ffff)<<5|e.r(0), nil)
		}
		d := t>>12 - pc>>12
		if d < -(1<<20) || d >= 1<<20 {
			return nil, true, e.bad("target is more than 4 GB away")
		}
		w := 0x90000000 | uint32(d&3)<<29 | uint32(d>>2&0x7ffff)<<5 | e.r(0)
		if mn == "adrp" {
			return yes(w, nil)
		}
		return []uint32{w, 0x91000000 | uint32(t&0xfff)<<10 | e.r(0)<<5 | e.r(0)}, true, nil
	}
	return nil, false, nil
}

// movImm builds any constant in as few instructions as it can.
func (e *aenc) movImm() ([]uint32, bool, error) {
	o := e.ops[1]
	if o.isF {
		return nil, true, e.bad("expected an integer")
	}
	if o.imm.Rel != 0 && !o.imm.Undef {
		return nil, true, e.bad("use adrl reg, label to load an address")
	}
	sf := b32(e.ops[0].reg.kind == 'x')
	rd := e.r(0)
	v := uint64(o.imm.V)
	n := 4
	if sf == 0 {
		if !fits(o.imm.V, 4) {
			return nil, true, e.bad("%d does not fit in 32 bits", o.imm.V)
		}
		v &= 0xffffffff
		n = 2
	}
	if e.ops[0].reg.sp {
		if m, ok := bitmask(v, sf == 1); ok {
			return []uint32{sf<<31 | 0x32000000 | m<<10 | 31<<5 | rd}, true, nil
		}
		return nil, true, e.bad("this constant cannot be moved straight into sp")
	}
	zeros, ones := 0, 0
	for i := 0; i < n; i++ {
		switch v >> (16 * i) & 0xffff {
		case 0:
			zeros++
		case 0xffff:
			ones++
		}
	}
	if zeros < n-1 && ones < n-1 {
		if m, ok := bitmask(v, sf == 1); ok {
			return []uint32{sf<<31 | 0x32000000 | m<<10 | 31<<5 | rd}, true, nil
		}
	}
	neg := ones > zeros
	skip, first := uint64(0), uint32(2)
	if neg {
		skip, first = 0xffff, 0
	}
	var out []uint32
	for i := 0; i < n; i++ {
		p := v >> (16 * i) & 0xffff
		if p == skip {
			continue
		}
		op := uint32(3)
		if len(out) == 0 {
			op = first
			if neg {
				p ^= 0xffff
			}
		}
		out = append(out, sf<<31|op<<29|0x12800000|uint32(i)<<21|uint32(p)<<5|rd)
	}
	if out == nil {
		out = []uint32{sf<<31 | first<<29 | 0x12800000 | rd}
	}
	return out, true, nil
}

func (e *aenc) control() ([]uint32, bool, error) {
	yes := func(w uint32, err error) ([]uint32, bool, error) { return []uint32{w}, true, err }
	xr := func(i int) error {
		if e.ops[i].reg.kind != 'x' || e.ops[i].reg.sp {
			return e.bad("needs a 64-bit register")
		}
		return nil
	}
	switch e.mn {
	case "b", "bl":
		if e.is("i") {
			d, err := e.branch(0, 26)
			return yes(0x14000000|b32(e.mn == "bl")<<31|d, err)
		}
	case "br", "blr":
		if e.is("r") {
			return yes(0xd61f0000|b32(e.mn == "blr")<<21|e.r(0)<<5, xr(0))
		}
	case "ret":
		if e.n(0) {
			return yes(0xd65f03c0, nil)
		}
		if e.is("r") {
			return yes(0xd65f0000|e.r(0)<<5, xr(0))
		}
	case "cbz", "cbnz":
		if e.is("ri") {
			sf, err := e.gprs(0)
			if err != nil {
				return nil, true, err
			}
			d, err := e.branch(1, 19)
			return yes(sf|0x34000000|b32(e.mn == "cbnz")<<24|d<<5|e.r(0), err)
		}
	case "tbz", "tbnz":
		if e.is("rii") {
			sf, err := e.gprs(0)
			if err != nil {
				return nil, true, err
			}
			b, err := e.immIn(1, 0, int64(32<<(sf>>31))-1)
			if err != nil {
				return nil, true, err
			}
			d, err := e.branch(2, 14)
			return yes(b>>5<<31|0x36000000|b32(e.mn == "tbnz")<<24|b&31<<19|d<<5|e.r(0), err)
		}
	case "svc", "hvc", "smc", "brk", "hlt":
		if e.is("i") {
			v, err := e.immIn(0, 0, 65535)
			return yes(map[string]uint32{"svc": 0xd4000001, "hvc": 0xd4000002, "smc": 0xd4000003, "brk": 0xd4200000, "hlt": 0xd4400000}[e.mn]|v<<5, err)
		}
	case "dmb", "dsb":
		if e.is("n") {
			b, ok := a64Barrier[e.ops[0].name]
			if !ok {
				return nil, true, e.bad("unknown barrier option")
			}
			return yes(0xd503309f|b<<8|b32(e.mn == "dmb")<<5, nil)
		}
	case "mrs", "msr":
		r, n := 0, 1
		if e.mn == "msr" {
			r, n = 1, 0
		}
		if e.is("rn") && r == 0 || e.is("nr") && r == 1 {
			name := e.ops[n].name
			s, ok := a64SysReg[name]
			if !ok {
				var o0, o1, cn, cm, o2 uint32
				if k, _ := fmt.Sscanf(name, "s%d_%d_c%d_c%d_%d", &o0, &o1, &cn, &cm, &o2); k != 5 || o0 != 3 || o1 > 7 || cn > 15 || cm > 15 || o2 > 7 {
					return nil, true, e.bad("unknown system register %q", name)
				}
				s = 1<<14 | o1<<11 | cn<<7 | cm<<3 | o2
			}
			return yes(0xd5100000|b32(r == 0)<<21|s<<5|e.r(r), xr(r))
		}
	}
	return nil, false, nil
}

func (e *aenc) memory() ([]uint32, bool, error) {
	yes := func(w uint32, err error) ([]uint32, bool, error) { return []uint32{w}, true, err }
	mn, ops := e.mn, e.ops
	if len(ops) == 0 || ops[0].kind != 'r' && ops[0].kind != 'n' && ops[0].kind != 'i' {
		return nil, false, nil
	}
	rt := ops[0].reg
	if ops[0].kind == 'r' && (rt.sp || rt.kind == 'v') {
		return nil, false, nil
	}
	// Exclusive, ordered and atomic forms: size comes from the suffix or register.
	if ops[len(ops)-1].kind == 'm' {
		last := ops[len(ops)-1]
		name, sz := mn, uint32(2)+b32(ops[len(ops)-2].reg.kind == 'x')
		if strings.HasSuffix(name, "b") {
			name, sz = name[:len(name)-1], 0
		} else if strings.HasSuffix(name, "h") {
			name, sz = name[:len(name)-1], 1
		}
		plain := last.index == nil && !last.pre && last.imm == Value{}
		base := last.base.num << 5
		if op, ok := map[string]uint32{"ldxr": 0x085f7c00, "ldaxr": 0x085ffc00, "ldar": 0x08dffc00, "stlr": 0x089ffc00, "ldapr": 0x38bfc000}[name]; ok && e.is("rm") {
			if !plain {
				return nil, true, e.bad("the address cannot have an offset")
			}
			return yes(op|sz<<30|base|rt.num, nil)
		}
		if op, ok := map[string]uint32{"stxr": 0x08007c00, "stlxr": 0x0800fc00}[name]; ok && e.is("rrm") {
			if !plain || rt.kind != 'w' {
				return nil, true, e.bad("takes a w status register, a source and a plain [base]")
			}
			return yes(op|sz<<30|rt.num<<16|base|e.r(1), nil)
		}
		if e.is("rrm") {
			for _, p := range []struct {
				n  string
				op uint32
			}{{"ldadd", 0x38200000}, {"ldclr", 0x38201000}, {"ldeor", 0x38202000}, {"ldset", 0x38203000}, {"swp", 0x38208000}, {"cas", 0x08a07c00}} {
				suf, ok := strings.CutPrefix(name, p.n)
				if !ok {
					continue
				}
				ord, ok := map[string]uint32{"": 0, "a": 2, "l": 1, "al": 3}[suf]
				if !ok {
					continue
				}
				if !plain || ops[0].reg.kind != ops[1].reg.kind {
					return nil, true, e.bad("takes two registers of one width and a plain [base]")
				}
				w := p.op | sz<<30 | rt.num<<16 | base | e.r(1)
				if p.n == "cas" {
					w |= ord>>1<<22 | ord&1<<15
				} else {
					w |= ord << 22
				}
				return yes(w, nil)
			}
		}
	}
	switch mn {
	case "ldp", "stp", "ldnp", "stnp", "ldpsw":
		if !(len(ops) == 3 || len(ops) == 4 && ops[3].kind == 'i') || ops[1].kind != 'r' || ops[2].kind != 'm' {
			return nil, false, nil
		}
		if ops[1].reg.kind != rt.kind || ops[1].reg.sp || ops[2].index != nil {
			return nil, true, e.bad("takes two registers of the same kind and [base, #offset]")
		}
		var w uint32
		sc := int64(0)
		switch rt.kind {
		case 'w':
			w, sc = 0x28000000, 4
		case 'x':
			w, sc = 0xa8000000, 8
		case 's':
			w, sc = 0x2c000000, 4
		case 'd':
			w, sc = 0x6c000000, 8
		case 'q':
			w, sc = 0xac000000, 16
		default:
			return nil, true, e.bad("bad register")
		}
		if mn == "ldpsw" {
			if rt.kind != 'x' {
				return nil, true, e.bad("loads into x registers")
			}
			w, sc = 0x68000000, 4
		}
		w |= b32(mn[0] == 'l') << 22
		off := ops[2].imm.V
		mode := uint32(2)
		if len(ops) == 4 {
			if ops[2].hasI || ops[2].pre {
				return nil, true, e.bad("use either [base, #n]! or [base], #n")
			}
			mode, off = 1, ops[3].imm.V
		} else if ops[2].pre {
			mode = 3
		}
		if mn[2] == 'n' {
			if mode != 2 {
				return nil, true, e.bad("has no writeback form")
			}
			mode = 0
		}
		if off%sc != 0 || off/sc < -64 || off/sc > 63 {
			return nil, true, e.bad("offset %d must be a multiple of %d from %d to %d", off, sc, -64*sc, 63*sc)
		}
		return yes(w|mode<<23|uint32(off/sc)&127<<15|e.r(1)<<10|ops[2].base.num<<5|rt.num, nil)
	}
	// Single register loads and stores.
	var size, opc, v uint32
	unscaled := false
	name := mn
	if strings.HasPrefix(mn, "ldur") || strings.HasPrefix(mn, "stur") {
		unscaled = true
		name = mn[:2] + mn[3:]
	}
	gp := rt.kind == 'x' || rt.kind == 'w'
	switch name {
	case "ldr", "str":
		if gp {
			size = 2 + b32(rt.kind == 'x')
			opc = b32(name == "ldr")
		} else {
			v = 1
			size = map[byte]uint32{'b': 0, 'h': 1, 's': 2, 'd': 3, 'q': 0}[rt.kind]
			opc = b32(name == "ldr")
			if rt.kind == 'q' {
				opc |= 2
			}
		}
	case "ldrb", "strb", "ldrh", "strh":
		if rt.kind != 'w' {
			return nil, true, e.bad("takes a w register")
		}
		size, opc = b32(name[3] == 'h'), b32(name[0] == 'l')
	case "ldrsb", "ldrsh":
		if !gp {
			return nil, true, e.bad("bad register")
		}
		size, opc = b32(name[4] == 'h'), 2+b32(rt.kind == 'w')
	case "ldrsw":
		if rt.kind != 'x' {
			return nil, true, e.bad("takes an x register")
		}
		size, opc = 2, 2
	case "prfm":
		p := ops[0]
		if p.kind == 'n' && len(p.name) >= 8 {
			t, okT := map[string]uint32{"pld": 0, "pst": 2}[p.name[:3]]
			l := uint32(p.name[4] - '1')
			if !okT || l > 2 {
				return nil, true, e.bad("unknown prefetch operation")
			}
			rt.num = t<<3 | l<<1 | b32(strings.HasSuffix(p.name, "strm"))
		} else {
			return nil, true, e.bad("needs an operation such as pldl1keep")
		}
		size, opc = 3, 2
	default:
		return nil, false, nil
	}
	if e.is("ri") && ops[1].imm.Rel == 1 || len(ops) == 2 && ops[1].kind == 'i' && ops[1].imm.Undef {
		d, err := e.branch(1, 19)
		var w uint32
		switch {
		case name == "ldr" && gp:
			w = (size - 2) << 30
		case name == "ldr" && (rt.kind == 's' || rt.kind == 'd'):
			w = (size-2)<<30 | 1<<26
		case name == "ldr" && rt.kind == 'q':
			w = 2<<30 | 1<<26
		case name == "ldrsw":
			w = 2 << 30
		default:
			return nil, true, e.bad("cannot take a label; load its address with adrl first")
		}
		return yes(w|0x18000000|d<<5|rt.num, err)
	}
	if len(ops) < 2 || ops[1].kind != 'm' || len(ops) > 3 || len(ops) == 3 && ops[2].kind != 'i' {
		return nil, false, nil
	}
	m := ops[1]
	w := size<<30 | 0x38000000 | v<<26 | opc<<22 | m.base.num<<5 | rt.num
	log := size
	if rt.kind == 'q' && v == 1 {
		log = 4
	}
	if m.index != nil {
		if len(ops) == 3 || m.pre || unscaled {
			return nil, true, e.bad("a register offset cannot be combined with writeback")
		}
		ext, s := uint32(3), uint32(0)
		if m.mod != nil {
			if x, ok := a64Ext[m.mod.name]; ok {
				ext = x
			} else if m.mod.name != "lsl" {
				return nil, true, e.bad("the index can use lsl, uxtw, sxtw or sxtx")
			}
			if m.mod.amt != 0 && m.mod.amt != int64(log) {
				return nil, true, e.bad("the index shift must be 0 or %d here", log)
			}
			if m.mod.amt != 0 || log == 0 && m.mod.hasN {
				s = 1
			}
		}
		if ext&2 == 0 || ext&1 == 1 != (m.index.kind == 'x') || m.index.sp || m.index.kind != 'x' && m.index.kind != 'w' {
			return nil, true, e.bad("a w index needs uxtw or sxtw; an x index takes lsl or sxtx")
		}
		return yes(w|1<<21|2<<10|m.index.num<<16|ext<<13|s<<12, nil)
	}
	off := m.imm.V
	mode := uint32(0)
	if len(ops) == 3 {
		if m.hasI || m.pre {
			return nil, true, e.bad("use either [base, #n]! or [base], #n")
		}
		mode, off = 1, ops[2].imm.V
	} else if m.pre {
		mode = 3
	}
	if mode == 0 && !unscaled && off >= 0 && off%(1<<log) == 0 && off>>log < 4096 {
		return yes(w|1<<24|uint32(off>>log)<<10, nil)
	}
	if m.lo12 && !m.imm.Undef {
		return nil, true, e.bad("the label is not aligned to the access size; align it or use adrl")
	}
	if off < -256 || off > 255 || (mode != 0 && (unscaled || mn == "prfm")) {
		return nil, true, e.bad("offset %d cannot be encoded (multiples of %d from 0 to %d, or -256 to 255)", off, 1<<log, 4095<<log)
	}
	return yes(w|uint32(off)&0x1ff<<12|mode<<10, nil)
}

func (e *aenc) floating() ([]uint32, bool, error) {
	yes := func(w uint32, err error) ([]uint32, bool, error) { return []uint32{w}, true, err }
	mn, ops := e.mn, e.ops
	if len(mn) < 4 || mn[0] != 'f' && mn != "scvtf" && mn != "ucvtf" {
		return nil, false, nil
	}
	ty := func(i int) (uint32, error) {
		t, ok := map[byte]uint32{'s': 0, 'd': 1, 'h': 3}[ops[i].reg.kind]
		if !ok {
			return 0, e.bad("takes s or d registers")
		}
		return t << 22, nil
	}
	same := func(n int) (uint32, error) {
		for i := 1; i < n; i++ {
			if ops[i].reg.kind != ops[0].reg.kind {
				return 0, e.bad("registers must all be the same precision")
			}
		}
		return ty(0)
	}
	const F = 0x1e200000
	if op, ok := map[string]uint32{"fmul": 0, "fdiv": 1, "fadd": 2, "fsub": 3, "fmax": 4, "fmin": 5, "fmaxnm": 6, "fminnm": 7, "fnmul": 8}[mn]; ok && e.is("fff") {
		t, err := same(3)
		return yes(F|t|e.r(2)<<16|op<<12|2<<10|e.r(1)<<5|e.r(0), err)
	}
	if op, ok := map[string]uint32{"fmov": 0, "fabs": 1, "fneg": 2, "fsqrt": 3, "frintn": 8, "frintp": 9, "frintm": 10, "frintz": 11, "frinta": 12, "frintx": 14, "frinti": 15}[mn]; ok && e.is("ff") {
		t, err := same(2)
		return yes(F|t|op<<15|1<<14|e.r(1)<<5|e.r(0), err)
	}
	if op, ok := map[string]uint32{"fmadd": 0, "fmsub": 1 << 15, "fnmadd": 1 << 21, "fnmsub": 1<<21 | 1<<15}[mn]; ok && e.is("ffff") {
		t, err := same(4)
		return yes(0x1f000000|t|op|e.r(2)<<16|e.r(3)<<10|e.r(1)<<5|e.r(0), err)
	}
	switch mn {
	case "fmov":
		if e.is("fi") {
			f := ops[1].f
			if !ops[1].isF {
				f = float64(ops[1].imm.V)
			}
			t, err := ty(0)
			if err != nil {
				return nil, true, err
			}
			i, ok := fpImm8(f)
			if !ok {
				return nil, true, e.bad("%g has no 8-bit encoding; store it in .rodata and load it with ldr", f)
			}
			return yes(F|t|i<<13|1<<12|e.r(0), nil)
		}
		if e.is("fr") || e.is("rf") {
			g, f := 1, 0
			if e.is("rf") {
				g, f = 0, 1
			}
			if ops[g].reg.sp || (ops[g].reg.kind == 'x') != (ops[f].reg.kind == 'd') || ops[f].reg.kind != 'd' && ops[f].reg.kind != 's' {
				return nil, true, e.bad("pairs w with s, or x with d")
			}
			t, _ := ty(f)
			return yes(b32(ops[g].reg.kind == 'x')<<31|F|t|(6+b32(f == 0))<<16|e.r(1)<<5|e.r(0), nil)
		}
	case "fcmp", "fcmpe":
		ex := b32(mn == "fcmpe") << 4
		if e.is("ff") {
			t, err := same(2)
			return yes(F|t|0x2000|e.r(1)<<16|e.r(0)<<5|ex, err)
		}
		if e.is("fi") && ops[1].f == 0 && ops[1].imm.V == 0 {
			t, err := ty(0)
			return yes(F|t|0x2008|e.r(0)<<5|ex, err)
		}
	case "fcsel":
		if e.is("fffn") {
			c, ok := a64CC[ops[3].name]
			if !ok {
				return nil, true, e.bad("unknown condition")
			}
			t, err := same(3)
			return yes(F|t|e.r(2)<<16|c<<12|3<<10|e.r(1)<<5|e.r(0), err)
		}
	case "fcvt":
		if e.is("ff") {
			from, err := ty(1)
			if err != nil {
				return nil, true, err
			}
			to, err := ty(0)
			if err == nil && from == to {
				err = e.bad("source and destination have the same precision")
			}
			return yes(F|from|to>>7|0x4000|1<<17|e.r(1)<<5|e.r(0), err)
		}
	case "scvtf", "ucvtf":
		if e.is("fr") {
			if ops[1].reg.sp {
				return nil, true, e.bad("sp cannot be used here")
			}
			t, err := ty(0)
			return yes(b32(ops[1].reg.kind == 'x')<<31|F|t|(2+b32(mn[0] == 'u'))<<16|e.r(1)<<5|e.r(0), err)
		}
	}
	if m, ok := map[string]uint32{"fcvtns": 0, "fcvtps": 8, "fcvtms": 16, "fcvtzs": 24, "fcvtas": 4, "fcvtnu": 1, "fcvtpu": 9, "fcvtmu": 17, "fcvtzu": 25, "fcvtau": 5}[mn]; ok && e.is("rf") {
		if ops[0].reg.sp {
			return nil, true, e.bad("sp cannot be used here")
		}
		t, err := ty(1)
		return yes(b32(ops[0].reg.kind == 'x')<<31|F|t|m<<16|e.r(1)<<5|e.r(0), err)
	}
	return nil, false, nil
}

// arrangement -> Q bit and size field
var a64Arr = map[string][2]uint32{"8b": {0, 0}, "16b": {1, 0}, "4h": {0, 1}, "8h": {1, 1}, "2s": {0, 2}, "4s": {1, 2}, "1d": {0, 3}, "2d": {1, 3}}

func (e *aenc) vector() ([]uint32, bool, error) {
	yes := func(w uint32, err error) ([]uint32, bool, error) { return []uint32{w}, true, err }
	mn, ops := e.mn, e.ops
	if len(ops) == 0 {
		return nil, false, nil
	}
	arr := func(i int) (q, sz uint32, err error) {
		a, ok := a64Arr[ops[i].reg.arr]
		if !ok || ops[i].reg.lane >= 0 {
			return 0, 0, e.bad("needs a full arrangement such as v0.4s")
		}
		return a[0], a[1], nil
	}
	same := func(n int) (uint32, uint32, error) {
		for i := 1; i < n; i++ {
			if ops[i].reg.arr != ops[0].reg.arr {
				return 0, 0, e.bad("arrangements must match")
			}
		}
		return arr(0)
	}
	if (mn == "ld1" || mn == "st1") && len(ops) >= 2 && ops[0].kind == 'l' && ops[1].kind == 'm' && ops[0].reg.lane < 0 {
		l := ops[0].list
		a, ok := a64Arr[l[0].arr]
		m := ops[1]
		if !ok || m.hasI && m.imm.V != 0 || m.index != nil || m.pre {
			return nil, true, e.bad("takes {v0.4s, ...}, [base] with an optional post-increment")
		}
		w := 0x0c000000 | a[0]<<30 | b32(mn == "ld1")<<22 | []uint32{0, 7, 10, 6, 2}[len(l)]<<12 | a[1]<<10 | m.base.num<<5 | l[0].num
		if len(ops) == 3 {
			w |= 1 << 23
			if ops[2].kind == 'r' && ops[2].reg.kind == 'x' && !ops[2].reg.sp && ops[2].reg.num != 31 {
				return yes(w|ops[2].reg.num<<16, nil)
			}
			if want := int64(len(l)) * int64(8<<a[0]); ops[2].kind != 'i' || ops[2].imm.V != want {
				return nil, true, e.bad("the post-increment must be #%d", want)
			}
			w |= 31 << 16
		}
		return yes(w, nil)
	}
	for i := range ops {
		if ops[i].kind == 'l' || ops[i].kind == 'm' {
			return nil, false, nil
		}
	}
	if e.is("vvv") {
		if op, ok := map[string]uint32{"and": 0, "bic": 1, "orr": 2, "orn": 3, "eor": 4, "bsl": 5, "bit": 6, "bif": 7}[mn]; ok {
			q, sz, err := same(3)
			if err == nil && sz != 0 {
				err = e.bad("works on .8b or .16b")
			}
			return yes(0x0e201c00|q<<30|op>>2<<29|op&3<<22|e.r(2)<<16|e.r(1)<<5|e.r(0), err)
		}
		// U<<8 | opcode
		if op, ok := map[string]uint32{"add": 0x10, "sub": 0x110, "mul": 0x13, "mla": 0x12, "mls": 0x112, "cmgt": 6, "cmge": 7, "cmhi": 0x106, "cmhs": 0x107, "cmeq": 0x111, "cmtst": 0x11,
			"smax": 12, "smin": 13, "umax": 0x10c, "umin": 0x10d, "sshl": 8, "ushl": 0x108, "sqadd": 1, "uqadd": 0x101, "sqsub": 5, "uqsub": 0x105, "addp": 0x17, "uabd": 0x10e, "sabd": 14}[mn]; ok {
			q, sz, err := same(3)
			if err == nil && (ops[0].reg.arr == "1d" || sz == 3 && strings.Contains(" mul mla mls smax smin umax umin uabd sabd ", " "+mn+" ")) {
				err = e.bad("this arrangement does not exist")
			}
			return yes(0x0e200400|q<<30|op>>8<<29|sz<<22|e.r(2)<<16|op&31<<11|e.r(1)<<5|e.r(0), err)
		}
		if op, ok := map[string]uint32{"fadd": 0x1a, "fsub": 0x3a, "fmul": 0x11b, "fdiv": 0x11f, "fmla": 0x19, "fmls": 0x39, "fmax": 0x1e, "fmin": 0x3e, "fmaxnm": 0x18, "fminnm": 0x38,
			"faddp": 0x11a, "fcmeq": 0x1c, "fcmge": 0x11c, "fcmgt": 0x13c, "fabd": 0x13a}[mn]; ok {
			q, sz, err := same(3)
			if err == nil && (sz < 2 || ops[0].reg.arr == "1d") {
				err = e.bad("works on .2s, .4s or .2d")
			}
			return yes(0x0e200400|q<<30|op>>8<<29|(op>>5&1)<<23|(sz&1)<<22|e.r(2)<<16|op&31<<11|e.r(1)<<5|e.r(0), err)
		}
	}
	if e.is("vv") {
		if mn == "mov" && ops[0].reg.lane < 0 {
			q, _, err := same(2)
			if err != nil {
				return nil, true, err
			}
			d, n := ops[0], ops[1]
			d.reg.arr = []string{"8b", "16b"}[q]
			n.reg.arr = d.reg.arr
			e2 := aenc{e.a, "orr", []aop{d, n, n}}
			return e2.vector()
		}
		if op, ok := map[string]uint32{"neg": 0x10b, "abs": 0xb, "fneg": 0x12f, "fabs": 0x2f, "fsqrt": 0x13f, "scvtf": 0x1d, "ucvtf": 0x11d, "fcvtzs": 0x3b, "fcvtzu": 0x13b, "frecpe": 0x3d, "frsqrte": 0x13d}[mn]; ok {
			q, sz, err := same(2)
			if err == nil && (ops[0].reg.arr == "1d" || op != 0xb && op != 0x10b && sz < 2) {
				err = e.bad("this arrangement does not exist")
			}
			if op != 0xb && op != 0x10b {
				sz = op>>4&2 | sz&1
			}
			return yes(0x0e200800|q<<30|op>>8<<29|sz<<22|op&31<<12|e.r(1)<<5|e.r(0), err)
		}
		if mn == "not" || mn == "mvn" || mn == "cnt" {
			q, sz, err := same(2)
			if err == nil && sz != 0 {
				err = e.bad("works on .8b or .16b")
			}
			return yes(0x0e205800|b32(mn != "cnt")<<29|q<<30|e.r(1)<<5|e.r(0), err)
		}
	}
	if e.is("vvi") {
		if mn == "shl" || mn == "sshr" || mn == "ushr" {
			q, sz, err := same(2)
			if err != nil {
				return nil, true, err
			}
			w := int64(8) << sz
			if ops[0].reg.arr == "1d" {
				return nil, true, e.bad("this arrangement does not exist")
			}
			if mn == "shl" {
				n, err := e.immIn(2, 0, w-1)
				return yes(0x0f005400|q<<30|(uint32(w)+n)<<16|e.r(1)<<5|e.r(0), err)
			}
			n, err := e.immIn(2, 1, w)
			return yes(0x0f000400|q<<30|b32(mn == "ushr")<<29|(uint32(2*w)-n)<<16|e.r(1)<<5|e.r(0), err)
		}
	}
	lane := func(r areg) (uint32, error) {
		s := strings.IndexByte("bhsd", (r.arr + " ")[0])
		if len(r.arr) != 1 || s < 0 || r.lane < 0 || r.lane >= 16>>s {
			return 0, e.bad("bad lane")
		}
		return uint32(r.lane<<(s+1) | 1<<s), nil
	}
	if mn == "dup" && e.is("vr") && !ops[1].reg.sp {
		q, sz, err := arr(0)
		if err == nil && ((sz == 3) != (ops[1].reg.kind == 'x') || ops[0].reg.arr == "1d") {
			err = e.bad("the register width does not match the lanes")
		}
		return yes(0x0e000c00|q<<30|1<<sz<<16|e.r(1)<<5|e.r(0), err)
	}
	if mn == "dup" && e.is("vv") {
		q, _, err := arr(0)
		if err != nil {
			return nil, true, err
		}
		l, err := lane(ops[1].reg)
		if err == nil && !strings.HasSuffix(ops[0].reg.arr, ops[1].reg.arr) {
			err = e.bad("lane sizes must match")
		}
		return yes(0x0e000400|q<<30|l<<16|e.r(1)<<5|e.r(0), err)
	}
	if (mn == "ins" || mn == "mov") && e.is("vr") && !ops[1].reg.sp {
		l, err := lane(ops[0].reg)
		if err == nil && (ops[0].reg.arr == "d") != (ops[1].reg.kind == 'x') {
			err = e.bad("the register width does not match the lane")
		}
		return yes(0x4e001c00|l<<16|e.r(1)<<5|e.r(0), err)
	}
	if (mn == "umov" || mn == "mov") && e.is("rv") && !ops[0].reg.sp {
		l, err := lane(ops[1].reg)
		x := ops[0].reg.kind == 'x'
		if err == nil && x != (ops[1].reg.arr == "d") {
			err = e.bad("the register width does not match the lane")
		}
		return yes(0x0e003c00|b32(x)<<30|l<<16|e.r(1)<<5|e.r(0), err)
	}
	if mn == "addv" && e.is("fv") {
		q, sz, err := arr(1)
		if err == nil && (sz > 2 || ops[1].reg.arr == "2s" || ops[0].reg.kind != "bhs"[sz]) {
			err = e.bad("the result register does not match the lanes")
		}
		return yes(0x0e31b800|q<<30|sz<<22|e.r(1)<<5|e.r(0), err)
	}
	if mn == "movi" && e.is("vi") {
		q, sz, err := arr(0)
		if err != nil {
			return nil, true, err
		}
		if ops[0].reg.arr == "2d" { // each byte is all zeros or all ones
			m := uint32(0)
			for i := 0; i < 8; i++ {
				switch uint64(ops[1].imm.V) >> (8 * i) & 0xff {
				case 0xff:
					m |= 1 << i
				case 0:
				default:
					return nil, true, e.bad("every byte of a .2d constant must be 0x00 or 0xff")
				}
			}
			return yes(0x6f00e400|m>>5<<16|m&31<<5|e.r(0), nil)
		}
		v, err := e.immIn(1, 0, 255)
		if err == nil && sz == 3 {
			err = e.bad("this arrangement does not exist")
		}
		if err != nil {
			return nil, true, err
		}
		cm := []uint32{14, 8, 0}[sz]
		return yes(0x0f000400|q<<30|cm<<12|v>>5<<16|v&31<<5|e.r(0), nil)
	}
	return nil, false, nil
}
