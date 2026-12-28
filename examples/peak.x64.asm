; peak.x64.asm - THE PEAK, a complete game.
;   schism run peak.x64.asm
; Yours to keep, change and sell. No credit needed (0BSD).
;
; The Peak lies at a secret altitude from 1 to 99. You have seven attempts.
; Everything below the "platform" line is the same on every system.

section .bss
buf     resb 128
%if WINDOWS
hin     resq 1
hout    resq 1
count   resq 1
%endif

; ---------------------------------------------------------------- platform
section .text
%if WINDOWS
extern GetStdHandle, "kernel32.dll"
extern ReadFile,     "kernel32.dll"
extern WriteFile,    "kernel32.dll"
extern ExitProcess,  "kernel32.dll"

platform_init:
    sub  rsp, 40
    mov  ecx, -10
    call [GetStdHandle]
    mov  [hin], rax
    mov  ecx, -11
    call [GetStdHandle]
    mov  [hout], rax
    add  rsp, 40
    ret

write:                          ; rsi = text, rdx = length
    sub  rsp, 56
    mov  rcx, [hout]
    mov  r8, rdx
    mov  rdx, rsi
    lea  r9, [count]
    mov  qword [rsp + 32], 0
    call [WriteFile]
    add  rsp, 56
    ret

read:                           ; fills buf, returns rax = bytes read
    sub  rsp, 56
    mov  rcx, [hin]
    lea  rdx, [buf]
    mov  r8d, 128
    lea  r9, [count]
    mov  qword [r9], 0
    mov  qword [rsp + 32], 0
    call [ReadFile]
    mov  eax, [count]
    add  rsp, 56
    ret

exit:                           ; jumped to, so the stack is already aligned
    sub  rsp, 32
    xor  ecx, ecx
    call [ExitProcess]
%else
%if MACOS
SYS_READ  equ 0x2000003
SYS_WRITE equ 0x2000004
SYS_EXIT  equ 0x2000001
%else
SYS_READ  equ 0
SYS_WRITE equ 1
SYS_EXIT  equ 60
%endif

platform_init:
    ret

write:                          ; rsi = text, rdx = length
    mov  eax, SYS_WRITE
    mov  edi, 1
    syscall
    ret

read:                           ; fills buf, returns rax = bytes read
    mov  eax, SYS_READ
    xor  edi, edi
    lea  rsi, [buf]
    mov  edx, 128
    syscall
    ret

exit:
    mov  eax, SYS_EXIT
    xor  edi, edi
    syscall
%endif

; ---------------------------------------------------------------- the game
%macro say 1
    lea  rsi, [%1]
    mov  edx, %1_end - %1
    call write
%endmacro

_start:
    and  rsp, -16
    call platform_init
    say  intro

    rdtsc                       ; the only entropy we deserve
    mov  ecx, 99
    xor  edx, edx
    div  ecx
    lea  ebx, [rdx + 1]         ; ebx = the Peak, 1..99
    mov  ebp, 7                 ; ebp = attempts left

.ask:
    say  prompt
    call read
    test rax, rax
    jle  .lost                  ; the input has ended

    ; parse a decimal number from buf
    lea  rsi, [buf]
    lea  rdi, [rsi + rax]
    xor  eax, eax
    xor  r8d, r8d               ; r8 = digits seen
.digit:
    cmp  rsi, rdi
    jae  .parsed
    movzx ecx, byte [rsi]
    sub  ecx, '0'
    cmp  ecx, 9
    ja   .parsed
    imul eax, eax, 10
    add  eax, ecx
    inc  r8d
    inc  rsi
    cmp  r8d, 6
    jb   .digit
.parsed:
    test r8d, r8d
    jz   .confused

    cmp  eax, ebx
    je   .won
    ja   .over
    say  under
    jmp  .next
.over:
    say  over_
.next:
    dec  ebp
    jnz  .ask

.lost:
    say  lost
    mov  eax, ebx               ; print the Peak as two digits
    xor  edx, edx
    mov  ecx, 10
    div  ecx
    add  eax, '0'
    add  edx, '0'
    lea  rsi, [buf]
    mov  [rsi], al
    mov  [rsi + 1], dl
    mov  byte [rsi + 2], 10
    mov  edx, 3
    call write
    jmp  exit

.won:
    say  won
    jmp  exit

.confused:
    say  confused
    jmp  .ask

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
