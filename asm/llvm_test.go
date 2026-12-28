package asm

import (
	"bytes"
	"fmt"
	"os/exec"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// These tests compare every encoding with LLVM's assembler. They skip when
// llvm-mc is not installed (brew install llvm, apt install llvm).

func llvmMC(t *testing.T) string {
	for _, p := range []string{"llvm-mc", "/opt/homebrew/opt/llvm/bin/llvm-mc", "/usr/local/opt/llvm/bin/llvm-mc"} {
		if q, err := exec.LookPath(p); err == nil {
			return q
		}
	}
	t.Skip("llvm-mc not found")
	return ""
}

var encRe = regexp.MustCompile(`encoding: \[([^\]]*)\]`)

// llvmEncode returns one encoding per line, nil where LLVM rejects the line.
func llvmEncode(t *testing.T, mc string, lines []string, args ...string) [][]byte {
	out := make([][]byte, len(lines))
	todo := make([]int, len(lines))
	for i := range todo {
		todo[i] = i
	}
	for len(todo) > 0 {
		var in bytes.Buffer
		for _, i := range todo {
			fmt.Fprintln(&in, lines[i])
		}
		cmd := exec.Command(mc, append(args, "-show-encoding")...)
		cmd.Stdin = &in
		var so, se bytes.Buffer
		cmd.Stdout, cmd.Stderr = &so, &se
		err := cmd.Run()
		bad := map[int]bool{}
		for _, m := range regexp.MustCompile(`(?m)^<stdin>:(\d+):\d+: error`).FindAllStringSubmatch(se.String(), -1) {
			var n int
			fmt.Sscan(m[1], &n)
			bad[n-1] = true
		}
		if err != nil && len(bad) == 0 {
			t.Fatalf("llvm-mc: %v\n%s", err, se.String())
		}
		if len(bad) > 0 {
			var keep []int
			for k, i := range todo {
				if !bad[k] {
					keep = append(keep, i)
				}
			}
			todo = keep
			continue
		}
		ms := encRe.FindAllStringSubmatch(so.String(), -1)
		if len(ms) != len(todo) {
			t.Fatalf("llvm-mc gave %d encodings for %d lines", len(ms), len(todo))
		}
		for k, i := range todo {
			for _, h := range strings.Split(ms[k][1], ",") {
				var b byte
				fmt.Sscanf(strings.TrimSpace(h), "0x%x", &b)
				out[i] = append(out[i], b)
			}
		}
		break
	}
	return out
}

func disasm(t *testing.T, mc string, bs [][]byte, args ...string) []string {
	out := make([]string, len(bs))
	for i, b := range bs {
		cmd := exec.Command(mc, append(args, "--disassemble")...)
		cmd.Stdin = strings.NewReader(fmt.Sprintf("% #x\n", b))
		o, _ := cmd.CombinedOutput()
		out[i] = strings.Join(strings.Fields(strings.ReplaceAll(string(o), ".text", "")), " ")
	}
	return out
}

func encodeOne(line, arch string) ([]byte, error) {
	r, err := Assemble("t", line, Options{Target: Target{"bin", arch}})
	if err != nil {
		return nil, err
	}
	return r.Binary, nil
}

func compare(t *testing.T, lines []string, arch string, llvm [][]byte, mc string, args ...string) {
	var ours, theirs [][]byte
	var which []string
	same, rejected := 0, 0
	for i, l := range lines {
		b, err := encodeOne(l, arch)
		switch {
		case llvm[i] == nil && err == nil:
			rejected++
			t.Logf("LLVM rejects, we accept: %s -> % x", l, b)
		case llvm[i] == nil:
		case err != nil:
			t.Errorf("LLVM accepts, we reject: %s: %v", l, err)
		case bytes.Equal(b, llvm[i]):
			same++
		default:
			ours, theirs, which = append(ours, b), append(theirs, llvm[i]), append(which, l)
		}
	}
	d1, d2 := disasm(t, mc, ours, args...), disasm(t, mc, theirs, args...)
	alt := 0
	for i := range which {
		if d1[i] == d2[i] || arch == "x64" && (equivalentMov(which[i], d1[i]) || strings.HasPrefix(which[i], "xchg ")) {
			alt++
			continue
		}
		t.Errorf("%s\n   ours % x = %s\n   llvm % x = %s", which[i], ours[i], d1[i], theirs[i], d2[i])
	}
	t.Logf("%s: %d lines, %d identical, %d equivalent encodings, %d only we accept", arch, len(lines), same, alt, rejected)
}

// mov r64, small is encoded as mov r32, which zero-extends to the same value.
func equivalentMov(line, dis string) bool {
	return strings.HasPrefix(line, "mov r") && strings.HasPrefix(dis, "mov") && strings.Contains(line, ", 0x12345")
}

func TestX64AgainstLLVM(t *testing.T) {
	mc := llvmMC(t)
	samples := map[string][]string{
		"r8": {"al", "bl", "sil", "r9b", "ah"}, "r16": {"cx", "r10w"}, "r32": {"eax", "edx", "r11d"}, "r64": {"rax", "rbx", "r12", "r15"},
		"xmm": {"xmm1", "xmm9"}, "imm8": {"5", "0x7f"}, "imm8s": {"3", "-7"}, "imm16": {"0x1234"}, "imm32": {"0x12345678"},
		"imm32s": {"0x12345678", "-0x12345678"}, "imm32z": {"0x12345678"}, "imm64": {"0x1122334455667788"}, "1": {"1"},
		"al": {"al"}, "ax": {"ax"}, "eax": {"eax"}, "rax": {"rax"}, "cl": {"cl"}, "dx": {"dx"}, "fs": {"fs"}, "gs": {"gs"},
	}
	mems := []string{"[rax]", "[rbp]", "[r13]", "[rsp]", "[r12 + 8]", "[rbx + rcx*4 + 0x40]", "[r8 + r9*8 - 0x1000]", "[rdi*2 + 16]", "[rbp + rsi]", "[0x1000]", "[gs:0x60]"}
	name := map[int]string{1: "byte", 2: "word", 4: "dword", 8: "qword", 16: "xmmword"}
	exp := func(p string) []string {
		p = strings.TrimSuffix(p, "!")
		if s, ok := samples[p]; ok {
			return s
		}
		var out []string
		mem := func(n int) {
			for _, m := range mems {
				if n == 0 {
					out = append(out, m)
				} else {
					out = append(out, name[n]+" ptr "+m)
				}
			}
		}
		if p == "m" {
			mem(0)
		} else if a, _, ok := strings.Cut(p, "/"); ok {
			out = append(out, samples[a]...)
			mem(patSize(p))
		} else if p[0] == 'm' {
			mem(patSize(p))
		} else if strings.HasPrefix(p, "rm") {
			out = append(out, samples["r"+p[2:]]...)
			mem(patSize(p))
		}
		return out
	}
	seen := map[string]bool{}
	var lines []string
	var names []string
	for n := range x64Table {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		for _, tm := range x64Table[n] {
			if strings.Contains(tm.text, "rel") {
				continue
			}
			combos := []string{""}
			for i, p := range tm.ops {
				var next []string
				for _, c := range combos {
					for _, o := range exp(p) {
						if i > 0 {
							o = c + ", " + o
						}
						next = append(next, o)
					}
				}
				combos = next
			}
			for _, c := range combos {
				l := strings.TrimSpace(n + " " + c)
				if !seen[l] {
					seen[l] = true
					lines = append(lines, l)
				}
			}
		}
	}
	args := []string{"-triple=x86_64", "-x86-asm-syntax=intel", "-output-asm-variant=1", "-mattr=+sse4.2,+popcnt,+lzcnt,+bmi,+rdrnd,+rdseed,+cx16,+movbe,+crc32"}
	// LLVM spells segment overrides gs:[x].
	ll := make([]string, len(lines))
	for i, l := range lines {
		ll[i] = strings.ReplaceAll(l, "[gs:0x60]", "gs:[0x60]")
	}
	compare(t, lines, "x64", llvmEncode(t, mc, ll, args...), mc, args...)
}

func TestARM64AgainstLLVM(t *testing.T) {
	mc := llvmMC(t)
	var lines []string
	add := func(f string, sets ...string) {
		c := []string{f}
		for _, s := range sets {
			var n []string
			for _, l := range c {
				for _, v := range strings.Split(s, "|") {
					n = append(n, strings.Replace(l, "@", v, 1))
				}
			}
			c = n
		}
		lines = append(lines, c...)
	}
	xs := "x0|x9|x30|xzr"
	cc := "eq|ne|hs|lo|mi|pl|vs|vc|hi|ls|ge|lt|gt|le"
	for _, op := range []string{"add", "sub", "adds", "subs"} {
		add(op+" @, @, @", xs, "x1|x17", "x2|x29|xzr")
		add(op+" w3, w4, @", "w5|#0|#17|#4095|#4096|#0xfff000|-1|w6, lsl #3|w6, asr #31|w6, lsr #1|w6, uxtb|w6, sxtw #2|w6, uxth #4")
		add(op+" x3, @, @", "x4|sp", "x5|#1|#8, lsl #12|x6, lsl #3|w6, uxtw|w6, sxtw #3|x6, sxtx #2")
	}
	add("@ sp, sp, @", "add|sub", "#32|x3|x4, lsl #2")
	add("@ @", "cmp|cmn|tst", "x1, x2|w1, w2|x1, #1|w9, #0xff|x3, x4, lsl #4")
	add("cmp @, @", "sp", "#16|x2")
	add("@ @", "neg|negs|mvn", "x1, x2|w1, w2|x1, x2, lsl #5")
	for _, op := range []string{"and", "orr", "eor", "ands", "bic", "orn", "eon", "bics"} {
		add(op+" x1, x2, @", "x3|x3, ror #7|x3, lsl #63")
		add(op+" w1, w2, @", "w3|w3, asr #9")
	}
	add("@ x1, x2, @", "and|orr|eor|ands", "#1|#0xff|#0xff00|#0x5555555555555555|#0xfffffffffffffffe|#0x3333333333333333|#0x7ffffffffffffff0|#0xf0f0f0f0f0f0f0f0|#0x8000000000000001|#0xffff0000ffff0000")
	add("@ w1, w2, @", "and|orr|eor", "#1|#0xff|#0x80000001|#0xfffffffe|#0xf0f0f0f0|#0x0ff00000")
	add("and sp, x2, #0xfffffffffffffff0")
	add("mov @, @", "x1", "x2|sp|#0|#1|#65535|#65536|#-1|#-2|#0xffffffffffff1234|#0xff00ff00ff00ff00|#0x1234000000000000")
	add("mov @, @", "w1", "w2|#0|#5|#-1|#0x10000|#0xffff1234|#0xff00ff")
	add("mov sp, x3")
	add("@ x1, #0x1234@", "movz|movk|movn", "|, lsl #16|, lsl #32|, lsl #48")
	add("@ w1, #7@", "movz|movk|movn", "|, lsl #16")
	add("@ x1, x2, @", "lsl|lsr|asr|ror", "x3|#0|#1|#33|#63")
	add("@ w1, w2, @", "lsl|lsr|asr|ror", "w3|#0|#1|#31")
	add("@ x1, x2, @", "ubfx|sbfx|ubfiz|sbfiz|bfi|bfxil", "#3, #5|#0, #64|#63, #1")
	add("@ w1, w2, @", "ubfx|sbfx|ubfiz|sbfiz|bfi|bfxil", "#3, #5|#31, #1")
	add("@ x1, x2, #4, #9", "ubfm|sbfm|bfm")
	add("extr @", "x1, x2, x3, #7|w1, w2, w3, #31")
	add("@ w1, w2", "uxtb|uxth|sxtb|sxth")
	add("@ x1, w2", "sxtb|sxth|sxtw")
	add("@ @", "adc|adcs|sbc|sbcs|udiv|sdiv|mul|mneg", "x1, x2, x3|w1, w2, w3")
	add("@ @", "madd|msub", "x1, x2, x3, x4|w1, w2, w3, w4")
	add("@ x1, w2, w3", "smull|umull")
	add("@ x1, w2, w3, x4", "smaddl|umaddl|smsubl|umsubl")
	add("@ x1, x2, x3", "smulh|umulh")
	add("ngc x1, x2")
	add("@ x1, x2, x3, @", "csel|csinc|csinv|csneg", cc)
	add("@ w1, @", "cset|csetm", cc)
	add("@ x1, x2, @", "cinc|cinv|cneg", cc)
	add("@ @, #5, @", "ccmp|ccmn", "x1, x2|w1, #31|x1, #0", "eq|lt|al")
	add("@ @", "clz|cls|rbit|rev|rev16", "x1, x2|w1, w2")
	add("rev32 x1, x2")
	add("@ w1, w2, w3", "crc32b|crc32h|crc32w")
	add("crc32x w1, w2, x3")
	add("@", "nop|yield|wfe|wfi|sev|isb|ret|ret x3|br x9|blr x9|eret|svc #0|svc #0x80|brk #1|hvc #2|smc #3|hlt #4|clrex|paciasp|autiasp|dmb ish|dmb sy|dsb st|dsb ishld|dmb osh")
	add("mrs x1, @", "nzcv|fpcr|cntvct_el0|cntfrq_el0|tpidr_el0|midr_el1|currentel|ctr_el0|sp_el0|esr_el1|s3_3_c14_c0_2")
	add("msr @, x1", "nzcv|fpcr|tpidr_el0|vbar_el1|ttbr0_el1")
	mem := "[x2]|[sp]|[x2, #1]|[x2, #8]|[x2, #16]|[x2, #-7]|[x2, #255]|[x2, #4080]|[x2, #16]!|[x2, #-16]!|[x2], #8|[x2], #-256|[x2, x3]|[x2, w3, uxtw]|[x2, w3, sxtw]|[x2, x3, sxtx]"
	for _, r := range []string{"ldr x1", "str x1", "ldr w1", "str w1", "ldrb w1", "strb w1", "ldrh w1", "strh w1", "ldrsb x1", "ldrsb w1", "ldrsh x1", "ldrsh w1", "ldrsw x1",
		"ldr b1", "str b1", "ldr h1", "ldr s1", "str s1", "ldr d1", "str d1", "ldr q1", "str q1"} {
		add(r+", @", mem)
	}
	add("@ x1, [x2, @]", "ldr|str", "x3, lsl #3|w3, uxtw #3|w3, sxtw #3|x3, sxtx #3|#32760")
	add("ldr q1, [x2, @]", "x3, lsl #4|#65520")
	add("@, [x2, #-3]", "ldur x1|stur x1|ldur w1|ldurb w1|sturb w1|ldurh w1|sturh w1|ldursw x1|ldur q3|stur d3|ldur x1")
	add("@ x1, x2, @", "ldp|stp", "[sp]|[sp, #16]|[sp, #-512]|[sp, #504]|[sp, #-16]!|[sp], #16")
	add("@ @, [x5, #32]", "ldp|stp|ldnp|stnp", "w1, w2|s1, s2|d1, d2|q1, q2|x1, x2")
	add("ldpsw x1, x2, [x3, #4]")
	add("@ @, [x5]", "ldxr|ldaxr|ldar|stlr", "x1|w1")
	add("@ w1, [x5]", "ldxrb|ldaxrb|ldarb|stlrb|ldxrh|ldarh|stlrh")
	add("@ w7, @, [x5]", "stxr|stlxr", "x1|w1")
	add("@ w7, w1, [x5]", "stxrb|stlxrb|stxrh")
	add("@@ @, [x5]", "ldadd|ldclr|ldeor|ldset|swp|cas", "|a|l|al", "x1, x2|w1, w2")
	add("@ w1, w2, [x3]", "ldaddb|ldaddalb|swpalh|casab|cash")
	add("prfm @, [x1, #8]", "pldl1keep|pldl2strm|pstl1keep|pldl3strm")
	add("@ @", "fadd|fsub|fmul|fdiv|fmax|fmin|fmaxnm|fminnm|fnmul", "s1, s2, s3|d1, d2, d3")
	add("@ @", "fmov|fabs|fneg|fsqrt|frintn|frintp|frintm|frintz|frinta|frintx|frinti|fcmp|fcmpe", "s1, s2|d1, d2")
	add("@ @", "fmadd|fmsub|fnmadd|fnmsub", "s1, s2, s3, s4|d1, d2, d3, d4")
	add("fmov @, @", "s1|d1", "#1.0|#-1.0|#0.5|#2.0|#0.125|#31.0|#-0.25|#10.0|#1.9375")
	add("fmov @", "x1, d2|d2, x1|w1, s2|s2, w1|d1, xzr")
	add("@ d1, #0.0", "fcmp|fcmpe")
	add("fcsel d1, d2, d3, @", "gt|eq")
	add("fcvt @", "s1, d2|d1, s2|h1, s2|s1, h2|d1, h2|h1, d2")
	add("@ @", "scvtf|ucvtf", "s1, w2|s1, x2|d1, w2|d1, x2")
	add("@ @", "fcvtzs|fcvtzu|fcvtns|fcvtps|fcvtms|fcvtas|fcvtau", "w1, s2|x1, s2|w1, d2|x1, d2")
	ar := "8b|16b|4h|8h|2s|4s|2d"
	for _, a := range strings.Split(ar, "|") {
		v := fmt.Sprintf("v1.%s, v2.%s, v31.%s", a, a, a)
		add("@ "+v, "add|sub|mul|mla|mls|cmgt|cmge|cmhi|cmhs|cmeq|cmtst|smax|smin|umax|umin|sshl|ushl|sqadd|uqadd|sqsub|uqsub|addp|uabd|sabd|and|bic|orr|orn|eor|bsl|bit|bif")
		add("@ "+v, "fadd|fsub|fmul|fdiv|fmla|fmls|fmax|fmin|fmaxnm|fminnm|faddp|fcmeq|fcmge|fcmgt|fabd")
		v2 := fmt.Sprintf("v1.%s, v2.%s", a, a)
		add("@ "+v2, "neg|abs|fneg|fabs|fsqrt|scvtf|ucvtf|fcvtzs|fcvtzu|frecpe|frsqrte|not|mvn|cnt|mov")
		add("@ "+v2+", #@", "shl|sshr|ushr", "0|1|7|8|15|31|32|63|64")
		add("dup v1."+a+", @", "w2|x2|v3.b[15]|v3.h[2]|v3.s[3]|v3.d[1]")
		add("movi v1."+a+", @", "#0|#1|#255|#0xff00ff00ff00ff00")
		add("addv @, v2."+a, "b1|h1|s1")
		for _, l := range []string{"{v1.A}", "{v1.A, v2.A}", "{v30.A, v31.A, v0.A}", "{v1.A-v4.A}"} {
			add("@ "+strings.ReplaceAll(l, "A", a)+", [x3]@", "ld1|st1", "|, #8|, #16|, #32|, #48|, #64|, x5")
		}
	}
	add("mov @", "v1.b[3], w2|v1.s[1], w2|v1.d[1], x2|w1, v2.s[3]|x1, v2.d[1]")
	add("umov w1, @", "v2.b[7]|v2.h[7]|v2.s[1]")
	args := []string{"-triple=aarch64", "-mattr=+lse,+crc,+rcpc,+el3"}
	// Multi-instruction constants are LLVM errors, and frame of :lo12: needs relocations; both are covered elsewhere.
	compare(t, lines, "arm64", llvmEncode(t, mc, lines, args...), mc, args...)
}
