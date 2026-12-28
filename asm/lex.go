package asm

import (
	"fmt"
	"math/bits"
	"strconv"
	"strings"
)

type tokKind int

const (
	tIdent tokKind = iota
	tInt
	tFloat
	tStr
	tPunct
	tParam  // %1 inside a macro
	tMLocal // %%name inside a macro
)

type token struct {
	k    tokKind
	s    string
	n    int64
	f    float64
	char bool // single-quoted: usable as a number
}

func isIdentStart(c byte) bool {
	return c == '_' || c == '.' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= 0x80
}
func isDigit(c byte) bool { return c >= '0' && c <= '9' }
func isIdent(c byte) bool { return isIdentStart(c) || isDigit(c) || c == '$' || c == '?' }

// lexLine tokenizes one source line, dropping comments (; or //).
func lexLine(s string) ([]token, error) {
	var out []token
	i := 0
	for i < len(s) {
		c := s[i]
		switch {
		case c == ' ' || c == '\t' || c == '\r':
			i++
		case c == ';' || c == '/' && i+1 < len(s) && s[i+1] == '/':
			return out, nil
		case c == '"' || c == '\'' || c == '`':
			str, n, err := lexString(s[i:])
			if err != nil {
				return nil, err
			}
			t := token{k: tStr, s: str}
			if len(str) >= 1 && len(str) <= 8 {
				t.char = true
				for j := len(str) - 1; j >= 0; j-- {
					t.n = t.n<<8 | int64(str[j])
				}
			}
			out = append(out, t)
			i += n
		case c == '%' && i+1 < len(s) && s[i+1] == '%':
			j := i + 2
			for j < len(s) && isIdent(s[j]) {
				j++
			}
			out = append(out, token{k: tMLocal, s: s[i+2 : j]})
			i = j
		case c == '%' && i+1 < len(s) && isDigit(s[i+1]):
			j := i + 1
			for j < len(s) && isDigit(s[j]) {
				j++
			}
			n, _ := strconv.Atoi(s[i+1 : j])
			// %1_end pastes a suffix onto the argument.
			e := j
			for e < len(s) && isIdent(s[e]) {
				e++
			}
			out = append(out, token{k: tParam, n: int64(n), s: s[j:e]})
			i = e
		case isDigit(c):
			t, n, err := lexNumber(s[i:])
			if err != nil {
				return nil, err
			}
			out = append(out, t)
			i += n
		case isIdentStart(c):
			j := i + 1
			for j < len(s) && isIdent(s[j]) {
				j++
			}
			out = append(out, token{k: tIdent, s: s[i:j]})
			i = j
		default:
			if i+1 < len(s) {
				switch p := s[i : i+2]; p {
				case "<<", ">>", "==", "!=", "<=", ">=", "&&", "||", "$$":
					out = append(out, token{k: tPunct, s: p})
					i += 2
					continue
				}
			}
			if !strings.ContainsRune("+-*/%()[]{},:#!~&|^<>=$@", rune(c)) {
				return nil, fmt.Errorf("the character %q means nothing here", c)
			}
			out = append(out, token{k: tPunct, s: string(c)})
			i++
		}
	}
	return out, nil
}

func lexString(s string) (string, int, error) {
	q := s[0]
	var b strings.Builder
	for i := 1; i < len(s); i++ {
		c := s[i]
		if c == q {
			return b.String(), i + 1, nil
		}
		if c != '\\' || q == '\'' && !(i+2 < len(s) && s[i+2] == '\'') {
			b.WriteByte(c)
			continue
		}
		i++
		if i >= len(s) {
			break
		}
		switch s[i] {
		case 'n':
			b.WriteByte('\n')
		case 'r':
			b.WriteByte('\r')
		case 't':
			b.WriteByte('\t')
		case '0':
			b.WriteByte(0)
		case 'e':
			b.WriteByte(27)
		case 'a':
			b.WriteByte(7)
		case 'b':
			b.WriteByte(8)
		case 'x':
			if i+2 >= len(s) {
				return "", 0, fmt.Errorf("\\x needs two hex digits")
			}
			v, err := strconv.ParseUint(s[i+1:i+3], 16, 8)
			if err != nil {
				return "", 0, fmt.Errorf("\\x needs two hex digits")
			}
			b.WriteByte(byte(v))
			i += 2
		case '\\', '\'', '"', '`':
			b.WriteByte(s[i])
		default:
			return "", 0, fmt.Errorf("unknown escape \\%c", s[i])
		}
	}
	return "", 0, fmt.Errorf("unterminated string")
}

func lexNumber(s string) (token, int, error) {
	j := 0
	for j < len(s) && (isDigit(s[j]) || s[j] == '_' || s[j] >= 'a' && s[j] <= 'z' || s[j] >= 'A' && s[j] <= 'Z') {
		j++
	}
	hex := len(s) > 1 && s[0] == '0' && (s[1] == 'x' || s[1] == 'X')
	if j < len(s) && s[j] == '.' && !hex && j+1 < len(s) && isDigit(s[j+1]) {
		j++
		for j < len(s) && (isDigit(s[j]) || s[j] == 'e' || s[j] == 'E' || (s[j] == '-' || s[j] == '+') && (s[j-1] == 'e' || s[j-1] == 'E')) {
			j++
		}
		f, err := strconv.ParseFloat(s[:j], 64)
		if err != nil {
			return token{}, 0, fmt.Errorf("bad number %q", s[:j])
		}
		return token{k: tFloat, f: f}, j, nil
	}
	raw := s[:j]
	d := strings.ToLower(strings.ReplaceAll(raw, "_", ""))
	base := 10
	switch {
	case strings.HasPrefix(d, "0x"):
		d, base = d[2:], 16
	case strings.HasSuffix(d, "h"):
		d, base = d[:len(d)-1], 16
	case strings.HasPrefix(d, "0b") && len(d) > 2:
		d, base = d[2:], 2
	case strings.HasPrefix(d, "0o"):
		d, base = d[2:], 8
	case strings.HasSuffix(d, "b"):
		d, base = d[:len(d)-1], 2
	}
	v, err := strconv.ParseUint(d, base, 64)
	if err != nil {
		return token{}, 0, fmt.Errorf("bad number %q", raw)
	}
	return token{k: tInt, n: int64(v)}, j, nil
}

// Value is the result of an expression. Rel counts how many section-relative
// addresses it contains: 0 is a plain number, 1 is an address.
type Value struct {
	V     int64
	Rel   int
	Undef bool
}

type exprParser struct {
	toks   []token
	i      int
	lookup func(string) (Value, error)
	here   func() (Value, error) // $
	base   func() (Value, error) // $$
}

func (p *exprParser) peek(s string) bool {
	return p.i < len(p.toks) && p.toks[p.i].k == tPunct && p.toks[p.i].s == s
}
func (p *exprParser) accept(s string) bool {
	if p.peek(s) {
		p.i++
		return true
	}
	return false
}

var precedence = map[string]int{
	"||": 1, "&&": 2, "|": 3, "^": 4, "&": 5, "==": 6, "!=": 6, "<": 7, "<=": 7, ">": 7, ">=": 7,
	"<<": 8, ">>": 8, "+": 9, "-": 9, "*": 10, "/": 10, "%": 10,
}

func (p *exprParser) expr(min int) (Value, error) {
	l, err := p.unary()
	if err != nil {
		return l, err
	}
	for p.i < len(p.toks) {
		t := p.toks[p.i]
		if t.k == tParam { // "a %2" outside a macro is a modulo
			t = token{k: tPunct, s: "%"}
		}
		pr := precedence[t.s]
		if t.k != tPunct || pr == 0 || pr < min {
			break
		}
		if p.toks[p.i].k == tParam {
			p.toks = append([]token{}, p.toks...)
			p.toks[p.i] = token{k: tInt, n: p.toks[p.i].n}
		} else {
			p.i++
		}
		r, err := p.expr(pr + 1)
		if err != nil {
			return r, err
		}
		if l, err = binop(t.s, l, r); err != nil {
			return l, err
		}
	}
	return l, nil
}

func b2i(b bool) int64 {
	if b {
		return 1
	}
	return 0
}

func binop(op string, l, r Value) (Value, error) {
	o := Value{Undef: l.Undef || r.Undef}
	switch op {
	case "+":
		o.V, o.Rel = l.V+r.V, l.Rel+r.Rel
		return o, nil
	case "-":
		o.V, o.Rel = l.V-r.V, l.Rel-r.Rel
		return o, nil
	}
	cmp := precedence[op] == 6 || precedence[op] == 7
	if !o.Undef && !(cmp && l.Rel == r.Rel) && (l.Rel != 0 || r.Rel != 0) {
		return o, fmt.Errorf("cannot apply %q to an address; only + and - work on labels", op)
	}
	switch op {
	case "||":
		o.V = b2i(l.V != 0 || r.V != 0)
	case "&&":
		o.V = b2i(l.V != 0 && r.V != 0)
	case "|":
		o.V = l.V | r.V
	case "^":
		o.V = l.V ^ r.V
	case "&":
		o.V = l.V & r.V
	case "==":
		o.V = b2i(l.V == r.V)
	case "!=":
		o.V = b2i(l.V != r.V)
	case "<":
		o.V = b2i(l.V < r.V)
	case "<=":
		o.V = b2i(l.V <= r.V)
	case ">":
		o.V = b2i(l.V > r.V)
	case ">=":
		o.V = b2i(l.V >= r.V)
	case "<<":
		o.V = l.V << (uint64(r.V) & 127)
	case ">>":
		o.V = int64(uint64(l.V) >> (uint64(r.V) & 127))
	case "*":
		o.V = l.V * r.V
	case "/", "%":
		if r.V == 0 {
			if o.Undef {
				return o, nil
			}
			return o, fmt.Errorf("division by zero")
		}
		if op == "/" {
			o.V = l.V / r.V
		} else {
			o.V = l.V % r.V
		}
	}
	return o, nil
}

func (p *exprParser) unary() (Value, error) {
	if p.i >= len(p.toks) {
		return Value{}, fmt.Errorf("expected a value, found the end of the line")
	}
	t := p.toks[p.i]
	p.i++
	switch t.k {
	case tInt:
		return Value{V: t.n}, nil
	case tStr:
		if !t.char {
			return Value{}, fmt.Errorf("a string longer than 8 bytes cannot be used as a number")
		}
		return Value{V: t.n}, nil
	case tFloat:
		return Value{}, fmt.Errorf("a floating-point constant is not allowed here")
	case tIdent:
		return p.lookup(t.s)
	case tPunct:
		switch t.s {
		case "$":
			return p.here()
		case "$$":
			return p.base()
		case "(":
			v, err := p.expr(1)
			if err != nil {
				return v, err
			}
			if !p.accept(")") {
				return v, fmt.Errorf("missing )")
			}
			return v, nil
		case "-", "+", "~", "!":
			v, err := p.unary()
			if err != nil || t.s == "+" {
				return v, err
			}
			if t.s == "-" {
				v.V, v.Rel = -v.V, -v.Rel
				return v, nil
			}
			if v.Rel != 0 {
				return v, fmt.Errorf("cannot apply %q to an address", t.s)
			}
			if t.s == "~" {
				v.V = ^v.V
			} else {
				v.V = b2i(v.V == 0)
			}
			return v, nil
		}
	}
	return Value{}, fmt.Errorf("unexpected %s", t)
}

func (t token) String() string {
	switch t.k {
	case tInt:
		return fmt.Sprint(t.n)
	case tFloat:
		return fmt.Sprint(t.f)
	case tStr:
		return strconv.Quote(t.s)
	case tParam:
		return fmt.Sprintf("%%%d", t.n)
	case tMLocal:
		return "%%" + t.s
	}
	return "\"" + t.s + "\""
}

// splitComma splits tokens on top-level commas.
func splitComma(ts []token) [][]token {
	if len(ts) == 0 {
		return nil
	}
	var out [][]token
	depth, start := 0, 0
	for i, t := range ts {
		if t.k != tPunct {
			continue
		}
		switch t.s {
		case "(", "[", "{":
			depth++
		case ")", "]", "}":
			depth--
		case ",":
			if depth == 0 {
				out = append(out, ts[start:i])
				start = i + 1
			}
		}
	}
	return append(out, ts[start:])
}

func isPow2(v int64) bool { return v > 0 && bits.OnesCount64(uint64(v)) == 1 }
