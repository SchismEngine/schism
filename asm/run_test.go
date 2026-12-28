package asm

import (
	"bytes"
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
)

const testImage = "ubuntu:24.04"

// linuxRun executes a Linux binary here, or in Docker when not on Linux.
func linuxRun(t *testing.T, bin []byte, stdin string) string {
	dir := t.TempDir()
	p := filepath.Join(dir, "prog")
	// Start no other program while this one is open for writing: the newcomer
	// would inherit the open file, and Linux will not run a file in that state.
	syscall.ForkLock.RLock()
	err := os.WriteFile(p, bin, 0o755)
	syscall.ForkLock.RUnlock()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(p)
	if runtime.GOOS != "linux" {
		if exec.Command("docker", "image", "inspect", testImage).Run() != nil {
			t.Skip("needs Linux, or Docker with " + testImage)
		}
		cmd = exec.Command("docker", "run", "--rm", "-i", "--network", "none", "-v", dir+":/w:ro", testImage, "/w/prog")
	} else if m := binary.LittleEndian.Uint16(bin[18:]); (m == 183) != (runtime.GOARCH == "arm64") {
		t.Skip("other architecture")
	}
	cmd.Stdin = strings.NewReader(stdin)
	var out, errs bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errs
	if err := cmd.Run(); err != nil {
		t.Fatalf("%v\n%s\n%s", err, out.String(), errs.String())
	}
	return out.String()
}

func build(t *testing.T, file string, tg Target) []byte {
	src, err := os.ReadFile("../examples/" + file)
	if err != nil {
		t.Fatal(err)
	}
	r, err := Assemble(file, string(src), Options{Target: tg, Name: "test"})
	if err != nil {
		t.Fatal(err)
	}
	return r.Binary
}

func checkGame(t *testing.T, out string) {
	if !strings.HasPrefix(out, "THE PEAK\n") || !strings.Contains(out, "altitude> The Voice only understands numbers.") ||
		!regexp.MustCompile(`The Peak was at \d\d\n$|impressed\.\n$`).MatchString(out) {
		t.Errorf("unexpected game output:\n%s", out)
	}
}

// One pipe write delivers all guesses at once, so the game sees one line,
// then end of input: "x" is confusing, and then it is over.
const gameInput = "x\n"

func TestRunLinux(t *testing.T) {
	for _, a := range []string{"x64", "arm64"} {
		t.Run(a, func(t *testing.T) {
			if out := linuxRun(t, build(t, "hello."+a+".asm", Target{"linux", a}), ""); out != "The Voice says hello.\n" {
				t.Errorf("got %q", out)
			}
			checkGame(t, linuxRun(t, build(t, "peak."+a+".asm", Target{"linux", a}), gameInput))
		})
	}
}

func TestRunHost(t *testing.T) {
	os_ := map[string]string{"darwin": "macos", "windows": "windows", "linux": "linux"}[runtime.GOOS]
	a := map[string]string{"amd64": "x64", "arm64": "arm64"}[runtime.GOARCH]
	for _, f := range []string{"hello", "peak", "pointers"} {
		p := filepath.Join(t.TempDir(), f+".exe")
		var bin []byte
		if f == "pointers" {
			r, err := Assemble("p", pointerProgram(a), Options{Target: Target{os_, a}})
			if err != nil {
				t.Fatal(err)
			}
			bin = r.Binary
		} else {
			bin = build(t, f+"."+a+".asm", Target{os_, a})
		}
		os.WriteFile(p, bin, 0o755)
		cmd := exec.Command(p)
		cmd.Stdin = strings.NewReader(gameInput)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v\n%s", f, err, out)
		}
		switch f {
		case "hello":
			if string(out) != "The Voice says hello.\n" {
				t.Errorf("got %q", out)
			}
		case "peak":
			checkGame(t, string(out))
		case "pointers":
			if string(out) != "stored pointers work\n" {
				t.Errorf("got %q", out)
			}
		}
	}
}

// The Third Bourbon draws its last frame to stdout when built HEADLESS. Both
// versions must agree on every pixel and variable at every point of a game.
func TestBourbon(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("the game is for macOS")
	}
	keys, err := os.ReadFile("testdata/bourbon.keys")
	if err != nil {
		t.Fatal(err)
	}
	exe := map[string]string{}
	for _, a := range []string{"x64", "arm64"} {
		bourbon(t, Target{"macos", a}, "") // the real one must assemble too
		exe[a] = filepath.Join(t.TempDir(), "bourbon")
		os.WriteFile(exe[a], bourbon(t, Target{"macos", a}, "%define HEADLESS 1\n"), 0o755)
	}
	run := func(a string, n int) ([]byte, error) {
		cmd := exec.Command(exe[a])
		cmd.Stdin = bytes.NewReader(keys[:n])
		return cmd.Output()
	}
	const vars = 320*200*4 + 256*4
	states, drams := map[byte]bool{}, map[byte]bool{}
	for n := 0; n <= len(keys); n += 81 {
		x, err := run("x64", n)
		if err != nil {
			t.Skipf("cannot run x86-64 programs here: %v", err)
		}
		a, err := run("arm64", n)
		if err != nil {
			t.Skipf("cannot run ARM64 programs here: %v", err)
		}
		if len(a) < vars+40 || !bytes.Equal(x, a) {
			t.Fatalf("the versions differ after %d frames", n)
		}
		states[a[vars+8]], drams[a[vars+36]] = true, true
	}
	if len(states) != 3 || len(drams) != 6 {
		t.Errorf("the recorded game no longer visits every state: %v %v", states, drams)
	}
}

// pointerProgram prints through an address stored in .data, which only works
// if the loader slides it. On macOS it also calls an imported function.
func pointerProgram(arch string) string {
	if arch == "x64" {
		return `
%if MACOS
extern write
%elif WINDOWS
extern GetStdHandle
extern WriteFile
extern ExitProcess
%endif
section .data
text db "stored pointers work\n"
textlen equ $ - text
align 8
ptr dq text
section .text
_start:
%if MACOS
    push rbp
    mov edi, 1
    mov rsi, [ptr]
    mov edx, textlen
    call [write]
    pop rbp
    xor eax, eax
    ret
%elif WINDOWS
    sub rsp, 56
    mov ecx, -11
    call [GetStdHandle]
    mov rcx, rax
    mov rdx, [ptr]
    mov r8d, textlen
    lea r9, [rsp+40]
    mov qword [rsp+32], 0
    call [WriteFile]
    xor ecx, ecx
    call [ExitProcess]
%else
    mov eax, 1
    mov edi, 1
    mov rsi, [ptr]
    mov edx, textlen
    syscall
    mov eax, 60
    xor edi, edi
    syscall
%endif`
	}
	return `
%if MACOS
extern write
%elif WINDOWS
extern GetStdHandle
extern WriteFile
extern ExitProcess
%endif
%macro invoke 1
    adrp x8, %1
    ldr x8, [x8, :lo12:%1]
    blr x8
%endmacro
section .data
text: .ascii "stored pointers work\n"
textlen equ $ - text
.align 3
ptr: .quad text
section .text
_start:
%if MACOS
    stp x29, x30, [sp, #-16]!
    mov x0, #1
    adrp x1, ptr@PAGE
    ldr x1, [x1, ptr@PAGEOFF]
    mov x2, textlen
    invoke write
    mov x0, #0
    ldp x29, x30, [sp], #16
    ret
%elif WINDOWS
    sub sp, sp, #32
    mov w0, #-11
    invoke GetStdHandle
    ldr x1, ptr
    mov w2, #textlen
    add x3, sp, #16
    mov x4, #0
    invoke WriteFile
    mov w0, #0
    invoke ExitProcess
%else
    mov x0, #1
    ldr x1, ptr
    mov x2, #textlen
    mov x8, #64
    svc #0
    mov x0, #0
    mov x8, #93
    svc #0
%endif`
}

// Stand-ins for kernel32 that honor the Windows calling convention and
// scribble over every register it lets them destroy.
const stubsX64 = `
org 0x110000
start:      dq enter, GetStdHandle, ReadFile, WriteFile, ExitProcess
enter:      call qword [entry]
            ud2
clobber:    mov rcx, 0xbad
            mov rdx, rcx
            mov r8, rcx
            mov r9, rcx
            mov r10, rcx
            mov r11, rcx
            ret
aligned:    test spl, 15            ; inside a function called correctly
            jnz bad
            ret
GetStdHandle:
            call aligned
            lea eax, [rcx + 0x1000]
            jmp clobber
ReadFile:   call aligned
            cmp ecx, 0x1000 - 10
            jne bad
            push rdi
            push rsi
            push r9
            xor eax, eax
            jmp io
WriteFile:  call aligned
            cmp ecx, 0x1000 - 11
            jne bad
            cmp qword [rsp + 40], 0 ; lpOverlapped
            jne bad
            push rdi
            push rsi
            push r9
            mov eax, 1
io:         mov edi, eax
            mov rsi, rdx
            mov rdx, r8
            syscall
            pop r9
            pop rsi
            pop rdi
            mov [r9], eax
            mov eax, 1
            jmp clobber
ExitProcess:call aligned
            mov edi, ecx
            mov eax, 60
            syscall
bad:        mov edi, 99             ; an illegal instruction would hang under emulation
            mov eax, 60
            syscall
align 8
entry:      dq 0
`

const stubsARM64 = `
org 0x110000
start:      dq enter, GetStdHandle, ReadFile, WriteFile, ExitProcess
enter:      ldr x8, entry
            blr x8
            brk #1
clobber:    mov x1, #0xbad
            %rep 1
            mov x2, x1
            mov x3, x1
            mov x4, x1
            mov x5, x1
            mov x6, x1
            mov x7, x1
            mov x8, x1
            mov x9, x1
            mov x10, x1
            mov x16, x1
            mov x17, x1
            %endrep
            ret
GetStdHandle:
            add w0, w0, #0x1000
            b clobber
ReadFile:   cmp w0, #0x1000 - 10
            b.ne bad
            mov x8, #63
            mov x0, #0
            b io
WriteFile:  cmp w0, #0x1000 - 11
            b.ne bad
            cbnz x4, bad
            mov x8, #64
            mov x0, #1
io:         svc #0
            str w0, [x3]
            mov w0, #1
            b clobber
ExitProcess:mov x8, #93
            svc #0
bad:        brk #2
.align 3
entry:      dq 0
`

// libraries says where Windows really keeps each function.
var libraries = map[string]string{
	"GetStdHandle": "kernel32.dll", "ReadFile": "kernel32.dll", "WriteFile": "kernel32.dll", "ExitProcess": "kernel32.dll",
	"GetModuleHandleA": "kernel32.dll", "QueryPerformanceCounter": "kernel32.dll", "QueryPerformanceFrequency": "kernel32.dll", "Sleep": "kernel32.dll",
	"SetProcessDPIAware": "user32.dll", "GetDpiForSystem": "user32.dll", "LoadCursorA": "user32.dll", "RegisterClassExA": "user32.dll",
	"AdjustWindowRect": "user32.dll", "CreateWindowExA": "user32.dll", "DefWindowProcA": "user32.dll", "PostQuitMessage": "user32.dll",
	"PeekMessageA": "user32.dll", "DispatchMessageA": "user32.dll", "GetForegroundWindow": "user32.dll", "GetClientRect": "user32.dll", "GetDC": "user32.dll",
	"GetStockObject": "gdi32.dll", "SetStretchBltMode": "gdi32.dll", "StretchDIBits": "gdi32.dll",
	"PlaySoundA": "winmm.dll", "timeBeginPeriod": "winmm.dll",
}

// peToELF loads a PE image the way Windows does (maps sections, slides the
// image, applies base relocations, resolves imports) and wraps the result in
// a Linux executable.
func peToELF(t *testing.T, pe []byte, arch, src string) []byte {
	le := binary.LittleEndian
	const newBase = 0x180000000
	pe0 := le.Uint32(pe[60:])
	if string(pe[pe0:pe0+4]) != "PE\x00\x00" {
		t.Fatal("no PE signature")
	}
	nsec := int(le.Uint16(pe[pe0+6:]))
	opt := pe[pe0+24:]
	entry, base := le.Uint32(opt[16:]), le.Uint64(opt[24:])
	img := make([]byte, le.Uint32(opt[56:]))
	dir := func(i int) (uint32, uint32) { return le.Uint32(opt[112+i*8:]), le.Uint32(opt[116+i*8:]) }
	prev := uint32(0x1000)
	for i := 0; i < nsec; i++ {
		s := pe[pe0+24+240+uint32(i)*40:]
		va, raw, off := le.Uint32(s[12:]), le.Uint32(s[16:]), le.Uint32(s[20:])
		if va != prev {
			t.Fatalf("section %d is at %#x; Windows requires contiguous sections (%#x)", i, va, prev)
		}
		prev = uint32(alignUp(uint64(va+le.Uint32(s[8:])), 0x1000))
		copy(img[va:], pe[off:off+raw])
	}
	if int(prev) != len(img) {
		t.Fatalf("image size %#x, sections end at %#x", len(img), prev)
	}
	rva, size := dir(5)
	for p := rva; p < rva+size; {
		page, n := le.Uint32(img[p:]), le.Uint32(img[p+4:])
		for q := p + 8; q < p+n; q += 2 {
			if e := le.Uint16(img[q:]); e>>12 == 10 {
				at := page + uint32(e&0xfff)
				le.PutUint64(img[at:], le.Uint64(img[at:])+newBase-base)
			}
		}
		p += n
	}
	sr, err := Assemble("stubs", src, Options{Target: Target{"bin", arch}})
	if err != nil {
		t.Fatal(err)
	}
	stubs := sr.Binary
	le.PutUint64(stubs[len(stubs)-8:], newBase+uint64(entry))
	// the stand-ins begin with a table of their addresses
	_, table, _ := strings.Cut(src, "start:")
	table, _, _ = strings.Cut(table, "\nenter:")
	names := map[string]int{}
	for i, n := range strings.Fields(strings.NewReplacer("dq", "", ",", " ").Replace(table)) {
		names[n] = i
	}
	cstr := func(at uint32) string { b, _, _ := bytes.Cut(img[at:], []byte{0}); return string(b) }
	rva, _ = dir(1)
	for d := rva; le.Uint32(img[d+12:]) != 0; d += 20 {
		lib := cstr(le.Uint32(img[d+12:]))
		ilt, iat := le.Uint32(img[d:]), le.Uint32(img[d+16:])
		for ; le.Uint64(img[ilt:]) != 0; ilt, iat = ilt+8, iat+8 {
			n := cstr(uint32(le.Uint64(img[ilt:])) + 2)
			if names[n] == 0 || libraries[n] != lib {
				t.Fatalf("unexpected import %q from %q", n, lib)
			}
			le.PutUint64(img[iat:], le.Uint64(stubs[names[n]*8:]))
		}
	}
	mach := uint16(62)
	if arch == "arm64" {
		mach = 183
	}
	h := append([]byte{0x7f, 'E', 'L', 'F', 2, 1, 1}, make([]byte, 9)...)
	h = le.AppendUint16(h, 2)
	h = le.AppendUint16(h, mach)
	h = le.AppendUint32(h, 1)
	for _, v := range []uint64{le.Uint64(stubs), 64, 0} {
		h = le.AppendUint64(h, v)
	}
	h = le.AppendUint32(h, 0)
	for _, v := range []uint16{64, 56, 2, 64, 0, 0} {
		h = le.AppendUint16(h, v)
	}
	for _, s := range [][3]uint64{{0, 0x100000, 0x10000 + uint64(len(stubs))}, {0x20000, newBase, uint64(len(img))}} {
		h = le.AppendUint32(h, 1)
		h = le.AppendUint32(h, 7)
		for _, v := range []uint64{s[0], s[1], s[1], s[2], s[2], 0x1000} {
			h = le.AppendUint64(h, v)
		}
	}
	h = append(h, make([]byte, 0x10000-len(h))...)
	h = append(h, stubs...)
	h = append(h, make([]byte, 0x20000-len(h))...)
	return append(h, img...)
}

func TestWindowsImage(t *testing.T) {
	for _, a := range []string{"x64", "arm64"} {
		t.Run(a, func(t *testing.T) {
			tg := Target{"windows", a}
			stubs := map[string]string{"x64": stubsX64, "arm64": stubsARM64}[a]
			if out := linuxRun(t, peToELF(t, build(t, "hello."+a+".asm", tg), a, stubs), ""); out != "The Voice says hello.\n" {
				t.Errorf("got %q", out)
			}
			checkGame(t, linuxRun(t, peToELF(t, build(t, "peak."+a+".asm", tg), a, stubs), gameInput))
			r, err := Assemble("p", pointerProgram(a), Options{Target: tg})
			if err != nil {
				t.Fatal(err)
			}
			if out := linuxRun(t, peToELF(t, r.Binary, a, stubs), ""); out != "stored pointers work\n" {
				t.Errorf("got %q", out)
			}
		})
	}
}

// The Windows build of The Third Bourbon, driven by window messages, must hand
// Windows the same picture the macOS build draws for the same keys.
func TestBourbonWindows(t *testing.T) {
	keys, err := os.ReadFile("testdata/bourbon.keys")
	if err != nil {
		t.Fatal(err)
	}
	mac := map[int]string{}
	if runtime.GOOS == "darwin" {
		host := map[string]string{"amd64": "x64", "arm64": "arm64"}[runtime.GOARCH]
		p := filepath.Join(t.TempDir(), "bourbon")
		os.WriteFile(p, bourbon(t, Target{"macos", host}, "%define HEADLESS 1\n"), 0o755)
		for _, n := range bourbonMoments {
			cmd := exec.Command(p)
			cmd.Stdin = bytes.NewReader(keys[:n])
			out, err := cmd.Output()
			if err != nil {
				t.Fatal(err)
			}
			mac[n] = string(out)
		}
	}
	for _, a := range []string{"x64", "arm64"} {
		t.Run(a, func(t *testing.T) {
			stubs, err := os.ReadFile("testdata/win." + a + ".asm")
			if err != nil {
				t.Fatal(err)
			}
			pe := bourbon(t, Target{"windows", a}, "")
			if h := pe[binary.LittleEndian.Uint32(pe[60:]):]; h[24+68] != 2 {
				t.Error("the game should not open a console")
			}
			elf := peToELF(t, pe, a, string(stubs))
			for _, n := range bourbonMoments {
				t.Run(strconv.Itoa(n), func(t *testing.T) {
					t.Parallel()
					out := linuxRun(t, elf, string(keys[:n]))
					if len(out) != 257484 {
						t.Fatalf("got %d bytes", len(out))
					}
					if mac[n] != "" && out != mac[n] {
						t.Errorf("differs from macOS after %d frames", n)
					}
				})
			}
		})
	}
}

// title, first steps, the Peak, too far, and buried
var bourbonMoments = []int{1, 40, 420, 1700, 3240}

func bourbon(t *testing.T, tg Target, head string) []byte {
	name := "../examples/bourbon." + tg.Arch + ".asm"
	src, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	r, err := Assemble(name, head+string(src), Options{Target: tg, Read: os.ReadFile, Name: "bourbon"})
	if err != nil {
		t.Fatal(err)
	}
	return r.Binary
}

func TestLanguage(t *testing.T) {
	type c struct{ arch, src, hex, err string }
	for _, x := range []c{
		{"x64", "times 3 nop", "909090", ""},
		{"x64", "a: times 8-($-a) db 1", "0101010101010101", ""},
		{"x64", "len equ e-s\nmov al, len\ns: db 'hi'\ne:", "b0026869", ""},
		{"x64", "a: jmp b\ntimes 200 nop\nb:", "e9c8000000", ""},
		{"x64", "a: jmp b\ntimes 100 nop\nb:", "eb64", ""},
		{"x64", ".x: jmp .x\nf:\n.x: jmp .x", "ebfeebfe", ""},
		{"x64", "%macro two 1\ndb %1\ndb %1+1\n%endmacro\ntwo 4\ntwo 6", "04050607", ""},
		{"x64", "%macro spin 0\n%%l: jmp %%l\n%endmacro\nspin\nspin", "ebfeebfe", ""},
		{"x64", "%define N 3\n%if N > 2 && X64\ndb N\n%else\ndb 0\n%endif", "03", ""},
		{"x64", "%rep 3\ndb 7\n%endrep", "070707", ""},
		{"x64", "db 1+2*3, (1+2)*3, 7 % 4, 1<<4, ~0 & 0xff, -1", "070903" + "10ffff", ""},
		{"x64", "dd 1.5\ndq -2.0", "0000c03f00000000000000c0", ""},
		{"x64", `db "a\n\x41", 'b'`, "610a4162", ""},
		{"x64", "db 0b101, 0ffh, 1_0", "05ff0a", ""},
		{"x64", "inc [rax]", "", "ambiguous"},
		{"x64", "mov [rax], 1", "", "ambiguous"},
		{"x64", "mov eax, rbx", "", "cannot take"},
		{"x64", "mov rax, nowhere", "", "undefined symbol"},
		{"x64", "a: nop\na: nop", "", "already defined"},
		{"x64", "mov ah, r8b", "", "cannot be used together"},
		{"x64", "frobnicate rax", "", "unknown instruction"},
		{"x64", "add al, 300", "", "cannot take"},
		{"arm64", "add x0, x1, #4097", "", "cannot be encoded"},
		{"arm64", "and x0, x1, #5", "", "repeating bit pattern"},
		{"arm64", "ldr x0, [x1, #3000000]", "", "cannot be encoded"},
		{"arm64", "add x0, w1, x2", "", "same width"},
		{"arm64", "mov x0, #0x123456789", "2035" + "8ad2" + "6068a4f2" + "2000c0f2", "-"},
		{"arm64", "b.eq x\nx:", "20000054", ""},
		{"arm64", "f: cbnz x0, f", "000000b5", ""},
	} {
		b, err := encodeOne(x.src, x.arch)
		if x.err == "-" {
			if err != nil || len(b) != 12 {
				t.Errorf("%q: %v % x", x.src, err, b)
			}
			continue
		}
		if x.err != "" {
			if err == nil || !strings.Contains(err.Error(), x.err) {
				t.Errorf("%q: want error %q, got %v (% x)", x.src, x.err, err, b)
			}
			continue
		}
		want := []byte{}
		for i := 0; i+1 < len(x.hex); i += 2 {
			var v byte
			for _, ch := range x.hex[i : i+2] {
				v = v<<4 | byte(strings.IndexRune("0123456789abcdef", ch))
			}
			want = append(want, v)
		}
		if err != nil || !bytes.HasPrefix(b, want) {
			t.Errorf("%q: got % x, want % x (%v)", x.src, b, want, err)
		}
	}
}

func FuzzAssemble(f *testing.F) {
	for _, n := range []string{"hello.x64.asm", "peak.x64.asm", "peak.arm64.asm"} {
		b, _ := os.ReadFile("../examples/" + n)
		f.Add(string(b), uint8(0))
	}
	for _, s := range []string{"mov [", "times", "times $ nop", "a equ a+1", "%macro x 1\nx %1\n%endmacro\nx 1", "ld1 {v0.4s}[", "%if", "%1", "lea rax,[rax+", "db 'x", "ldr x0,[x1", "lock", "align a\na:", "mov x0,#", "[", "prfm pld, [x0]", "stadd", "push rip"} {
		f.Add(s, uint8(0))
		f.Add(s, uint8(3))
	}
	f.Fuzz(func(t *testing.T, s string, k uint8) {
		if len(s) > 4000 || regexp.MustCompile(`(?i)times|res[bwdq]|rep|space|zero|skip`).MatchString(s) {
			return // sizes are bounded, but large ones make fuzzing slow
		}
		Assemble("f", s, Options{Target: Targets[int(k)%len(Targets)]})
	})
}
