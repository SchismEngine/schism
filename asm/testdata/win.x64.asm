; Stand-ins for the Windows functions The Third Bourbon uses. Each checks its
; arguments and the stack, then destroys every register it is allowed to. Input
; is one byte of held keys per frame, turned into window messages. At exit they
; write out the picture and variables, starting at the pointer last drawn from.
org 0x110000
start:
    dq enter, ExitProcess, GetModuleHandleA, QueryPerformanceCounter
    dq QueryPerformanceFrequency, Sleep, SetProcessDPIAware, GetDpiForSystem
    dq LoadCursorA, RegisterClassExA, AdjustWindowRect, CreateWindowExA
    dq DefWindowProcA, PostQuitMessage, PeekMessageA, DispatchMessageA
    dq GetForegroundWindow, GetClientRect, GetDC, GetStockObject
    dq SetStretchBltMode, StretchDIBits, PlaySoundA, timeBeginPeriod
enter:
    call [entry]
    ud2
aligned:
    test spl, 15
    jnz  bad
    ret
bad:                                ; say where; a crash can hang an emulator
    mov  rax, [rsp]
    lea  rsi, [report]
    mov  [rsi], rax
    mov  eax, 1
    mov  edi, 2
    mov  edx, 8
    syscall
    mov  eax, 60
    mov  edi, 99
    syscall
report: dq 0
%macro want 2
    cmp  %1, %2
    je   %%ok
    call bad
%%ok:
%endmacro
%macro give 1
    mov  eax, %1
    jmp  clobber
%endmacro
clobber:
    mov  rcx, 0xbadbadbadbad
    mov  rdx, rcx
    mov  r8, rcx
    mov  r9, rcx
    mov  r10, rcx
    mov  r11, rcx
    movq xmm0, rcx
    movq xmm1, rcx
    movq xmm2, rcx
    movq xmm3, rcx
    ret

GetModuleHandleA:
    call aligned
    want rcx, 0
    give 0x55
QueryPerformanceCounter:
    call aligned
    mov  rax, [time]
    mov  [rcx], rax
    give 1
QueryPerformanceFrequency:
    call aligned
    mov  qword [rcx], 10000000
    give 1
Sleep:
    call aligned
    want ecx, 1
    add  qword [time], 10000
    give 0
SetProcessDPIAware:
    call aligned
    give 1
GetDpiForSystem:
    call aligned
    give 96
timeBeginPeriod:
    call aligned
    want ecx, 1
    give 0
LoadCursorA:
    call aligned
    want rcx, 0
    want rdx, 32512
    give 0x66
GetStockObject:
    call aligned
    want ecx, 4
    give 0x44
AdjustWindowRect:
    call aligned
    want dword [rcx], 0
    want dword [rcx + 4], 0
    want dword [rcx + 8], 960
    want dword [rcx + 12], 600
    want edx, 0xcf0000
    want r8d, 0
    mov  dword [rcx], -8
    mov  dword [rcx + 4], -31
    mov  dword [rcx + 8], 968
    mov  dword [rcx + 12], 608
    give 1
RegisterClassExA:
    call aligned
    want dword [rcx], 80
    want dword [rcx + 4], 0x23
    want qword [rcx + 16], 0
    want qword [rcx + 24], 0x55
    want qword [rcx + 32], 0
    want qword [rcx + 40], 0x66
    want qword [rcx + 48], 0x44
    want qword [rcx + 56], 0
    want qword [rcx + 72], 0
    mov  rax, [rcx + 8]
    mov  [proc], rax
    mov  rax, [rcx + 64]
    mov  [name], rax
    give 0xc001
CreateWindowExA:
    call aligned
    want ecx, 0
    want rdx, [name]
    want dword [r8], "The "
    want r9d, 0x10cf0000
    want dword [rsp + 40], 0x80000000
    want dword [rsp + 48], 0x80000000
    want dword [rsp + 56], 976
    want dword [rsp + 64], 639
    want qword [rsp + 72], 0
    want qword [rsp + 80], 0
    want qword [rsp + 88], 0x55
    want qword [rsp + 96], 0
    give 0x77
GetDC:
    call aligned
    want rcx, 0x77
    give 0x99
SetStretchBltMode:
    call aligned
    want rcx, 0x99
    want edx, 3
    give 1
GetForegroundWindow:
    call aligned
    give 0x77
GetClientRect:
    call aligned
    want rcx, 0x77
    mov  qword [rdx], 0
    mov  dword [rdx + 8], 1000
    mov  dword [rdx + 12], 600
    give 1
PlaySoundA:
    call aligned
    want dword [rcx], "RIFF"
    want rdx, 0
    want r8d, 7
    give 1
StretchDIBits:
    call aligned
    want rcx, 0x99
    want edx, 20
    want r8d, 0
    want r9d, 960
    want dword [rsp + 40], 600
    want dword [rsp + 48], 0
    want dword [rsp + 56], 0
    want dword [rsp + 64], 320
    want dword [rsp + 72], 200
    want dword [rsp + 96], 0
    want dword [rsp + 104], 0xcc0020
    mov  rax, [rsp + 88]
    want dword [rax], 40
    want dword [rax + 4], 320
    want dword [rax + 8], -200
    want dword [rax + 12], 0x200001
    want dword [rax + 16], 0
    mov  rax, [rsp + 80]
    mov  [drawn], rax
    give 200

PeekMessageA:
    call aligned
    want rdx, 0
    want r8d, 0
    want r9d, 0
    want dword [rsp + 40], 1
    push rdi
    push rsi
    mov  r8, rcx
    mov  qword [r8], 0x77
    mov  qword [r8 + 16], 0
    mov  qword [r8 + 24], 0
    mov  dword [r8 + 8], 0x12       ; WM_QUIT
    cmp  dword [quit], 0
    jne  .yes
    cmp  dword [began], 0
    jne  .keys
    push 0                          ; read onto the stack: emulators guard the
    xor  eax, eax                   ; pages that code runs from
    xor  edi, edi
    mov  rsi, rsp
    mov  edx, 1
    syscall
    pop  rcx
    mov  [held], ecx
    test eax, eax
    js   bad
    mov  dword [r8 + 8], 0x10       ; WM_CLOSE
    test eax, eax
    jz   .yes
    mov  dword [began], 1
.keys:
    mov  eax, [held]
    mov  ecx, eax
    xor  ecx, [down]
    jz   .none
    mov  edx, ecx
    neg  edx
    and  ecx, edx                   ; one key that changed
    xor  [down], ecx
    mov  edx, 0x101
    test eax, ecx
    jz   .up
    mov  edx, 0x100
.up:
    mov  [r8 + 8], edx
    lea  rax, [codes]
    movzx eax, byte [rax + rcx]
    mov  [r8 + 16], rax
.yes:
    pop  rsi
    pop  rdi
    give 1
.none:
    mov  dword [began], 0
    pop  rsi
    pop  rdi
    give 0

DispatchMessageA:
    call aligned
    push rbx
    push rsi
    push rdi
    sub  rsp, 32
    mov  ebx, 0x1111
    mov  esi, 0x2222
    mov  edi, 0x3333
    mov  edx, [rcx + 8]
    mov  r8, [rcx + 16]
    mov  r9, [rcx + 24]
    mov  rcx, [rcx]
    call [proc]
    want rax, 0
    want rbx, 0x1111
    want rsi, 0x2222
    want rdi, 0x3333
    add  rsp, 32
    pop  rdi
    pop  rsi
    pop  rbx
    give 0
DefWindowProcA:
    call aligned
    want rcx, 0x77
    want edx, 0x10
    sub  rsp, 40
    mov  edx, 2                     ; WM_DESTROY
    xor  r8d, r8d
    xor  r9d, r9d
    call [proc]
    add  rsp, 40
    give 0
PostQuitMessage:
    call aligned
    want ecx, 0
    mov  dword [quit], 1
    give 0

ExitProcess:
    call aligned
    want ecx, 0
    want dword [quit], 1
    mov  rsi, [drawn]
    mov  ebx, 257484
.more:
    mov  eax, 1
    mov  edi, 1
    mov  edx, ebx
    syscall
    test rax, rax
    jle  bad
    add  rsi, rax
    sub  ebx, eax
    jnz  .more
    mov  eax, 60
    xor  edi, edi
    syscall

codes:  db 0, 0x25, 'D', 0, 0x20
align 8
time:   dq 0xbad
proc:   dq 0
name:   dq 0
drawn:  dq 0
quit:   dd 0
began:  dd 0
held:   dd 0
down:   dd 0
entry:  dq 0
