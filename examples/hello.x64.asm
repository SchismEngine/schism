; hello.x64.asm - one source, three operating systems.
;   schism run hello.x64.asm

%if WINDOWS
extern GetStdHandle, "kernel32.dll"
extern WriteFile,    "kernel32.dll"
extern ExitProcess,  "kernel32.dll"
%endif

section .text
_start:
%if WINDOWS
    sub  rsp, 56                ; shadow space, and align the stack
    mov  ecx, -11               ; STD_OUTPUT_HANDLE
    call [GetStdHandle]
    mov  rcx, rax
    lea  rdx, [msg]
    mov  r8d, len
    lea  r9, [rsp + 40]
    mov  qword [rsp + 32], 0
    call [WriteFile]
    xor  ecx, ecx
    call [ExitProcess]
%else
%if MACOS
    mov  eax, 0x2000004         ; write
%else
    mov  eax, 1
%endif
    mov  edi, 1                 ; stdout
    lea  rsi, [msg]
    mov  edx, len
    syscall
%if MACOS
    mov  eax, 0x2000001         ; exit
%else
    mov  eax, 60
%endif
    xor  edi, edi
    syscall
%endif

section .rodata
msg db "The Voice says hello.\n"
len equ $ - msg
