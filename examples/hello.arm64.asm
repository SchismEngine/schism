; hello.arm64.asm - one source, three operating systems.
;   schism run hello.arm64.asm

%if WINDOWS
extern GetStdHandle, "kernel32.dll"
extern WriteFile,    "kernel32.dll"
extern ExitProcess,  "kernel32.dll"
%endif

section .text
_start:
%if WINDOWS
    sub  sp, sp, #32
    mov  w0, #-11               ; STD_OUTPUT_HANDLE
    adrl x8, GetStdHandle
    ldr  x8, [x8]
    blr  x8
    adrl x1, msg
    mov  w2, #len
    add  x3, sp, #16
    mov  x4, #0
    adrl x8, WriteFile
    ldr  x8, [x8]
    blr  x8
    mov  w0, #0
    adrl x8, ExitProcess
    ldr  x8, [x8]
    blr  x8
%else
    mov  x0, #1                 ; stdout
    adrl x1, msg
    mov  x2, #len
%if MACOS
    mov  x16, #4                ; write
    svc  #0x80
    mov  x16, #1                ; exit
%else
    mov  x8, #64
    svc  #0
    mov  x8, #93
%endif
    mov  x0, #0
    svc  #0x80 * MACOS
%endif

section .rodata
msg: db "The Voice says hello.\n"
len equ $ - msg
