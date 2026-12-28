; The ARM64 half of win.x64.asm, which explains itself.
org 0x110000
start:
    dq enter, ExitProcess, GetModuleHandleA, QueryPerformanceCounter
    dq QueryPerformanceFrequency, Sleep, SetProcessDPIAware, GetDpiForSystem
    dq LoadCursorA, RegisterClassExA, AdjustWindowRect, CreateWindowExA
    dq DefWindowProcA, PostQuitMessage, PeekMessageA, DispatchMessageA
    dq GetForegroundWindow, GetClientRect, GetDC, GetStockObject
    dq SetStretchBltMode, StretchDIBits, PlaySoundA, timeBeginPeriod
enter:
    ldr  x8, entry
    blr  x8
bad:
    brk  #2
%macro want 2                   ; register, value
    ldr  x16, %%v
    cmp  %1, x16
    b.eq %%ok
    brk  #2
.align 3
%%v: dq %2
%%ok:
%endmacro
%macro want32 2                 ; the low half of an x register
    mov  w17, %1
    want x17, (%2) & 0xffffffff
%endmacro
%macro slot 3                   ; base, offset, 64-bit value
    ldr  x15, [%1, #%2]
    want x15, %3
%endmacro
%macro slot32 3
    ldr  w15, [%1, #%2]
    want x15, (%3) & 0xffffffff
%endmacro
%macro give 1
    mov  w0, #%1
    b    clobber
%endmacro
clobber:
    mov  x1, #0xbadbad
    mov  x2, x1
    mov  x3, x1
    mov  x4, x1
    mov  x5, x1
    mov  x6, x1
    mov  x7, x1
    mov  x8, x1
    mov  x9, x1
    mov  x10, x1
    mov  x11, x1
    mov  x12, x1
    mov  x13, x1
    mov  x14, x1
    mov  x15, x1
    mov  x16, x1
    mov  x17, x1
    ret

GetModuleHandleA:
    want x0, 0
    give 0x55
QueryPerformanceCounter:
    ldr  x8, time
    str  x8, [x0]
    give 1
QueryPerformanceFrequency:
    mov  x8, #10000000
    str  x8, [x0]
    give 1
Sleep:
    want32 w0, 1
    adr  x9, time
    ldr  x8, [x9]
    mov  x10, #10000
    add  x8, x8, x10
    str  x8, [x9]
    give 0
SetProcessDPIAware:
    give 1
GetDpiForSystem:
    give 96
timeBeginPeriod:
    want32 w0, 1
    give 0
LoadCursorA:
    want x0, 0
    want x1, 32512
    give 0x66
GetStockObject:
    want32 w0, 4
    give 0x44
AdjustWindowRect:
    slot32 x0, 0, 0
    slot32 x0, 4, 0
    slot32 x0, 8, 960
    slot32 x0, 12, 600
    want32 w1, 0xcf0000
    want32 w2, 0
    mov  w8, #-8
    mov  w9, #-31
    stp  w8, w9, [x0]
    mov  w8, #968
    mov  w9, #608
    stp  w8, w9, [x0, #8]
    give 1
RegisterClassExA:
    slot32 x0, 0, 80
    slot32 x0, 4, 0x23
    slot x0, 16, 0
    slot x0, 24, 0x55
    slot x0, 32, 0
    slot x0, 40, 0x66
    slot x0, 48, 0x44
    slot x0, 56, 0
    slot x0, 72, 0
    ldr  x8, [x0, #8]
    adr  x9, proc
    str  x8, [x9]
    ldr  x8, [x0, #64]
    adr  x9, name
    str  x8, [x9]
    give 0xc001
CreateWindowExA:
    want32 w0, 0
    ldr  x8, name
    cmp  x1, x8
    b.ne bad
    slot32 x2, 0, "The "
    want32 w3, 0x10cf0000
    want32 w4, 0x80000000
    want32 w5, 0x80000000
    want32 w6, 976
    want32 w7, 639
    slot sp, 0, 0
    slot sp, 8, 0
    slot sp, 16, 0x55
    slot sp, 24, 0
    give 0x77
GetDC:
    want x0, 0x77
    give 0x99
SetStretchBltMode:
    want x0, 0x99
    want32 w1, 3
    give 1
GetForegroundWindow:
    give 0x77
GetClientRect:
    want x0, 0x77
    str  xzr, [x1]
    mov  w8, #1000
    mov  w9, #600
    stp  w8, w9, [x1, #8]
    give 1
PlaySoundA:
    slot32 x0, 0, "RIFF"
    want x1, 0
    want32 w2, 7
    give 1
StretchDIBits:
    want x0, 0x99
    want32 w1, 20
    want32 w2, 0
    want32 w3, 960
    want32 w4, 600
    want32 w5, 0
    want32 w6, 0
    want32 w7, 320
    slot32 sp, 0, 200
    slot32 sp, 24, 0
    slot32 sp, 32, 0xcc0020
    ldr  x8, [sp, #16]
    slot32 x8, 0, 40
    slot32 x8, 4, 320
    slot32 x8, 8, -200
    slot32 x8, 12, 0x200001
    slot32 x8, 16, 0
    ldr  x8, [sp, #8]
    adr  x9, drawn
    str  x8, [x9]
    give 200

PeekMessageA:
    want x1, 0
    want32 w2, 0
    want32 w3, 0
    want32 w4, 1
    mov  x9, x0
    mov  x8, #0x77
    str  x8, [x9]
    stp  xzr, xzr, [x9, #16]
    mov  w8, #0x12              ; WM_QUIT
    str  w8, [x9, #8]
    ldr  w8, quit
    cbnz w8, .yes
    adr  x10, began
    ldr  w8, [x10]
    cbnz w8, .keys
    mov  x0, #0
    adr  x1, held
    mov  x2, #1
    mov  x8, #63
    svc  #0
    mov  w8, #0x10              ; WM_CLOSE
    str  w8, [x9, #8]
    cbz  x0, .yes
    mov  w8, #1
    str  w8, [x10]
.keys:
    ldr  w11, held
    adr  x13, down
    ldr  w12, [x13]
    eor  w14, w11, w12
    cbz  w14, .none
    neg  w15, w14
    and  w14, w14, w15          ; one key that changed
    eor  w12, w12, w14
    str  w12, [x13]
    tst  w11, w14
    mov  w8, #0x100
    mov  w15, #0x101
    csel w8, w8, w15, ne
    str  w8, [x9, #8]
    adr  x8, codes
    ldrb w8, [x8, w14, uxtw]
    str  x8, [x9, #16]
.yes:
    give 1
.none:
    str  wzr, [x10]
    give 0

DispatchMessageA:
    stp  x29, x30, [sp, #-32]!
    stp  x19, x28, [sp, #16]
    mov  x19, #0x1111
    mov  x28, #0x2222
    ldr  w1, [x0, #8]
    ldp  x2, x3, [x0, #16]
    ldr  x0, [x0]
    ldr  x8, proc
    blr  x8
    want x0, 0
    want x19, 0x1111
    want x28, 0x2222
    ldp  x19, x28, [sp, #16]
    ldp  x29, x30, [sp], #32
    give 0
DefWindowProcA:
    want x0, 0x77
    want32 w1, 0x10
    stp  x29, x30, [sp, #-16]!
    mov  w1, #2                 ; WM_DESTROY
    mov  x2, #0
    mov  x3, #0
    ldr  x8, proc
    blr  x8
    ldp  x29, x30, [sp], #16
    give 0
PostQuitMessage:
    want32 w0, 0
    adr  x9, quit
    mov  w8, #1
    str  w8, [x9]
    give 0

ExitProcess:
    want32 w0, 0
    ldr  w8, quit
    cbz  w8, bad
    ldr  x1, drawn
    mov  w2, #257484
.more:
    mov  x0, #1
    mov  x8, #64
    svc  #0
    cmp  x0, #0
    b.le bad
    add  x1, x1, x0
    subs w2, w2, w0
    b.ne .more
    mov  x0, #0
    mov  x8, #93
    svc  #0

codes:  db 0, 0x25, 'D', 0, 0x20
.align 3
time:   dq 0xbad
proc:   dq 0
name:   dq 0
drawn:  dq 0
quit:   dd 0
began:  dd 0
held:   dd 0
down:   dd 0
entry:  dq 0
