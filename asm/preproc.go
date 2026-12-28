package asm

import (
	"fmt"
	"path/filepath"
	"strings"
)

// Error is a diagnostic tied to a source line.
type Error struct {
	File string `json:"file"`
	Line int    `json:"line"`
	Msg  string `json:"msg"`
}

func (e Error) Error() string { return fmt.Sprintf("%s:%d: %s", e.File, e.Line, e.Msg) }

type Errors []Error

func (e Errors) Error() string {
	var s []string
	for _, x := range e {
		s = append(s, x.Error())
	}
	return strings.Join(s, "\n")
}

type srcLine struct {
	file string
	line int
	text string // original text, for listings
	toks []token
	from bool // produced by a macro
}

type macro struct {
	name  string
	nargs int
	body  []srcLine
}

type preproc struct {
	read     func(string) ([]byte, error)
	defines  map[string][]token
	macros   map[string]*macro
	out      []srcLine
	errs     Errors
	uniq     int
	conds    []cond
	curMacro *macro
	rep      *srcRep
	inc      int
}

type srcRep struct {
	n     int64
	at    srcLine
	body  []srcLine
	depth int
}

type cond struct {
	active, taken, parent, sawElse bool
	at                             srcLine
}

func (p *preproc) fail(l srcLine, f string, a ...any) {
	if len(p.errs) < 50 {
		p.errs = append(p.errs, Error{l.file, l.line, fmt.Sprintf(f, a...)})
	}
}

func (p *preproc) file(name string, src string) {
	for i, text := range strings.Split(src, "\n") {
		l := srcLine{file: name, line: i + 1, text: strings.TrimRight(text, "\r")}
		p.raw(l)
	}
}

// raw handles a line of source text before it is tokenized.
func (p *preproc) raw(l srcLine) {
	t := strings.TrimSpace(l.text)
	if strings.HasPrefix(t, "%") && len(t) > 1 && t[1] != '%' && !isDigit(t[1]) {
		p.directive(l, t[1:])
		return
	}
	if !p.active() {
		return
	}
	toks, err := lexLine(l.text)
	if err != nil {
		p.fail(l, "%v", err)
		return
	}
	l.toks = toks
	p.feed(l)
}

func (p *preproc) active() bool { return len(p.conds) == 0 || p.conds[len(p.conds)-1].active }

func (p *preproc) feed(l srcLine) {
	if p.curMacro != nil {
		p.curMacro.body = append(p.curMacro.body, l)
		return
	}
	if p.rep != nil {
		p.rep.body = append(p.rep.body, l)
		return
	}
	p.expand(l, 0)
}

func (p *preproc) subst(ts []token) []token {
	for depth := 0; depth < 16; depth++ {
		hit := false
		var out []token
		for _, t := range ts {
			if t.k == tIdent {
				if d, ok := p.defines[t.s]; ok {
					out = append(out, d...)
					hit = true
					continue
				}
			}
			out = append(out, t)
		}
		ts = out
		if !hit {
			break
		}
	}
	return ts
}

func (p *preproc) expand(l srcLine, depth int) {
	if depth > 64 {
		p.fail(l, "macros nested too deeply (does one invoke itself?)")
		return
	}
	if len(l.toks) == 2 && l.toks[1].k == tPunct && l.toks[1].s == ":" {
		p.out = append(p.out, l)
		return
	}
	ts := p.subst(l.toks)
	head := 0
	if len(ts) >= 3 && ts[0].k == tIdent && ts[1].k == tPunct && ts[1].s == ":" {
		head = 2
	}
	if head < len(ts) && ts[head].k == tIdent {
		if m, ok := p.macros[strings.ToLower(ts[head].s)]; ok {
			if head == 2 {
				lab := l
				lab.toks = ts[:2]
				p.out = append(p.out, lab)
			}
			args := splitComma(ts[head+1:])
			if len(args) != m.nargs {
				p.fail(l, "macro %s takes %d argument(s), got %d", m.name, m.nargs, len(args))
				return
			}
			p.uniq++
			u := p.uniq
			for i, b := range m.body {
				var out []token
				for _, t := range b.toks {
					switch {
					case t.k == tParam && t.n >= 1 && int(t.n) <= len(args):
						out = append(out, args[t.n-1]...)
						if last := len(out) - 1; t.s != "" && len(args[t.n-1]) > 0 {
							if out[last].k != tIdent {
								p.fail(l, "cannot paste %q onto %s", t.s, out[last])
								return
							}
							out[last].s += t.s
						}
					case t.k == tMLocal:
						out = append(out, token{k: tIdent, s: fmt.Sprintf(".m%d_%s", u, t.s)})
					default:
						out = append(out, t)
					}
				}
				text := l.text
				if i > 0 {
					text = "  + " + strings.TrimSpace(b.text)
				}
				p.expand(srcLine{file: l.file, line: l.line, text: text, toks: out, from: true}, depth+1)
			}
			return
		}
	}
	l.toks = ts
	p.out = append(p.out, l)
}

func (p *preproc) evalConst(ts []token) (Value, error) {
	no := func() (Value, error) { return Value{}, fmt.Errorf("$ is not known during preprocessing") }
	e := exprParser{toks: p.subst(ts), here: no, base: no, lookup: func(s string) (Value, error) {
		return Value{}, fmt.Errorf("%q is not defined with %%define (labels are not known during preprocessing)", s)
	}}
	v, err := e.expr(1)
	if err == nil && e.i < len(e.toks) {
		err = fmt.Errorf("unexpected %s", e.toks[e.i])
	}
	return v, err
}

func (p *preproc) directive(l srcLine, t string) {
	word, rest, _ := strings.Cut(strings.ReplaceAll(t, "\t", " "), " ")
	word = strings.ToLower(word)
	if i := strings.IndexByte(word, ';'); i >= 0 {
		word, rest = word[:i], ""
	}
	toks, err := lexLine(rest)
	if err != nil {
		if p.active() {
			p.fail(l, "%v", err)
		}
		return
	}
	truth := func() bool {
		switch word {
		case "ifdef", "ifndef":
			if len(toks) != 1 || toks[0].k != tIdent {
				p.fail(l, "%%%s needs one name", word)
				return false
			}
			_, ok := p.defines[toks[0].s]
			return ok == (word == "ifdef")
		}
		v, err := p.evalConst(toks)
		if err != nil {
			p.fail(l, "%v", err)
		}
		return v.V != 0
	}
	switch word {
	case "if", "ifdef", "ifndef":
		c := cond{parent: p.active(), at: l}
		if c.parent {
			c.active = truth()
			c.taken = c.active
		}
		p.conds = append(p.conds, c)
		return
	case "elif", "else", "endif":
		if len(p.conds) == 0 {
			p.fail(l, "%%%s without %%if", word)
			return
		}
		c := &p.conds[len(p.conds)-1]
		if word == "endif" {
			p.conds = p.conds[:len(p.conds)-1]
			return
		}
		if c.sawElse {
			p.fail(l, "%%%s after %%else", word)
			return
		}
		c.sawElse = word == "else"
		c.active = c.parent && !c.taken && (word == "else" || truth())
		c.taken = c.taken || c.active
		return
	}
	if !p.active() {
		return
	}
	if p.curMacro != nil && word != "endmacro" {
		p.fail(l, "%%%s cannot appear inside a %%macro", word)
		return
	}
	switch word {
	case "define":
		if p.rep != nil {
			p.fail(l, "%%define cannot appear inside %%rep")
			return
		}
		if len(toks) < 1 || toks[0].k != tIdent {
			p.fail(l, "%%define needs a name")
			return
		}
		p.defines[toks[0].s] = p.subst(toks[1:])
	case "undef":
		if len(toks) == 1 {
			delete(p.defines, toks[0].s)
		}
	case "macro":
		if len(toks) < 1 || toks[0].k != tIdent || len(toks) == 2 && toks[1].k != tInt || len(toks) > 2 {
			p.fail(l, "write %%macro name count")
			return
		}
		m := &macro{name: toks[0].s}
		if len(toks) == 2 {
			m.nargs = int(toks[1].n)
		}
		p.curMacro = m
	case "endmacro":
		if p.curMacro == nil {
			p.fail(l, "%%endmacro without %%macro")
			return
		}
		p.macros[strings.ToLower(p.curMacro.name)] = p.curMacro
		p.curMacro = nil
	case "rep":
		if p.rep != nil {
			p.fail(l, "%%rep cannot be nested")
			return
		}
		v, err := p.evalConst(toks)
		if err != nil {
			p.fail(l, "%v", err)
		}
		if v.V < 0 || v.V > 65536 {
			p.fail(l, "%%rep count must be between 0 and 65536")
			v.V = 0
		}
		p.rep = &srcRep{n: v.V, at: l}
	case "endrep":
		if p.rep == nil {
			p.fail(l, "%%endrep without %%rep")
			return
		}
		r := p.rep
		p.rep = nil
		for i := int64(0); i < r.n && len(p.out) < 2_000_000; i++ {
			for _, b := range r.body {
				p.expand(b, 0)
			}
		}
	case "include":
		if len(toks) != 1 || toks[0].k != tStr {
			p.fail(l, "write %%include \"file\"")
			return
		}
		if p.inc > 32 {
			p.fail(l, "%%include nested too deeply")
			return
		}
		path := relTo(l.file, toks[0].s)
		b, err := p.read(path)
		if err != nil {
			p.fail(l, "%v", err)
			return
		}
		p.inc++
		p.file(path, string(b))
		p.inc--
	case "error":
		p.fail(l, "%s", strings.Trim(strings.TrimSpace(rest), "\""))
	default:
		p.fail(l, "unknown preprocessor directive %%%s", word)
	}
}

func relTo(file, name string) string {
	if filepath.IsAbs(name) {
		return name
	}
	return filepath.Join(filepath.Dir(file), name)
}
