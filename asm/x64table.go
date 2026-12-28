package asm

import (
	"strconv"
	"strings"
)

var x64Table = map[string][]*xtmpl{}

// Rows are "mnemonics | operands | encoding", in the manual's notation.
// Within a row, `v` expands over 16-, 32- and 64-bit operand sizes.
// Earlier rows win, so shorter encodings come first.
const x64Rows = `
mov | rm8,r8 | 88 /r
mov | rmv,rv | 89 /r
mov | r8,rm8 | 8A /r
mov | rv,rmv | 8B /r
mov | r8,imm8 | B0 +r ib
mov | r16,imm16 | B8 +r iw
mov | r32,imm32 | B8 +r id
mov | r64,imm32z | nw B8 +r id
mov | r64,imm32s | C7 /0 id
mov | r64,imm64 | B8 +r iq
mov | rm8,imm8 | C6 /0 ib
mov | rm16,imm16 | C7 /0 iw
mov | rm32,imm32 | C7 /0 id
mov | rm64,imm32s | C7 /0 id
movabs | r64,imm64 | B8 +r iq
movzx | rv,rm8 | 0F B6 /r
movzx | r32,rm16 | 0F B7 /r
movzx | r64,rm16 | 0F B7 /r
movsx | rv,rm8 | 0F BE /r
movsx | r32,rm16 | 0F BF /r
movsx | r64,rm16 | 0F BF /r
movsxd | r64,rm32 | 63 /r
movsx | r64,rm32! | 63 /r
lea | rv,m | 8D /r
push | r64 | nw 50 +r
push | r16 | 50 +r
push | imm8s | 6A ib
push | imm32s | 68 id
push | rm64 | nw FF /6
push | rm16! | FF /6
push | fs | 0F A0
push | gs | 0F A8
pop | r64 | nw 58 +r
pop | r16 | 58 +r
pop | rm64 | nw 8F /0
pop | rm16! | 8F /0
pop | fs | 0F A1
pop | gs | 0F A9
test | rm8,r8 | 84 /r
test | rmv,rv | 85 /r
test | r8,m8 | 84 /r
test | rv,mv | 85 /r
test | al,imm8 | A8 ib
test | ax,imm16 | A9 iw
test | eax,imm32 | A9 id
test | rax,imm32s | W A9 id
test | rm8,imm8 | F6 /0 ib
test | rm16,imm16 | F7 /0 iw
test | rm32,imm32 | F7 /0 id
test | rm64,imm32s | F7 /0 id
xchg | ax,r16 | 90 +r
xchg | r16,ax | 90 +r
xchg | rax,r64 | 90 +r
xchg | r64,rax | 90 +r
xchg | rm8,r8 | 86 /r
xchg | rmv,rv | 87 /r
xchg | r8,m8 | 86 /r
xchg | rv,mv | 87 /r
inc | rm8 | FE /0
inc | rmv | FF /0
dec | rm8 | FE /1
dec | rmv | FF /1
not | rm8 | F6 /2
not | rmv | F7 /2
neg | rm8 | F6 /3
neg | rmv | F7 /3
mul | rm8 | F6 /4
mul | rmv | F7 /4
imul | rm8 | F6 /5
imul | rmv | F7 /5
imul | rv,rmv | 0F AF /r
imul | rv,rmv,imm8s | 6B /r ib
imul | r16,rm16,imm16 | 69 /r iw
imul | r32,rm32,imm32 | 69 /r id
imul | r64,rm64,imm32s | 69 /r id
div | rm8 | F6 /6
div | rmv | F7 /6
idiv | rm8 | F6 /7
idiv | rmv | F7 /7
shld | rmv,rv,imm8 | 0F A4 /r ib
shld | rmv,rv,cl | 0F A5 /r
shrd | rmv,rv,imm8 | 0F AC /r ib
shrd | rmv,rv,cl | 0F AD /r
bt | rmv,rv | 0F A3 /r
bt | rmv,imm8 | 0F BA /4 ib
bts | rmv,rv | 0F AB /r
bts | rmv,imm8 | 0F BA /5 ib
btr | rmv,rv | 0F B3 /r
btr | rmv,imm8 | 0F BA /6 ib
btc | rmv,rv | 0F BB /r
btc | rmv,imm8 | 0F BA /7 ib
bsf | rv,rmv | 0F BC /r
bsr | rv,rmv | 0F BD /r
tzcnt | rv,rmv | F3 0F BC /r
lzcnt | rv,rmv | F3 0F BD /r
popcnt | rv,rmv | F3 0F B8 /r
bswap | r32 | 0F C8 +r
bswap | r64 | 0F C8 +r
xadd | rm8,r8 | 0F C0 /r
xadd | rmv,rv | 0F C1 /r
cmpxchg | rm8,r8 | 0F B0 /r
cmpxchg | rmv,rv | 0F B1 /r
cmpxchg16b | m128 | W 0F C7 /1
movbe | rv,mv | 0F 38 F0 /r
movbe | mv,rv | 0F 38 F1 /r
crc32 | r32,rm8 | F2 0F 38 F0 /r
crc32 | r32,rm32 | F2 0F 38 F1 /r
crc32 | r64,rm64 | F2 0F 38 F1 /r
jmp | rel8 | EB cb
jmp | rel32 | E9 cd
jmp | rm64 | nw FF /4
call | rel32 | E8 cd
call | rm64 | nw FF /2
jrcxz | rel8 | E3 cb
loop | rel8 | E2 cb
loope | rel8 | E1 cb
loopne | rel8 | E0 cb
ret | | C3
ret | imm16 | C2 iw
leave | | C9
syscall | | 0F 05
int | imm8 | CD ib
int3 | | CC
nop | | 90
nop | rm16 | 0F 1F /0
nop | rm32! | 0F 1F /0
hlt | | F4
ud2 | | 0F 0B
pause | | F3 90
cpuid | | 0F A2
rdtsc | | 0F 31
rdtscp | | 0F 01 F9
endbr64 | | F3 0F 1E FA
rdrand | r16 | 0F C7 /6
rdrand | r32 | 0F C7 /6
rdrand | r64 | 0F C7 /6
rdseed | r16 | 0F C7 /7
rdseed | r32 | 0F C7 /7
rdseed | r64 | 0F C7 /7
mfence | | 0F AE F0
lfence | | 0F AE E8
sfence | | 0F AE F8
prefetchnta | m | 0F 18 /0
prefetcht0 | m | 0F 18 /1
prefetcht1 | m | 0F 18 /2
prefetcht2 | m | 0F 18 /3
cbw | | 66 98
cwde | | 98
cdqe | | W 98
cwd | | 66 99
cdq | | 99
cqo | | W 99
clc | | F8
stc | | F9
cmc | | F5
cld | | FC
std | | FD
cli | | FA
sti | | FB
sahf | | 9E
lahf | | 9F
pushfq | | 9C
popfq | | 9D
movsb | | A4
movsw | | 66 A5
movsq | | W A5
stosb | | AA
stosw | | 66 AB
stosd | | AB
stosq | | W AB
lodsb | | AC
lodsw | | 66 AD
lodsd | | AD
lodsq | | W AD
scasb | | AE
scasw | | 66 AF
scasd | | AF
scasq | | W AF
cmpsb | | A6
cmpsw | | 66 A7
cmpsq | | W A7
in | al,dx | EC
in | eax,dx | ED
out | dx,al | EE
out | dx,eax | EF
movss | xmm,xmm/m32 | F3 0F 10 /r
movss | m32,xmm | F3 0F 11 /r
movsd | | A5
movsd | xmm,xmm/m64 | F2 0F 10 /r
movsd | m64,xmm | F2 0F 11 /r
cmpsd | | A7
cmpss | xmm,xmm/m32,imm8 | F3 0F C2 /r ib
cmpsd | xmm,xmm/m64,imm8 | F2 0F C2 /r ib
cmpps | xmm,xmm/m128,imm8 | 0F C2 /r ib
cmppd | xmm,xmm/m128,imm8 | 66 0F C2 /r ib
movd | xmm,rm32 | 66 0F 6E /r
movd | rm32,xmm | 66 0F 7E /r
movq | xmm,xmm | F3 0F 7E /r
movq | xmm,m64 | F3 0F 7E /r
movq | m64,xmm | 66 0F D6 /r
movq | xmm,r64 | 66 W 0F 6E /r
movq | rm64,xmm | 66 W 0F 7E /r
movlps | xmm,m64 | 0F 12 /r
movlps | m64,xmm | 0F 13 /r
movhps | xmm,m64 | 0F 16 /r
movhps | m64,xmm | 0F 17 /r
movlpd | xmm,m64 | 66 0F 12 /r
movlpd | m64,xmm | 66 0F 13 /r
movhpd | xmm,m64 | 66 0F 16 /r
movhpd | m64,xmm | 66 0F 17 /r
movhlps | xmm,xmm | 0F 12 /r
movlhps | xmm,xmm | 0F 16 /r
movntps | m128,xmm | 0F 2B /r
movntdq | m128,xmm | 66 0F E7 /r
movmskps | r32,xmm | 0F 50 /r
movmskpd | r32,xmm | 66 0F 50 /r
pmovmskb | r32,xmm | 66 0F D7 /r
cvtsi2ss | xmm,rm32 | F3 0F 2A /r
cvtsi2ss | xmm,rm64 | F3 W 0F 2A /r
cvtsi2sd | xmm,rm32 | F2 0F 2A /r
cvtsi2sd | xmm,rm64 | F2 W 0F 2A /r
cvtss2si | r32,xmm/m32 | F3 0F 2D /r
cvtss2si | r64,xmm/m32 | F3 0F 2D /r
cvttss2si | r32,xmm/m32 | F3 0F 2C /r
cvttss2si | r64,xmm/m32 | F3 0F 2C /r
cvtsd2si | r32,xmm/m64 | F2 0F 2D /r
cvtsd2si | r64,xmm/m64 | F2 0F 2D /r
cvttsd2si | r32,xmm/m64 | F2 0F 2C /r
cvttsd2si | r64,xmm/m64 | F2 0F 2C /r
cvtss2sd | xmm,xmm/m32 | F3 0F 5A /r
cvtsd2ss | xmm,xmm/m64 | F2 0F 5A /r
cvtps2pd | xmm,xmm/m64 | 0F 5A /r
cvtdq2pd | xmm,xmm/m64 | F3 0F E6 /r
ucomiss | xmm,xmm/m32 | 0F 2E /r
ucomisd | xmm,xmm/m64 | 66 0F 2E /r
comiss | xmm,xmm/m32 | 0F 2F /r
comisd | xmm,xmm/m64 | 66 0F 2F /r
roundss | xmm,xmm/m32,imm8 | 66 0F 3A 0A /r ib
roundsd | xmm,xmm/m64,imm8 | 66 0F 3A 0B /r ib
insertps | xmm,xmm/m32,imm8 | 66 0F 3A 21 /r ib
extractps | rm32,xmm,imm8 | 66 0F 3A 17 /r ib
pinsrw | xmm,r32,imm8 | 66 0F C4 /r ib
pinsrw | xmm,m16,imm8 | 66 0F C4 /r ib
pinsrd | xmm,rm32,imm8 | 66 0F 3A 22 /r ib
pinsrq | xmm,rm64,imm8 | 66 W 0F 3A 22 /r ib
pextrd | rm32,xmm,imm8 | 66 0F 3A 16 /r ib
pextrq | rm64,xmm,imm8 | 66 W 0F 3A 16 /r ib
pmovzxbw | xmm,xmm/m64 | 66 0F 38 30 /r
pmovzxbd | xmm,xmm/m32 | 66 0F 38 31 /r
pmovzxwd | xmm,xmm/m64 | 66 0F 38 33 /r
pmovzxdq | xmm,xmm/m64 | 66 0F 38 35 /r
pmovsxbw | xmm,xmm/m64 | 66 0F 38 20 /r
pmovsxbd | xmm,xmm/m32 | 66 0F 38 21 /r
pmovsxwd | xmm,xmm/m64 | 66 0F 38 23 /r
pmovsxdq | xmm,xmm/m64 | 66 0F 38 25 /r
`

// Packed instructions of the form "op xmm, xmm/m128".
const x64Packed = `
0F: 28 movaps 10 movups 58 addps 5C subps 59 mulps 5E divps 5D minps 5F maxps 51 sqrtps 52 rsqrtps 53 rcpps 54 andps 55 andnps 56 orps 57 xorps 14 unpcklps 15 unpckhps 5B cvtdq2ps
66: 28 movapd 10 movupd 58 addpd 5C subpd 59 mulpd 5E divpd 5D minpd 5F maxpd 51 sqrtpd 54 andpd 55 andnpd 56 orpd 57 xorpd 14 unpcklpd 15 unpckhpd 5B cvtps2dq 5A cvtpd2ps E6 cvttpd2dq 7C haddpd 7D hsubpd D0 addsubpd
66: 6F movdqa FC paddb FD paddw FE paddd D4 paddq F8 psubb F9 psubw FA psubd FB psubq EC paddsb ED paddsw DC paddusb DD paddusw E8 psubsb E9 psubsw D8 psubusb D9 psubusw
66: D5 pmullw E5 pmulhw E4 pmulhuw F4 pmuludq F5 pmaddwd F6 psadbw E0 pavgb E3 pavgw DE pmaxub EE pmaxsw DA pminub EA pminsw DB pand DF pandn EB por EF pxor
66: 74 pcmpeqb 75 pcmpeqw 76 pcmpeqd 64 pcmpgtb 65 pcmpgtw 66 pcmpgtd 60 punpcklbw 61 punpcklwd 62 punpckldq 6C punpcklqdq 68 punpckhbw 69 punpckhwd 6A punpckhdq 6D punpckhqdq 63 packsswb 6B packssdw 67 packuswb
66: D1 psrlw D2 psrld D3 psrlq E1 psraw E2 psrad F1 psllw F2 pslld F3 psllq
F3: 6F movdqu 5B cvttps2dq 12 movsldup 16 movshdup E6 cvtdq2pd_
F2: 7C haddps 7D hsubps D0 addsubps E6 cvtpd2dq
38: 00 pshufb 01 phaddw 02 phaddd 04 pmaddubsw 05 phsubw 06 phsubd 08 psignb 09 psignw 0A psignd 0B pmulhrsw 1C pabsb 1D pabsw 1E pabsd 17 ptest 28 pmuldq 29 pcmpeqq 2B packusdw 37 pcmpgtq 38 pminsb 39 pminsd 3A pminuw 3B pminud 3C pmaxsb 3D pmaxsd 3E pmaxuw 3F pmaxud 40 pmulld
3A: 0F palignr 08 roundps 09 roundpd 0C blendps 0D blendpd 0E pblendw 40 dpps 41 dppd
`

const x64Shuffles = `
pshufd | xmm,xmm/m128,imm8 | 66 0F 70 /r ib
pshufhw | xmm,xmm/m128,imm8 | F3 0F 70 /r ib
pshuflw | xmm,xmm/m128,imm8 | F2 0F 70 /r ib
shufps | xmm,xmm/m128,imm8 | 0F C6 /r ib
shufpd | xmm,xmm/m128,imm8 | 66 0F C6 /r ib
lddqu | xmm,m128 | F2 0F F0 /r
movaps | m128,xmm | 0F 29 /r
movups | m128,xmm | 0F 11 /r
movapd | m128,xmm | 66 0F 29 /r
movupd | m128,xmm | 66 0F 11 /r
movdqa | m128,xmm | 66 0F 7F /r
movdqu | m128,xmm | F3 0F 7F /r
psrlw | xmm,imm8 | 66 0F 71 /2 ib
psraw | xmm,imm8 | 66 0F 71 /4 ib
psllw | xmm,imm8 | 66 0F 71 /6 ib
psrld | xmm,imm8 | 66 0F 72 /2 ib
psrad | xmm,imm8 | 66 0F 72 /4 ib
pslld | xmm,imm8 | 66 0F 72 /6 ib
psrlq | xmm,imm8 | 66 0F 73 /2 ib
psrldq | xmm,imm8 | 66 0F 73 /3 ib
psllq | xmm,imm8 | 66 0F 73 /6 ib
pslldq | xmm,imm8 | 66 0F 73 /7 ib
`

var x64CC = map[string]int{"o": 0, "no": 1, "b": 2, "c": 2, "nae": 2, "ae": 3, "nb": 3, "nc": 3, "e": 4, "z": 4, "ne": 5, "nz": 5,
	"be": 6, "na": 6, "a": 7, "nbe": 7, "s": 8, "ns": 9, "p": 10, "pe": 10, "np": 11, "po": 11, "l": 12, "nge": 12, "ge": 13, "nl": 13,
	"le": 14, "ng": 14, "g": 15, "nle": 15}

func xadd(names, ops, enc string) {
	if strings.Contains(ops, "v") {
		for _, n := range []string{"16", "32", "64"} {
			xadd(names, strings.ReplaceAll(ops, "v", n), enc)
		}
		return
	}
	for _, name := range strings.Fields(names) {
		t := &xtmpl{modrm: -1, text: ops + " | " + enc}
		if ops != "" {
			t.ops = strings.Split(strings.ReplaceAll(ops, "r32x", "r32"), ",")
		}
		nw := false
		for _, f := range strings.Fields(enc) {
			switch {
			case f == "nw":
				nw = true
			case f == "W":
				t.w = true
			case f == "/r":
				t.modrm = 8
			case f[0] == '/':
				t.modrm = int(f[1] - '0')
			case f == "+r":
				t.plusr = true
			case f == "ib" || f == "iw" || f == "id" || f == "iq" || f == "cb" || f == "cd":
				t.imm = f
			default:
				v, err := strconv.ParseUint(f, 16, 8)
				if err != nil {
					panic("bad table row: " + name + " " + enc)
				}
				b := byte(v)
				if len(t.opc) == 0 && (b == 0x66 || b == 0xF2 || b == 0xF3) {
					t.prefix = append(t.prefix, b)
				} else {
					t.opc = append(t.opc, b)
				}
			}
		}
		// Operand size comes from the first general-purpose operand.
		for _, p := range t.ops {
			q := strings.TrimSuffix(p, "!")
			if strings.HasPrefix(q, "xmm") || q == "dx" || q == "m128" {
				if q == "dx" || q == "m128" {
					break
				}
				continue
			}
			gp := q[0] == 'r' || q[0] == 'm' && q != "m" && len(t.prefix) == 0 && !strings.Contains(ops, "xmm") || q == "ax" || q == "rax"
			if !gp || strings.HasPrefix(q, "rel") {
				continue
			}
			if !strings.Contains(ops, "xmm") || q[0] == 'r' {
				switch patSize(q) {
				case 2:
					t.o16 = true
				case 8:
					if !nw {
						t.w = true
					}
				}
			}
			break
		}
		x64Table[name] = append(x64Table[name], t)
	}
}

func xrows(s string) {
	for _, l := range strings.Split(strings.TrimSpace(s), "\n") {
		p := strings.Split(l, "|")
		xadd(strings.TrimSpace(p[0]), strings.TrimSpace(p[1]), strings.TrimSpace(p[2]))
	}
}

func buildX64() {
	hex := func(v int) string { return strings.ToUpper(strconv.FormatInt(int64(v), 16)) }
	for i, n := range []string{"add", "or", "adc", "sbb", "and", "sub", "xor", "cmp"} {
		b := i * 8
		d := " /" + strconv.Itoa(i)
		xadd(n, "rm8,r8", hex(b)+" /r")
		xadd(n, "rmv,rv", hex(b+1)+" /r")
		xadd(n, "r8,rm8", hex(b+2)+" /r")
		xadd(n, "rv,rmv", hex(b+3)+" /r")
		xadd(n, "al,imm8", hex(b+4)+" ib")
		xadd(n, "rm8,imm8", "80"+d+" ib")
		xadd(n, "rmv,imm8s", "83"+d+" ib")
		xadd(n, "ax,imm16", hex(b+5)+" iw")
		xadd(n, "eax,imm32", hex(b+5)+" id")
		xadd(n, "rax,imm32s", hex(b+5)+" id")
		xadd(n, "rm16,imm16", "81"+d+" iw")
		xadd(n, "rm32,imm32", "81"+d+" id")
		xadd(n, "rm64,imm32s", "81"+d+" id")
	}
	for i, n := range []string{"rol", "ror", "rcl", "rcr", "shl sal", "shr", "", "sar"} {
		d := " /" + strconv.Itoa(i)
		xadd(n, "rm8,1", "D0"+d)
		xadd(n, "rmv,1", "D1"+d)
		xadd(n, "rm8,cl", "D2"+d)
		xadd(n, "rmv,cl", "D3"+d)
		xadd(n, "rm8,imm8", "C0"+d+" ib")
		xadd(n, "rmv,imm8", "C1"+d+" ib")
	}
	for cc, i := range x64CC {
		xadd("j"+cc, "rel8", hex(0x70+i)+" cb")
		xadd("j"+cc, "rel32", "0F "+hex(0x80+i)+" cd")
		xadd("set"+cc, "rm8", "0F "+hex(0x90+i)+" /0")
		xadd("cmov"+cc, "rv,rmv", "0F "+hex(0x40+i)+" /r")
	}
	xrows(x64Rows)
	for _, l := range strings.Split(strings.TrimSpace(x64Packed), "\n") {
		k, v, _ := strings.Cut(l, ":")
		pre := map[string]string{"0F": "0F ", "66": "66 0F ", "F3": "F3 0F ", "F2": "F2 0F ", "38": "66 0F 38 ", "3A": "66 0F 3A "}[k]
		f := strings.Fields(v)
		for i := 0; i < len(f); i += 2 {
			if k == "3A" {
				xadd(f[i+1], "xmm,xmm/m128,imm8", pre+f[i]+" /r ib")
			} else if !strings.HasSuffix(f[i+1], "_") {
				xadd(f[i+1], "xmm,xmm/m128", pre+f[i]+" /r")
			}
		}
	}
	for i, n := range map[int]string{0x51: "sqrt", 0x58: "add", 0x59: "mul", 0x5C: "sub", 0x5D: "min", 0x5E: "div", 0x5F: "max"} {
		xadd(n+"ss", "xmm,xmm/m32", "F3 0F "+hex(i)+" /r")
		xadd(n+"sd", "xmm,xmm/m64", "F2 0F "+hex(i)+" /r")
	}
	xadd("rcpss", "xmm,xmm/m32", "F3 0F 53 /r")
	xadd("rsqrtss", "xmm,xmm/m32", "F3 0F 52 /r")
	xrows(x64Shuffles)
}
