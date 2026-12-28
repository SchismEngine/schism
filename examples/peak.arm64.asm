; peak.arm64.asm - THE PEAK, a complete game.
;   schism run peak.arm64.asm
; Yours to keep, change and sell. No credit needed (0BSD).
;
; The Peak lies at a secret altitude from 1 to 99. You have seven attempts.
; Everything below the "platform" line is the same on every system.

section .bss
buf:    resb 128
%if WINDOWS
hin:    resq 1
hout:   resq 1
count:  resq 1
%endif

; ---------------------------------------------------------------- platform
section .text
%if WINDOWS
extern GetStdHandle, "kernel32.dll"
extern ReadFile,     "kernel32.dll"
extern WriteFile,    "kernel32.dll"
extern ExitProcess,  "kernel32.dll"

%macro invoke 1
    adrl x8, %1
    ldr  x8, [x8]
    blr  x8
%endmacro

platform_init:
    stp  x29, x30, [sp, #-16]!
    mov  w0, #-10
    invoke GetStdHandle
    adrl x9, hin
    str  x0, [x9]
    mov  w0, #-11
    invoke GetStdHandle
    adrl x9, hout
    str  x0, [x9]
    ldp  x29, x30, [sp], #16
    ret

write:                          ; x1 = text, x2 = length
    stp  x29, x30, [sp, #-16]!
    adrl x0, hout
    ldr  x0, [x0]
    adrl x3, count
    mov  x4, #0
    invoke WriteFile
    ldp  x29, x30, [sp], #16
    ret

read:                           ; fills buf, returns x0 = bytes read
    stp  x29, x30, [sp, #-16]!
    adrl x0, hin
    ldr  x0, [x0]
    adrl x1, buf
    mov  x2, #128
    adrl x3, count
    str  xzr, [x3]
    mov  x4, #0
    invoke ReadFile
    adrl x9, count
    ldr  w0, [x9]
    ldp  x29, x30, [sp], #16
    ret

exit:
    mov  w0, #0
    invoke ExitProcess
%else
%if MACOS
SYS_READ  equ 3
SYS_WRITE equ 4
SYS_EXIT  equ 1
%macro kernel 1
    mov  x16, #%1
    svc  #0x80
    csneg x0, x0, x0, cc        ; macOS reports errors in the carry flag
%endmacro
%else
SYS_READ  equ 63
SYS_WRITE equ 64
SYS_EXIT  equ 93
%macro kernel 1
    mov  x8, #%1
    svc  #0
%endmacro
%endif

platform_init:
    ret

write:                          ; x1 = text, x2 = length
    mov  x0, #1
    kernel SYS_WRITE
    ret

read:                           ; fills buf, returns x0 = bytes read
    mov  x0, #0
    adrl x1, buf
    mov  x2, #128
    kernel SYS_READ
    ret

exit:
    mov  x0, #0
    kernel SYS_EXIT
%endif

; ---------------------------------------------------------------- the game
%macro say 1
    adrl x1, %1
    mov  x2, #%1_end - %1
    bl   write
%endmacro

_start:
    bl   platform_init
    say  intro

    mrs  x0, cntvct_el0         ; the only entropy we deserve
    mov  x1, #99
    udiv x2, x0, x1
    msub x19, x2, x1, x0
    add  x19, x19, #1           ; x19 = the Peak, 1..99
    mov  x20, #7                ; x20 = attempts left

.ask:
    say  prompt
    bl   read
    cmp  x0, #0
    b.le .lost                  ; the input has ended

    ; parse a decimal number from buf
    adrl x1, buf
    add  x2, x1, x0             ; x2 = end of input
    mov  x3, #0                 ; x3 = value
    mov  x4, #0                 ; x4 = digits seen
    mov  x6, #10
.digit:
    cmp  x1, x2
    b.hs .parsed
    ldrb w5, [x1], #1
    sub  w5, w5, #'0'
    cmp  w5, #9
    b.hi .parsed
    madd x3, x3, x6, x5
    add  x4, x4, #1
    cmp  x4, #6
    b.lo .digit
.parsed:
    cbz  x4, .confused

    cmp  x3, x19
    b.eq .won
    b.hi .over
    say  under
    b    .next
.over:
    say  over_
.next:
    subs x20, x20, #1
    b.ne .ask

.lost:
    say  lost
    mov  x1, #10                ; print the Peak as two digits
    udiv x2, x19, x1
    msub x3, x2, x1, x19
    add  w2, w2, #'0'
    add  w3, w3, #'0'
    adrl x1, buf
    strb w2, [x1]
    strb w3, [x1, #1]
    mov  w4, #10
    strb w4, [x1, #2]
    mov  x2, #3
    bl   write
    b    exit

.won:
    say  won
    b    exit

.confused:
    say  confused
    b    .ask

section .rodata
intro:    db "THE PEAK\n"
          db "Somewhere between 1 and 99 lies perfect clarity.\n"
          db "You have seven attempts to find it.\n\n"
intro_end:
prompt:   db "altitude> "
prompt_end:
under:    db "Too low. The code still looks like code.\n"
under_end:
over_:    db "Too high. You have begun to explain monads.\n"
over__end:
confused: db "The Voice only understands numbers.\n"
confused_end:
won:      db "\nYou stand upon the Peak. The Voice falls silent, impressed.\n"
won_end:
lost:     db "\nYou wake up in a visual scripting editor. The Peak was at "
lost_end:
