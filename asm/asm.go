// Package asm is the Schism assembler: x86-64 and AArch64 in, executables out.
package asm

import (
	"encoding/binary"
	"fmt"
	"math"
	"sort"
	"strings"
)

type Target struct{ OS, Arch string }

func (t Target) String() string { return t.OS + "-" + t.Arch }

var Targets = []Target{
	{"linux", "x64"}, {"linux", "arm64"},
	{"macos", "x64"}, {"macos", "arm64"},
	{"windows", "x64"}, {"windows", "arm64"},
	{"bin", "x64"}, {"bin", "arm64"},
}

func ParseTarget(s string) (Target, error) {
	for _, t := range Targets {
		if t.String() == s {
			return t, nil
		}
	}
	var n []string
	for _, t := range Targets {
		n = append(n, t.String())
	}
	return Target{}, fmt.Errorf("unknown target %q (one of: %s)", s, strings.Join(n, ", "))
}

type Options struct {
	Target Target
	// Read loads included files. Nil forbids includes.
	Read func(string) ([]byte, error)
	Name string // identifies the binary in its signature
	GUI  bool   // Windows: GUI subsystem, no console
}

const (
	secText = iota
	secRodata
	secData
	secBSS
	numSec
)

var secNames = [numSec]string{".text", ".rodata", ".data", ".bss"}

type Line struct {
	Sec   string `json:"sec"`
	Addr  uint64 `json:"addr"`
	Bytes []byte `json:"-"`
	Hex   string `json:"hex"`
	File  string `json:"file"`
	Line  int    `json:"line"`
	Text  string `json:"text"`
}

type Result struct {
	Binary  []byte
	Listing []Line
	Entry   uint64
	Sizes   map[string]int
}

type importSym struct {
	name, lib string
}

type reloc struct {
	sec int
	off int
}

type stmt struct {
	src     srcLine
	label   string
	op      string // lower-cased mnemonic or directive
	args    []token
	lastLen int
	times   []token
}

type assembler struct {
	opt    Options
	stmts  []*stmt
	syms   map[string]Value // from the previous pass
	cur    map[string]Value
	where  map[string]srcLine
	secs   [numSec][]byte
	bss    int64
	align  [numSec]int64
	bases  [numSec]uint64
	sec    int
	parent string
	relocs []reloc
	errs   Errors
	org    int64
	entry  string
	imps   []importSym
	impIdx map[string]int
	impVA  uint64
	st     *stmt
	pass   int
	stAddr int64
}

// Assemble turns source text into an executable image.
func Assemble(name, src string, opt Options) (*Result, error) {
	if opt.Read == nil {
		opt.Read = func(s string) ([]byte, error) {
			return nil, fmt.Errorf("cannot open %q: no files are reachable from here", s)
		}
	}
	p := &preproc{read: opt.Read, defines: map[string][]token{}, macros: map[string]*macro{}}
	def := func(k string, on bool) { p.defines[k] = []token{{k: tInt, n: b2i(on)}} }
	t := opt.Target
	def("LINUX", t.OS == "linux")
	def("MACOS", t.OS == "macos")
	def("WINDOWS", t.OS == "windows")
	def("X64", t.Arch == "x64")
	def("ARM64", t.Arch == "arm64")
	p.file(name, src)
	if len(p.conds) > 0 {
		p.fail(p.conds[len(p.conds)-1].at, "%%if is never closed with %%endif")
	}
	if p.curMacro != nil {
		p.errs = append(p.errs, Error{name, 1, "%macro " + p.curMacro.name + " is never closed with %endmacro"})
	}
	if p.rep != nil {
		p.fail(p.rep.at, "%%rep is never closed with %%endrep")
	}
	if len(p.errs) > 0 {
		return nil, p.errs
	}
	a := &assembler{opt: opt, syms: map[string]Value{}, impIdx: map[string]int{}}
	for _, l := range p.out {
		a.parse(l)
	}
	if len(a.errs) > 0 {
		return nil, a.errs
	}
	for i := range a.align {
		a.align[i] = 16
	}
	const maxPass = 60
	var list []Line
	stable := false
	for a.pass = 0; a.pass < maxPass && !stable; a.pass++ {
		list, stable = a.run()
	}
	if len(a.errs) > 0 {
		sort.SliceStable(a.errs, func(i, j int) bool {
			return a.errs[i].File == a.errs[j].File && a.errs[i].Line < a.errs[j].Line
		})
		return nil, a.errs
	}
	if !stable {
		return nil, Errors{{name, 1, "addresses never settle: some size depends on itself"}}
	}
	res := &Result{Listing: list, Sizes: map[string]int{}}
	for i := 0; i < secBSS; i++ {
		res.Sizes[secNames[i]] = len(a.secs[i])
	}
	res.Sizes[".bss"] = int(a.bss)
	if len(a.secs[secText]) == 0 {
		return nil, Errors{{name, 1, "nothing to assemble: .text is empty"}}
	}
	entry := a.bases[secText]
	if t.OS != "bin" {
		names := []string{a.entry}
		if a.entry == "" {
			names = []string{"_start", "start", "main"}
		}
		found := false
		for _, n := range names {
			if v, ok := a.cur[n]; ok && v.Rel == 1 {
				entry, found = uint64(v.V), true
				break
			}
		}
		if !found {
			return nil, Errors{{name, 1, "no entry point: define a _start label (or name one with `entry`)"}}
		}
	}
	res.Entry = entry
	var err error
	switch t.OS {
	case "linux":
		res.Binary, err = a.writeELF(entry)
	case "macos":
		res.Binary, err = a.writeMachO(entry)
	case "windows":
		res.Binary, err = a.writePE(entry)
	case "bin":
		res.Binary, err = a.writeBin()
	}
	if err != nil {
		if es, ok := err.(Errors); ok {
			return nil, es
		}
		return nil, Errors{{name, 1, err.Error()}}
	}
	return res, nil
}

func (a *assembler) parse(l srcLine) {
	ts := l.toks
	s := &stmt{src: l}
	// name equ expr / name db ... (label without colon before a data directive)
	if len(ts) >= 2 && ts[0].k == tIdent && ts[1].k == tPunct && ts[1].s == ":" {
		s.label = ts[0].s
		ts = ts[2:]
	} else if len(ts) >= 2 && ts[0].k == tIdent && ts[1].k == tIdent && isDataDir(strings.ToLower(ts[1].s)) && !isDirective(strings.ToLower(ts[0].s)) {
		s.label = ts[0].s
		ts = ts[1:]
	}
	if len(ts) > 0 && ts[0].k == tIdent && strings.EqualFold(ts[0].s, "times") {
		// The count runs up to the mnemonic: the first identifier at depth 0
		// that is a directive or follows a complete expression.
		n := timesSplit(ts[1:])
		if n < 0 {
			a.errs = append(a.errs, Error{l.file, l.line, "write: times count instruction"})
			return
		}
		s.times = ts[1 : 1+n]
		ts = ts[1+n:]
	}
	if len(ts) > 0 {
		if ts[0].k != tIdent {
			a.errs = append(a.errs, Error{l.file, l.line, fmt.Sprintf("expected an instruction, found %s", ts[0])})
			return
		}
		s.op = strings.ToLower(ts[0].s)
		s.args = ts[1:]
	}
	if s.label == "" && s.op == "" {
		return
	}
	a.stmts = append(a.stmts, s)
}

func timesSplit(ts []token) int {
	depth, operand := 0, false
	for i, t := range ts {
		switch {
		case t.k == tPunct && t.s == "(":
			depth++
			operand = false
		case t.k == tPunct && t.s == ")":
			depth--
			operand = true
		case t.k == tPunct && (t.s == "$" || t.s == "$$"):
			operand = true
		case t.k == tPunct:
			operand = false
		default:
			if operand && depth == 0 && t.k == tIdent {
				return i
			}
			operand = true
		}
	}
	return -1
}

func isDataDir(s string) bool {
	switch s {
	case "equ", "db", "dw", "dd", "dq", "resb", "resw", "resd", "resq":
		return true
	}
	return false
}

func isDirective(s string) bool {
	switch s {
	case "section", ".section", "segment", ".text", ".data", ".rodata", ".bss", "global", ".global", ".globl",
		"extern", "entry", "gui", "align", ".align", ".balign", ".p2align", "org", "incbin", "default", "bits",
		".byte", ".hword", ".short", ".word", ".long", ".quad", ".xword", ".ascii", ".asciz", ".string", ".space", ".zero", ".skip",
		".float", ".double", ".equ", ".set", ".type", ".size", "times":
		return true
	}
	return isDataDir(s)
}

func (a *assembler) lc() int64 {
	if a.sec == secBSS {
		return int64(a.bases[secBSS]) + a.bss
	}
	return int64(a.bases[a.sec]) + int64(len(a.secs[a.sec]))
}

func (a *assembler) qualify(s string) string {
	if strings.HasPrefix(s, ".") {
		return a.parent + s
	}
	return s
}

func (a *assembler) lookup(name string) (Value, error) {
	if i, ok := a.impIdx[name]; ok {
		return Value{V: int64(a.impVA) + int64(i)*8, Rel: 1}, nil
	}
	q := a.qualify(name)
	if v, ok := a.cur[q]; ok {
		return v, nil
	}
	if v, ok := a.syms[q]; ok {
		return v, nil
	}
	if a.pass == 0 {
		return Value{Undef: true}, nil
	}
	if isRegName(name, a.opt.Target.Arch) {
		return Value{}, fmt.Errorf("register %q is not allowed here", name)
	}
	return Value{}, fmt.Errorf("undefined symbol %q", name)
}

func isRegName(s, arch string) bool {
	s = strings.ToLower(s)
	if arch == "x64" {
		_, ok := x64Regs[s]
		return ok
	}
	_, ok := a64Reg(s)
	return ok
}

func (a *assembler) parser(ts []token) *exprParser {
	return &exprParser{toks: ts, lookup: a.lookup,
		here: func() (Value, error) { return Value{V: a.stAddr, Rel: 1}, nil },
		base: func() (Value, error) { return Value{V: int64(a.bases[a.sec]), Rel: 1}, nil }}
}

func (a *assembler) eval(ts []token) (Value, error) {
	if len(ts) == 0 {
		return Value{}, fmt.Errorf("missing operand")
	}
	p := a.parser(ts)
	v, err := p.expr(1)
	if err != nil {
		return v, err
	}
	if p.i < len(p.toks) {
		return v, fmt.Errorf("unexpected %s", p.toks[p.i])
	}
	if !v.Undef && v.Rel != 0 && v.Rel != 1 {
		return v, fmt.Errorf("this expression mixes addresses in a way that has no meaning")
	}
	return v, nil
}

// evalNum evaluates an expression that must be a plain number.
func (a *assembler) evalNum(ts []token) (int64, error) {
	v, err := a.eval(ts)
	if err == nil && v.Rel != 0 && !v.Undef {
		return 0, fmt.Errorf("expected a number, found an address")
	}
	return v.V, err
}

func (a *assembler) errorf(f string, args ...any) {
	if len(a.errs) < 50 {
		a.errs = append(a.errs, Error{a.st.src.file, a.st.src.line, fmt.Sprintf(f, args...)})
	}
}

func (a *assembler) run() ([]Line, bool) {
	prevSize := [numSec]int64{int64(len(a.secs[0])), int64(len(a.secs[1])), int64(len(a.secs[2])), a.bss}
	prevAlign := a.align
	prevImps := len(a.imps)
	if a.pass > 0 {
		a.layout(prevSize)
	}
	a.cur = map[string]Value{}
	a.where = map[string]srcLine{}
	for i := range a.secs {
		a.secs[i] = a.secs[i][:0]
	}
	a.bss, a.sec, a.parent, a.errs, a.relocs = 0, secText, "", nil, nil
	var list []Line
	for _, s := range a.stmts {
		a.st = s
		sec := a.sec
		start := a.lc()
		off := len(a.secs[sec])
		a.stAddr = start
		if s.label != "" && s.op != "equ" {
			a.define(s.label, Value{V: start, Rel: 1})
		}
		if s.op != "" {
			n := int64(1)
			if s.times != nil {
				v, err := a.evalNum(s.times)
				if err != nil {
					a.errorf("%v", err)
				} else if v < 0 || v > 1<<28 {
					if a.pass > 0 {
						a.errorf("times count is %d", v)
					}
					v = 0
				}
				n = v
			}
			for ; n > 0; n-- {
				a.stAddr = a.lc()
				if err := a.exec(s); err != nil {
					a.errorf("%v", err)
					break
				}
			}
		}
		ln := Line{File: s.src.file, Line: s.src.line, Text: s.src.text, Sec: secNames[sec], Addr: uint64(start)}
		if a.sec == sec && sec != secBSS {
			ln.Bytes = append([]byte{}, a.secs[sec][off:]...)
		}
		if a.sec != sec {
			ln.Sec, ln.Addr = secNames[a.sec], uint64(a.lc())
		}
		list = append(list, ln)
	}
	size := [numSec]int64{int64(len(a.secs[0])), int64(len(a.secs[1])), int64(len(a.secs[2])), a.bss}
	stable := a.pass > 0 && size == prevSize && prevAlign == a.align && prevImps == len(a.imps) && len(a.cur) == len(a.syms)
	if stable {
		for k, v := range a.cur {
			if a.syms[k] != v {
				stable = false
				break
			}
		}
	}
	a.syms = a.cur
	return list, stable
}

func (a *assembler) define(name string, v Value) {
	if !strings.HasPrefix(name, ".") && a.st.op != "equ" {
		a.parent = name
	}
	q := a.qualify(name)
	if old, ok := a.where[q]; ok {
		a.errorf("%q is already defined on line %d", name, old.line)
		return
	}
	if isRegName(name, a.opt.Target.Arch) {
		a.errorf("%q is a register and cannot be a label", name)
		return
	}
	if _, ok := a.impIdx[name]; ok {
		a.errorf("%q is already declared extern", name)
		return
	}
	a.where[q] = a.st.src
	a.cur[q] = v
}

func (a *assembler) emit(b ...byte) error {
	if a.sec == secBSS {
		return fmt.Errorf(".bss holds no bytes, only reservations (resb, resq, ...)")
	}
	a.secs[a.sec] = append(a.secs[a.sec], b...)
	return nil
}

func (a *assembler) emitInt(v uint64, n int) error {
	var b [8]byte
	binary.LittleEndian.PutUint64(b[:], v)
	return a.emit(b[:n]...)
}

// pointer records that the 8 bytes at the current position hold an address
// that the loader must slide.
func (a *assembler) pointer(at int) error {
	if a.opt.Target.OS == "macos" && a.sec != secData {
		return fmt.Errorf("macOS only allows stored addresses in .data; move this there, or compute the address with %s",
			map[string]string{"x64": "lea reg, [label]", "arm64": "adrl reg, label"}[a.opt.Target.Arch])
	}
	a.relocs = append(a.relocs, reloc{a.sec, at})
	return nil
}

func fits(v int64, n int) bool { // signed or unsigned in n bytes
	if n >= 8 {
		return true
	}
	b := uint(n * 8)
	return v >= -(1<<(b-1)) && v < 1<<b
}

func (a *assembler) data(args []token, n int, strZero, strRaw bool) error {
	parts := splitComma(args)
	if len(parts) == 0 {
		return fmt.Errorf("expected at least one value")
	}
	for _, p := range parts {
		if len(p) == 1 && p[0].k == tStr && (n == 1 || strRaw || len(p[0].s) > 8) {
			b := []byte(p[0].s)
			if strZero {
				b = append(b, 0)
			}
			for len(b)%n != 0 {
				b = append(b, 0)
			}
			if err := a.emit(b...); err != nil {
				return err
			}
			continue
		}
		neg, q := 1.0, p
		for len(q) > 1 && q[0].k == tPunct && (q[0].s == "-" || q[0].s == "+") {
			if q[0].s == "-" {
				neg = -neg
			}
			q = q[1:]
		}
		if len(q) == 1 && q[0].k == tFloat {
			var err error
			switch n {
			case 4:
				err = a.emitInt(uint64(math.Float32bits(float32(neg*q[0].f))), 4)
			case 8:
				err = a.emitInt(math.Float64bits(neg*q[0].f), 8)
			default:
				err = fmt.Errorf("floating-point values need dd (single) or dq (double)")
			}
			if err != nil {
				return err
			}
			continue
		}
		v, err := a.eval(p)
		if err != nil {
			return err
		}
		if v.Rel == 1 && !v.Undef {
			if n == 4 && a.abs32ok(v.V) {
				// a fixed-address image can hold a 32-bit pointer
			} else if n != 8 {
				return fmt.Errorf("an address needs 8 bytes; use dq")
			} else if a.sec != secBSS {
				if err := a.pointer(len(a.secs[a.sec])); err != nil {
					return err
				}
			}
		} else if !fits(v.V, n) {
			return fmt.Errorf("%d does not fit in %d byte(s)", v.V, n)
		}
		if err := a.emitInt(uint64(v.V), n); err != nil {
			return err
		}
	}
	return nil
}

func (a *assembler) abs32ok(v int64) bool {
	os := a.opt.Target.OS
	return (os == "linux" || os == "bin") && v >= 0 && v < 1<<31
}

func (a *assembler) reserve(args []token, n int64) error {
	v, err := a.evalNum(args)
	if err != nil {
		return err
	}
	if v < 0 || v*n > 1<<32 {
		return fmt.Errorf("cannot reserve %d bytes", v*n)
	}
	if a.sec == secBSS {
		a.bss += v * n
		return nil
	}
	return a.emit(make([]byte, v*n)...)
}

func (a *assembler) alignTo(v int64) error {
	if !isPow2(v) || v > 4096 {
		return fmt.Errorf("alignment must be a power of two up to 4096, not %d", v)
	}
	if v > a.align[a.sec] {
		a.align[a.sec] = v
	}
	pad := int((v - a.lc()%v) % v)
	if a.sec == secBSS {
		a.bss += int64(pad)
		return nil
	}
	if a.sec == secText {
		if a.opt.Target.Arch == "x64" {
			for pad > 0 {
				n := min(pad, 9)
				a.emit(x64Nops[n]...)
				pad -= n
			}
			return nil
		}
		for pad >= 4 && pad%4 == 0 {
			a.emitInt(0xd503201f, 4)
			pad -= 4
		}
	}
	return a.emit(make([]byte, pad)...)
}

func (a *assembler) exec(s *stmt) error {
	args := s.args
	one := func() (string, error) {
		if len(args) != 1 || args[0].k != tIdent && args[0].k != tStr {
			return "", fmt.Errorf("%s needs one name", s.op)
		}
		return args[0].s, nil
	}
	switch s.op {
	case "section", ".section", "segment", ".text", ".data", ".rodata", ".bss":
		n := s.op
		if n[0] == 's' || n == ".section" {
			if len(args) == 0 {
				return fmt.Errorf("section needs a name")
			}
			n = args[0].s
		}
		for i, x := range secNames {
			if n == x || n == x[1:] {
				a.sec = i
				return nil
			}
		}
		return fmt.Errorf("unknown section %q (use .text, .rodata, .data or .bss)", n)
	case "global", ".global", ".globl", "default", ".type", ".size":
		return nil
	case "bits":
		if v, err := a.evalNum(args); err != nil || v != 64 {
			return fmt.Errorf("only 64-bit code is supported")
		}
		return nil
	case "extern":
		return a.extern(args)
	case "entry":
		n, err := one()
		a.entry = n
		return err
	case "gui":
		a.opt.GUI = true
		return nil
	case "org":
		v, err := a.evalNum(args)
		if a.opt.Target.OS != "bin" {
			return fmt.Errorf("org only makes sense for the bin-x64 and bin-arm64 targets")
		}
		a.org = v
		return err
	case "align", ".align", ".balign", ".p2align":
		v, err := a.evalNum(args)
		if err != nil {
			return err
		}
		if s.op == ".p2align" || s.op == ".align" && a.opt.Target.Arch == "arm64" {
			if v < 0 || v > 12 {
				return fmt.Errorf("%s takes a power (0 to 12), not a byte count", s.op)
			}
			v = 1 << v
		}
		return a.alignTo(v)
	case "equ":
		if s.label == "" {
			return fmt.Errorf("write: name equ value")
		}
		v, err := a.eval(args)
		if err == nil {
			a.define(s.label, v)
		}
		return err
	case ".equ", ".set":
		p := splitComma(args)
		if len(p) != 2 || len(p[0]) != 1 || p[0][0].k != tIdent {
			return fmt.Errorf("write: %s name, value", s.op)
		}
		v, err := a.eval(p[1])
		if err == nil {
			q := *s
			q.op = "equ"
			a.st = &q
			a.define(p[0][0].s, v)
			a.st = s
		}
		return err
	case "db", ".byte":
		return a.data(args, 1, false, true)
	case ".ascii":
		return a.data(args, 1, false, true)
	case ".asciz", ".string":
		return a.data(args, 1, true, true)
	case "dw", ".hword", ".short":
		return a.data(args, 2, false, false)
	case "dd", ".word", ".long", ".float":
		return a.data(args, 4, false, false)
	case "dq", ".quad", ".xword", ".double":
		return a.data(args, 8, false, false)
	case "resb", ".space", ".zero", ".skip":
		return a.reserve(args, 1)
	case "resw":
		return a.reserve(args, 2)
	case "resd":
		return a.reserve(args, 4)
	case "resq":
		return a.reserve(args, 8)
	case "incbin":
		if len(args) != 1 || args[0].k != tStr {
			return fmt.Errorf("write: incbin \"file\"")
		}
		b, err := a.opt.Read(relTo(s.src.file, args[0].s))
		if err != nil {
			return err
		}
		return a.emit(b...)
	}
	if a.sec == secBSS {
		return fmt.Errorf("instructions cannot live in .bss")
	}
	var b []byte
	var err error
	if a.opt.Target.Arch == "x64" {
		b, err = a.x64(s)
	} else {
		if a.lc()%4 != 0 {
			return fmt.Errorf("instruction is not 4-byte aligned; put `.align 2` before it")
		}
		b, err = a.arm64(s)
	}
	if err != nil {
		return err
	}
	s.lastLen = len(b)
	return a.emit(b...)
}

func (a *assembler) extern(args []token) error {
	p := splitComma(args)
	if len(p) < 1 || len(p) > 2 || len(p[0]) != 1 || p[0][0].k != tIdent || len(p) == 2 && (len(p[1]) != 1 || p[1][0].k != tStr) {
		return fmt.Errorf("write: extern name, \"library\"")
	}
	imp := importSym{name: p[0][0].s}
	switch a.opt.Target.OS {
	case "macos":
		imp.lib = "/usr/lib/libSystem.B.dylib"
	case "windows":
		imp.lib = "kernel32.dll"
	default:
		return fmt.Errorf("extern is only available for macOS and Windows; on Linux, speak to the kernel directly")
	}
	if len(p) == 2 {
		imp.lib = p[1][0].s
	}
	if _, ok := a.impIdx[imp.name]; !ok {
		a.impIdx[imp.name] = len(a.imps)
		a.imps = append(a.imps, imp)
	}
	return nil
}

func alignUp(v, n uint64) uint64 { return (v + n - 1) &^ (n - 1) }

// layout assigns section addresses given last pass's sizes.
func (a *assembler) layout(size [numSec]int64) {
	al := func(i int) uint64 { return uint64(a.align[i]) }
	n := func(i int) uint64 { return uint64(size[i]) }
	switch a.opt.Target.OS {
	case "bin":
		at := uint64(a.org)
		for i := range a.bases {
			at = alignUp(at, al(i))
			if i == secText {
				at = uint64(a.org)
			}
			a.bases[i] = at
			at += n(i)
		}
	case "linux":
		a.layoutELF(n, al)
	case "macos":
		a.layoutMachO(n)
	case "windows":
		a.layoutPE(n)
	}
}

func (a *assembler) writeBin() ([]byte, error) {
	var out []byte
	for i := 0; i < secBSS; i++ {
		if len(a.secs[i]) == 0 {
			continue
		}
		off := a.bases[i] - uint64(a.org)
		out = append(out, make([]byte, off-uint64(len(out)))...)
		out = append(out, a.secs[i]...)
	}
	return out, nil
}
