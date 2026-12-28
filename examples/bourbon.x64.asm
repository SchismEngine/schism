; bourbon.x64.asm - THE THIRD BOURBON, a windowed game for macOS and Windows.
;   schism run bourbon.x64.asm
; Yours to keep, change and sell. No credit needed (0BSD).
;
; Things fall. Drink exactly three bourbons and the Voice protects you: crates
; become points and everything counts triple. Drink a fourth and left is right.
; Everything above the "platform" line touches nothing but memory.

%if !MACOS && !WINDOWS
%error "this game needs a window; build it with -t macos-x64 or windows-x64"
%endif

%macro countdown 1              ; one step toward zero
    cmp  dword [%1], 1
    adc  dword [%1], -1
%endmacro
%macro enter 0                  ; leaves 24 bytes for locals at [rsp]
    push rbx
    push rbp
    push r12
    push r13
    push r14
    push r15
    sub  rsp, 24
%endmacro
%macro finish 0
    add  rsp, 24
    pop  r15
    pop  r14
    pop  r13
    pop  r12
    pop  rbp
    pop  rbx
    ret
%endmacro

%include "bourbon.art.asm"

; ------------------------------------------------------------------ the rules
section .text

rand:                           ; eax = the next number (xorshift)
    mov  eax, [rng]
    mov  ecx, eax
    shl  ecx, 13
    xor  eax, ecx
    mov  ecx, eax
    shr  ecx, 17
    xor  eax, ecx
    mov  ecx, eax
    shl  ecx, 5
    xor  eax, ecx
    mov  [rng], eax
    ret

say:                            ; edi = message
    mov  [saying], edi
    mov  dword [sayfor], 100
    ret

set_drams:                      ; edi = bourbons aboard, 0 to 5
    mov  eax, [drams]
    mov  [drams], edi
    mov  dword [hold], HOLD
    cmp  edi, 3
    jne  .other
    cmp  eax, 3
    je   .done
    mov  dword [sound], 3
    mov  edi, 1                 ; the Voice speaks
    jmp  say
.other:
    cmp  eax, 3
    jne  .done                  ; only leaving the Peak is worth a remark
    cmp  edi, 3
    mov  edi, 4                 ; the Voice fades
    mov  eax, 2                 ; too far
    cmova edi, eax
    jmp  say
.done:
    ret

award:                          ; edi = points, tripled at the Peak
    lea  eax, [rdi + rdi*2]
    cmp  dword [drams], 3
    cmove edi, eax
    add  [score], edi
    ret

tick:                           ; edi = keys held. One sixtieth of a second.
    enter
    mov  ebx, edi
    mov  r12d, [held]
    not  r12d
    and  r12d, edi              ; r12d = keys pressed just now
    mov  [held], edi
    inc  dword [frame]
    mov  dword [sound], 0
    countdown shake
    countdown sayfor
    countdown mercy

    cmp  dword [state], 1
    je   .play
    call rand                   ; waiting makes the next game different
    test r12d, GO
    jz   .light

    ; begin
    xor  eax, eax
    mov  [score], eax
    mov  [drams], eax
    mov  [hold], eax
    mov  [clock], eax
    mov  [mercy], eax
    mov  [shake], eax
    mov  [sayfor], eax
    mov  [pvx], eax
    mov  dword [lives], 3
    mov  dword [spawn], 30
    mov  dword [px_], (W / 2) << 8
    mov  dword [state], 1
    lea  rdi, [objs]
    mov  ecx, MAXOBJ * 4
    rep stosd
    jmp  .light

.play:
    ; move, with the wrong hands if we have had too many
    mov  eax, ebx
    shr  eax, 1
    and  eax, 1
    mov  ecx, ebx
    and  ecx, LEFT
    sub  eax, ecx               ; -1, 0 or 1
    mov  edi, [drams]
    cmp  edi, 4
    jb   .steady
    neg  eax
.steady:
    imul eax, eax, 96
    add  eax, [pvx]
    mov  ecx, eax
    sar  ecx, 3
    sub  eax, ecx               ; friction
    mov  ecx, [px_]
    add  ecx, eax
    cmp  ecx, 10 << 8
    jge  .not_left
    mov  ecx, 10 << 8
    xor  eax, eax
.not_left:
    cmp  ecx, (W - 10) << 8
    jle  .not_right
    mov  ecx, (W - 10) << 8
    xor  eax, eax
.not_right:
    mov  [pvx], eax
    mov  [px_], ecx

    ; a bourbon wears off
    test edi, edi
    jz   .sober
    dec  dword [hold]
    jnz  .sober
    dec  edi
    call set_drams
.sober:

    ; it gets worse every ten seconds
    inc  dword [clock]
    mov  eax, [clock]
    xor  edx, edx
    mov  ecx, 600
    div  ecx
    mov  r13d, 10
    cmp  eax, r13d
    cmovb r13d, eax             ; r13d = level, 0 to 10

    ; something new falls
    dec  dword [spawn]
    jg   .fall
    imul eax, r13d, 3
    neg  eax
    add  eax, 44
    mov  [spawn], eax
    call rand
    and  eax, 15
    mov  ebp, 1                 ; 1 crate
    mov  ecx, 3                 ; 3 manual
    mov  edx, 2                 ; 2 glass
    cmp  eax, 6
    cmovb ebp, ecx
    cmp  eax, 3
    cmovb ebp, edx
    call rand
    shr  eax, 8
    xor  edx, edx
    mov  ecx, W - 32
    div  ecx
    lea  r14d, [rdx + 16]
    shl  r14d, 8                ; r14d = x
    call rand
    and  eax, 127
    imul ecx, r13d, 30
    lea  eax, [rax + rcx + 300] ; eax = speed
    lea  rdi, [objs]
    mov  ecx, MAXOBJ
.slot:
    cmp  dword [rdi], 0
    je   .free
    add  rdi, 16
    dec  ecx
    jnz  .slot
    jmp  .fall
.free:
    mov  [rdi], ebp
    mov  [rdi + 4], r14d
    mov  dword [rdi + 8], -16 << 8
    mov  [rdi + 12], eax

.fall:
    lea  r14, [objs]
    mov  r15d, MAXOBJ
.each:
    mov  ebp, [r14]             ; kind
    test ebp, ebp
    jz   .next
    mov  eax, [r14 + 8]
    add  eax, [r14 + 12]
    mov  [r14 + 8], eax
    sar  eax, 8
    cmp  eax, H + 10
    jl   .falling
    mov  dword [r14], 0
    cmp  ebp, 1                 ; a dodged crate is worth a point
    jne  .next
    mov  edi, 1
    call award
    jmp  .next
.falling:
    sub  eax, FLOOR - 15        ; near enough to touch?
    cmp  eax, 30
    ja   .next
    mov  eax, [px_]
    sar  eax, 8
    mov  ecx, [r14 + 4]
    sar  ecx, 8
    sub  eax, ecx
    add  eax, 12
    cmp  eax, 24
    ja   .next

    cmp  ebp, 2
    je   .drink
    ja   .read
    cmp  dword [drams], 3       ; a crate
    je   .smash
    cmp  dword [mercy], 0
    jne  .next
    mov  dword [r14], 0
    mov  dword [sound], 2
    mov  dword [mercy], 90
    mov  dword [shake], 14
    mov  edi, 3
    call say
    dec  dword [lives]
    jnz  .next
    mov  dword [state], 2       ; buried
    mov  dword [sound], 5
    mov  dword [sayfor], 0
    mov  eax, [score]
    cmp  eax, [best]
    jbe  .light
    mov  [best], eax
    jmp  .light
.smash:
    mov  dword [r14], 0
    mov  dword [sound], 1
    mov  edi, 10
    call award
    jmp  .next
.drink:
    mov  dword [r14], 0
    mov  dword [sound], 1
    mov  edi, 5
    call award
    mov  edi, [drams]
    inc  edi
    mov  eax, 5
    cmp  edi, eax
    cmova edi, eax
    call set_drams
    jmp  .next
.read:
    mov  dword [r14], 0
    mov  dword [sound], 4
    mov  edi, 10
    call award
.next:
    add  r14, 16
    dec  r15d
    jnz  .each

.light:                         ; the room follows the mood
    mov  eax, 256
    cmp  dword [state], 1
    jb   .toward
    mov  eax, 60
    ja   .toward
    mov  eax, 92
    mov  ecx, 240
    cmp  dword [drams], 3
    cmove eax, ecx
.toward:
    sub  eax, [bright]
    mov  ecx, 6
    cmp  eax, ecx
    cmovg eax, ecx
    neg  ecx
    cmp  eax, ecx
    cmovl eax, ecx
    add  [bright], eax
    finish

; ---------------------------------------------------------------- the picture

rect:                           ; edi x, esi y, edx width, ecx height, r8d color
    lea  r9, [fb]
.row:
    test ecx, ecx
    jz   .done
    cmp  esi, H
    jae  .skip
    imul r10d, esi, W
    add  r10d, edi
    xor  eax, eax
.col:
    cmp  eax, edx
    jge  .skip
    lea  r11d, [rdi + rax]
    cmp  r11d, W
    jae  .off
    lea  r11d, [r10 + rax]
    mov  [r9 + r11*4], r8d
.off:
    inc  eax
    jmp  .col
.skip:
    inc  esi
    dec  ecx
    jmp  .row
.done:
    ret

blit:                           ; edi x, esi y, rdx sprite
    push rbx
    push rbp
    movzx ecx, byte [rdx]
    movzx r8d, byte [rdx + 1]
    add  rdx, 2
    lea  r9, [fb]
    lea  r10, [colors]
.row:
    test r8d, r8d
    jz   .done
    xor  r11d, r11d
.col:
    movzx eax, byte [rdx]
    inc  rdx
    sub  eax, 'a'
    jb   .skip
    lea  ebx, [rdi + r11]
    cmp  ebx, W
    jae  .skip
    cmp  esi, H
    jae  .skip
    mov  eax, [r10 + rax*4]
    imul ebp, esi, W
    add  ebx, ebp
    mov  [r9 + rbx*4], eax
.skip:
    inc  r11d
    cmp  r11d, ecx
    jb   .col
    inc  esi
    dec  r8d
    jmp  .row
.done:
    pop  rbp
    pop  rbx
    ret

letters:                        ; edi x, esi y, rdx text, ecx color, r8d scale
    enter
    mov  r12d, edi
    mov  r13d, esi
    mov  r14, rdx
    mov  [rsp + 8], ecx
    mov  r15d, r8d
.letter:
    movzx eax, byte [r14]
    inc  r14
    test eax, eax
    jz   .done
    sub  eax, ' '
    lea  eax, [rax + rax*4]
    lea  rbx, [font]
    add  rbx, rax
    mov  dword [rsp], 5
.column:
    movzx ebp, byte [rbx]
    inc  rbx
    mov  [rsp + 4], r13d
.dot:
    test ebp, ebp
    jz   .blank
    test ebp, 1
    jz   .clear
    mov  edi, r12d
    mov  esi, [rsp + 4]
    mov  edx, r15d
    mov  ecx, r15d
    mov  r8d, [rsp + 8]
    call rect
.clear:
    shr  ebp, 1
    add  [rsp + 4], r15d
    jmp  .dot
.blank:
    add  r12d, r15d
    dec  dword [rsp]
    jnz  .column
    add  r12d, r15d
    jmp  .letter
.done:
    finish

text:                           ; the same, with a shadow
    enter
    mov  r12d, edi
    mov  r13d, esi
    mov  r14, rdx
    mov  ebx, ecx
    mov  r15d, r8d
    add  edi, r8d
    add  esi, r8d
    xor  ecx, ecx
    call letters
    mov  edi, r12d
    mov  esi, r13d
    mov  rdx, r14
    mov  ecx, ebx
    mov  r8d, r15d
    call letters
    finish

center:                         ; esi y, rdx text, ecx color, r8d scale
    mov  edi, W
    imul r9d, r8d, 6
    mov  r10, rdx
.more:
    cmp  byte [r10], 0
    je   .counted
    inc  r10
    sub  edi, r9d
    jmp  .more
.counted:
    sar  edi, 1
    jmp  text

number:                         ; edi x, esi y, edx value: five digits
    mov  eax, edx
    lea  r8, [digits + 5]
    mov  byte [r8], 0
    mov  ecx, 5
    mov  r9d, 10
.digit:
    xor  edx, edx
    div  r9d
    add  edx, '0'
    dec  r8
    mov  [r8], dl
    dec  ecx
    jnz  .digit
    mov  rdx, r8
    mov  ecx, CREAM
    mov  r8d, 1
    jmp  text

backdrop:                       ; rdi = image: 256 colors, then pixels
    ; dim the colors, two channels at a time
    lea  rsi, [shades]
    mov  edx, [bright]
    mov  ecx, 256
.shade:
    mov  eax, [rdi]
    add  rdi, 4
    mov  r8d, eax
    and  eax, 0xff00ff
    and  r8d, 0xff00
    imul eax, edx
    imul r8d, edx
    shr  eax, 8
    shr  r8d, 8
    and  eax, 0xff00ff
    and  r8d, 0xff00
    or   eax, r8d
    mov  [rsi], eax
    add  rsi, 4
    dec  ecx
    jnz  .shade

    lea  rsi, [shades]
    lea  rdx, [fb]
    xor  r8d, r8d               ; r8d = bourbons past the Peak
    cmp  dword [state], 1
    jne  .calm
    mov  eax, [drams]
    sub  eax, 3
    cmovg r8d, eax
.calm:
    xor  r9d, r9d               ; row
.row:
    ; past the Peak the walls breathe
    lea  eax, [r9 + r9*2]
    mov  ecx, [frame]
    lea  eax, [rax + rcx*2]
    and  eax, 127
    sub  eax, 64
    jns  .positive
    neg  eax
.positive:
    sub  eax, 32
    imul eax, r8d
    sar  eax, 3
    cmp  dword [shake], 0
    je   .steady
    and  ecx, 2
    lea  ecx, [rcx + rcx*2]
    lea  eax, [rax + rcx - 3]
.steady:
    test eax, eax
    jns  .wrapped
    add  eax, W
.wrapped:                       ; eax = first column
    mov  ecx, W
.col:
    movzx r10d, byte [rdi + rax]
    mov  r10d, [rsi + r10*4]
    mov  [rdx], r10d
    add  rdx, 4
    inc  eax
    cmp  eax, W
    jne  .same
    xor  eax, eax
.same:
    dec  ecx
    jnz  .col
    add  rdi, W
    inc  r9d
    cmp  r9d, H
    jne  .row
    ret

halo:                           ; edi x, esi y of the center
    lea  rdx, [fb]
    mov  r9d, [frame]
    mov  ecx, -21               ; dy
.row:
    mov  r8d, -21               ; dx
.col:
    mov  eax, ecx
    imul eax, ecx
    mov  r10d, r8d
    imul r10d, r8d
    add  eax, r10d
    lea  r10d, [rax - 225]      ; the ring: radius 15 to 17
    cmp  r10d, 64
    jbe  .plot
    test r9d, 8                 ; the rays flicker
    jz   .skip
    sub  eax, 324
    cmp  eax, 117
    ja   .skip
    test ecx, ecx
    jz   .plot
    test r8d, r8d
    jz   .plot
    cmp  ecx, r8d
    je   .plot
    lea  eax, [rcx + r8]
    test eax, eax
    jnz  .skip
.plot:
    lea  eax, [rdi + r8]
    lea  r10d, [rsi + rcx]
    cmp  eax, W
    jae  .skip
    cmp  r10d, H
    jae  .skip
    imul r10d, r10d, W
    add  eax, r10d
    mov  dword [rdx + rax*4], GOLD
.skip:
    inc  r8d
    cmp  r8d, 21
    jle  .col
    inc  ecx
    cmp  ecx, 21
    jle  .row
    ret

%macro print 5                  ; x, y, text, color, scale
    mov  edi, %1
    mov  esi, %2
    lea  rdx, [%3]
    mov  ecx, %4
    mov  r8d, %5
    call text
%endmacro
%macro title 4                  ; y, text, color, scale
    mov  esi, %1
    lea  rdx, [%2]
    mov  ecx, %3
    mov  r8d, %4
    call center
%endmacro

render:
    enter
    mov  ebx, [state]
    lea  rdi, [arbiter_img]
    lea  rax, [crypt_img]
    test ebx, ebx
    cmovnz rdi, rax
    call backdrop
    test ebx, ebx
    jnz  .game

    title 12, t_name, GOLD, 3
    title 166, t_rule1, CREAM, 1
    test dword [frame], 32
    jnz  .done
    title 182, t_rule2, EMBER, 1
    jmp  .done

.game:
    lea  r12, [objs]
    mov  r13d, MAXOBJ
.object:
    mov  eax, [r12]
    test eax, eax
    jz   .none
    lea  rdx, [spr_crate]
    lea  rcx, [spr_glass]
    lea  rsi, [spr_manual]
    cmp  eax, 2
    cmove rdx, rcx
    cmova rdx, rsi
    mov  edi, [r12 + 4]
    mov  esi, [r12 + 8]
    sar  edi, 8
    sar  esi, 8
    movzx eax, byte [rdx]
    shr  eax, 1
    sub  edi, eax
    movzx eax, byte [rdx + 1]
    shr  eax, 1
    sub  esi, eax
    call blit
.none:
    add  r12, 16
    dec  r13d
    jnz  .object

    mov  r12d, [px_]
    sar  r12d, 8                ; r12d = the Arbiter's x
    mov  r13d, [drams]
    cmp  ebx, 1
    jne  .over
    cmp  r13d, 3
    jne  .plain
    mov  edi, r12d
    mov  esi, FLOOR - 5
    call halo
.plain:
    test dword [mercy], 4       ; blink while forgiven
    jnz  .hud
    mov  esi, FLOOR - 12
    mov  eax, [pvx]
    add  eax, 128
    cmp  eax, 256
    jbe  .still
    mov  eax, [frame]           ; a small bounce when walking
    shr  eax, 2
    and  eax, 1
    sub  esi, eax
.still:
    lea  edi, [r12 - 10]
    lea  rdx, [spr_arbiter]
    call blit

.hud:
    print 8, 8, t_score, DUST, 1
    mov  edi, 44
    mov  esi, 8
    mov  edx, [score]
    call number
    xor  r14d, r14d
.candle:
    cmp  r14d, [lives]
    jae  .candles
    imul edi, r14d, 10
    add  edi, 146
    mov  esi, 5
    lea  rdx, [spr_candle]
    call blit
    inc  r14d
    jmp  .candle
.candles:
    xor  r14d, r14d
.dram:
    imul edi, r14d, 10
    add  edi, 262
    mov  esi, 7
    lea  rdx, [spr_dry]
    lea  rax, [spr_dram]
    cmp  r14d, r13d
    cmovb rdx, rax
    call blit
    inc  r14d
    cmp  r14d, 5
    jne  .dram
    mov  edi, 283               ; the third glass is the one that matters
    mov  esi, 15
    lea  rdx, [spr_mark]
    call blit

    cmp  dword [sayfor], 0
    je   .done
    mov  eax, [saying]
    lea  rdx, [messages]
    mov  rdx, [rdx + rax*8 - 8]
    mov  esi, 56
    mov  ecx, GOLD
    mov  r8d, 2
    call center
    jmp  .done

.over:
    title 48, t_over, EMBER, 5
    title 96, t_why, CREAM, 1
    print 127, 116, t_score, DUST, 1
    mov  edi, 163
    mov  esi, 116
    mov  edx, [score]
    call number
    print 127, 128, t_best, DUST, 1
    mov  edi, 163
    mov  esi, 128
    mov  edx, [best]
    call number
    test dword [frame], 32
    jnz  .done
    title 156, t_again, GOLD, 1
.done:
    finish

; Every sound is a square wave, drawn into memory with a WAV header on it.
make_waves:
    enter
    xor  r12d, r12d
.sound:
    imul r13d, r12d, WAVLEN     ; r13 = this sound's bytes
    lea  rax, [waves]
    add  r13, rax
    lea  rsi, [wav_header]
    mov  rdi, r13
    mov  ecx, 44
    rep movsb
    lea  rax, [tones]
    imul ecx, r12d, 12
    add  rax, rcx
    mov  r8d, [rax]             ; pitch
    mov  r9d, [rax + 4]         ; slide
    mov  r10d, [rax + 8]        ; length
    xor  ecx, ecx               ; sample
    xor  r11d, r11d             ; phase
.sample:
    mov  esi, 128
    cmp  ecx, r10d
    jae  .silent
    mov  eax, r10d              ; fade as it goes
    sub  eax, ecx
    imul eax, eax, 36
    xor  edx, edx
    div  r10d
    test r11d, 1 << 23
    jz   .up
    neg  eax
.up:
    add  esi, eax
.silent:
    mov  [rdi], sil
    inc  rdi
    add  r11d, r8d
    add  r8d, r9d
    inc  ecx
    cmp  ecx, SNDLEN
    jne  .sample
    inc  r12d
    cmp  r12d, NSOUND
    jne  .sound
    finish

; ------------------------------------------------------------------- platform
%ifdef HEADLESS
; For tests: each byte of input is one frame of held keys. At the end of the
; input, write out the picture and the variables.
extern read
extern write
extern exit

_start:
    sub  rsp, 8
    mov  dword [rng], 0xbad
.frame:
    xor  edi, edi
    lea  rsi, [digits]
    mov  edx, 1
    call [read]
    cmp  rax, 1
    jne  .end
    movzx edi, byte [digits]
    call tick
    jmp  .frame
.end:
    call render
    mov  edi, 1
    lea  rsi, [fb]
    mov  edx, vars_end - fb
    call [write]
    xor  edi, edi
    call [exit]

%elif MACOS
extern exit
extern objc_getClass,             "/usr/lib/libobjc.A.dylib"
extern sel_registerName,          "/usr/lib/libobjc.A.dylib"
extern objc_msgSend,              "/usr/lib/libobjc.A.dylib"
extern objc_autoreleasePoolPush,  "/usr/lib/libobjc.A.dylib"
extern objc_autoreleasePoolPop,   "/usr/lib/libobjc.A.dylib"
extern NSApplicationLoad,         "/System/Library/Frameworks/AppKit.framework/AppKit"
extern CFAbsoluteTimeGetCurrent,  "/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation"
extern CGColorSpaceCreateDeviceRGB, "/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics"
extern CGBitmapContextCreate,     "/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics"
extern CGBitmapContextCreateImage, "/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics"
extern CGImageRelease,            "/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics"

%include "bourbon.mac.asm"

%macro class 1                  ; rax = a class, by name
    lea  rdi, [%1]
    call [objc_getClass]
%endmacro
%macro send 2                   ; [%1 %2 rdx rcx r8 r9], also xmm0 and xmm1
    mov  rdi, %1
    lea  rsi, [%2]
    call message
%endmacro

section .rodata
align 16
rect_:   dq 0.0, 0.0, 960.0, 600.0
size_w:  dq 320.0
size_h:  dq 200.0
step:    dq 0.016666666666666666
late:    dq 0.125

section .text
message:
    sub  rsp, 72
    mov  [rsp], rdi
    mov  [rsp + 8], rdx
    mov  [rsp + 16], rcx
    mov  [rsp + 24], r8
    mov  [rsp + 32], r9
    movsd [rsp + 40], xmm0
    movsd [rsp + 48], xmm1
    mov  rdi, rsi
    call [sel_registerName]
    mov  rsi, rax
    mov  rdi, [rsp]
    mov  rdx, [rsp + 8]
    mov  rcx, [rsp + 16]
    mov  r8, [rsp + 24]
    mov  r9, [rsp + 32]
    movsd xmm0, [rsp + 40]
    movsd xmm1, [rsp + 48]
    add  rsp, 72
    jmp  [objc_msgSend]

string:                         ; rax = an NSString made from rdx
    push rdx
    class c_string
    mov  rdx, [rsp]
    send rax, s_utf8
    send rax, s_retain
    pop  rdx
    ret

load_sounds:
    enter
    xor  r12d, r12d
.sound:
    imul r13d, r12d, WAVLEN
    lea  rax, [waves]
    add  r13, rax
    class c_data
    mov  rdx, r13
    mov  ecx, WAVLEN
    send rax, s_bytes
    mov  r14, rax
    class c_sound
    send rax, s_alloc
    mov  rdx, r14
    send rax, s_init_data
    lea  rcx, [sounds]
    mov  [rcx + r12*8], rax
    inc  r12d
    cmp  r12d, NSOUND
    jne  .sound
    finish

_start:
    sub  rsp, 40
    call [objc_autoreleasePoolPush]
    call [NSApplicationLoad]
    rdtsc
    or   eax, 1
    mov  [rng], eax

    class c_app
    send rax, s_shared
    mov  [app], rax
    xor  edx, edx               ; a regular application, with a Dock icon
    send rax, s_policy
    send [app], s_launch

    class c_window
    send rax, s_alloc
    movupd xmm0, [rect_]        ; a rectangle travels on the stack
    movupd xmm1, [rect_ + 16]
    movupd [rsp], xmm0
    movupd [rsp + 16], xmm1
    mov  edx, 15                ; titled, closable, miniaturizable, resizable
    mov  ecx, 2                 ; buffered
    xor  r8d, r8d
    send rax, s_init_window
    mov  [window], rax
    xor  edx, edx
    send rax, s_keep
    lea  rdx, [t_window]
    call string
    mov  rdx, rax
    send [window], s_title
    movsd xmm0, [size_w]
    movsd xmm1, [size_h]
    send [window], s_aspect
    send [window], s_center

    class c_layer
    send rax, s_layer
    send rax, s_retain
    mov  [layer], rax
    lea  rdx, [t_nearest]
    call string
    mov  rdx, rax
    send [layer], s_magnify
    send [window], s_view
    mov  rbx, rax
    mov  rdx, [layer]
    send rbx, s_set_layer
    mov  edx, 1
    send rbx, s_wants_layer

    call [CGColorSpaceCreateDeviceRGB]
    mov  r9, rax
    lea  rdi, [fb]
    mov  esi, W
    mov  edx, H
    mov  ecx, 8
    mov  r8d, W * 4
    mov  qword [rsp], 0x2006    ; little-endian, ignore the top byte
    call [CGBitmapContextCreate]
    mov  [canvas], rax
    call make_waves
    call load_sounds
    lea  rdx, [t_mode]
    call string
    mov  [mode], rax

    xor  edx, edx
    send [window], s_front
    mov  edx, 1
    send [app], s_activate
    call [CFAbsoluteTimeGetCurrent]
    movsd [due], xmm0

.frame:
    call [objc_autoreleasePoolPush]
    mov  r12, rax
.poll:                          ; listen until the next frame is due
    class c_date
    movsd xmm0, [due]
    send rax, s_date
    mov  rcx, rax
    mov  rdx, -1
    mov  r8, [mode]
    mov  r9d, 1
    send [app], s_next
    test rax, rax
    jz   .due
    mov  rbx, rax
    send rbx, s_type
    lea  r13, [rax - 10]        ; 0 key down, 1 key up
    cmp  r13, 1
    jbe  .key
    mov  rdx, rbx
    send [app], s_send
    jmp  .poll

.key:
    send rbx, s_code
    movzx r14d, ax
    send rbx, s_flags
    test eax, 1 << 20           ; Command-Q and Command-W
    jz   .no_command
    lea  eax, [r14 - 12]
    cmp  eax, 1
    jbe  .quit
.no_command:
    cmp  r14d, 53               ; escape
    je   .quit
    lea  rsi, [keymap]
.lookup:
    movzx eax, byte [rsi]
    movzx ecx, byte [rsi + 1]
    add  rsi, 2
    test ecx, ecx
    jz   .poll
    cmp  eax, r14d
    jne  .lookup
    or   [keys], ecx
    test r13d, r13d
    jz   .poll
    xor  [keys], ecx
    jmp  .poll

.due:
    send [window], s_visible    ; closed?
    test al, al
    jnz  .open
    send [window], s_minimized
    test al, al
    jz   .quit
.open:
    send [app], s_active        ; hold still while another window has the keys
    test al, al
    jnz  .active
    mov  dword [keys], 0
    cmp  dword [state], 1
    je   .paused
.active:
    mov  edi, [keys]
    call tick
    mov  eax, [sound]
    test eax, eax
    jz   .paused
    lea  rcx, [sounds]
    mov  rbx, [rcx + rax*8 - 8]
    send rbx, s_stop
    send rbx, s_play
.paused:
    call render

    mov  rdi, [canvas]
    call [CGBitmapContextCreateImage]
    mov  rbx, rax
    class c_transaction
    mov  r13, rax
    send r13, s_begin
    mov  edx, 1
    send r13, s_no_fade
    mov  rdx, rbx
    send [layer], s_contents
    send r13, s_commit
    mov  rdi, rbx
    call [CGImageRelease]
    mov  rdi, r12
    call [objc_autoreleasePoolPop]

    ; sixty times a second, forgiving the odd long pause
    call [CFAbsoluteTimeGetCurrent]
    movsd xmm1, [due]
    addsd xmm1, [step]
    movapd xmm2, xmm0
    subsd xmm2, xmm1
    comisd xmm2, [late]
    jbe  .soon
    movapd xmm1, xmm0
.soon:
    movsd [due], xmm1
    jmp  .frame

.quit:
    xor  edi, edi
    call [exit]

%else ; ------------------------------------------------------------- Windows
%include "bourbon.win.asm"

section .text
window_proc:                    ; rcx window, edx message, r8 wParam, r9 lParam
    cmp  edx, WM_KEYDOWN
    je   .key
    cmp  edx, WM_KEYUP
    je   .key
    cmp  edx, WM_KILLFOCUS
    je   .blur
    cmp  edx, WM_DESTROY
    je   .leave
    jmp  [DefWindowProcA]
.key:
    cmp  r8d, 27                ; escape
    je   .leave
    lea  rax, [keymap]
.lookup:
    movzx ecx, byte [rax]
    movzx r9d, byte [rax + 1]
    add  rax, 2
    test r9d, r9d
    jz   .handled
    cmp  ecx, r8d
    jne  .lookup
    or   [keys], r9d
    cmp  edx, WM_KEYDOWN
    je   .handled
    xor  [keys], r9d
.handled:
    xor  eax, eax
    ret
.blur:
    mov  dword [keys], 0
    jmp  .handled
.leave:
    sub  rsp, 40
    xor  ecx, ecx
    call [PostQuitMessage]
    add  rsp, 40
    jmp  .handled

_start:
    sub  rsp, 120               ; up to 13 arguments
    lea  rcx, [now]
    call [QueryPerformanceCounter]
    mov  rax, [now]
    mov  [due], rax
    or   eax, 1
    mov  [rng], eax
    lea  rcx, [second]
    call [QueryPerformanceFrequency]
    mov  ecx, 1                 ; let Sleep be brief
    call [timeBeginPeriod]

    ; three screen pixels to each of ours, more on dense screens
    call [SetProcessDPIAware]
    call [GetDpiForSystem]
    imul ecx, eax, 10
    mov  [area + 8], ecx
    imul ecx, eax, 25
    shr  ecx, 2
    mov  [area + 12], ecx
    lea  rcx, [area]
    mov  edx, STYLE
    xor  r8d, r8d
    call [AdjustWindowRect]

    xor  ecx, ecx
    call [GetModuleHandleA]
    mov  [class_module], rax
    xor  ecx, ecx
    mov  edx, 32512             ; the arrow
    call [LoadCursorA]
    mov  [class_cursor], rax
    mov  ecx, 4                 ; black
    call [GetStockObject]
    mov  [class_brush], rax
    lea  rcx, [class]
    call [RegisterClassExA]

    xor  ecx, ecx
    mov  eax, ANYWHERE
    mov  [rsp + 32], rax
    mov  [rsp + 40], rax
    mov  eax, [area + 8]
    sub  eax, [area]
    mov  [rsp + 48], rax
    mov  eax, [area + 12]
    sub  eax, [area + 4]
    mov  [rsp + 56], rax
    mov  [rsp + 64], rcx        ; parent
    mov  [rsp + 72], rcx        ; menu
    mov  rax, [class_module]
    mov  [rsp + 80], rax
    mov  [rsp + 88], rcx
    lea  rdx, [t_class]
    lea  r8, [t_window]
    mov  r9d, STYLE | VISIBLE
    call [CreateWindowExA]
    mov  [window], rax
    test rax, rax
    jz   .quit
    mov  rcx, rax
    call [GetDC]
    mov  [canvas], rax
    mov  rcx, rax
    mov  edx, 3                 ; drop pixels rather than blend them
    call [SetStretchBltMode]
    call make_waves

.poll:
    lea  rcx, [msg]
    xor  edx, edx
    xor  r8d, r8d
    xor  r9d, r9d
    mov  dword [rsp + 32], 1    ; remove it from the queue
    call [PeekMessageA]
    test eax, eax
    jz   .due
    cmp  dword [msg + 8], WM_QUIT
    je   .quit
    lea  rcx, [msg]
    call [DispatchMessageA]
    jmp  .poll

.due:                           ; hold still while another window has the keys
    call [GetForegroundWindow]
    cmp  rax, [window]
    je   .active
    mov  dword [keys], 0
    cmp  dword [state], 1
    je   .paused
.active:
    mov  edi, [keys]
    call tick
    mov  eax, [sound]
    test eax, eax
    jz   .paused
    dec  eax
    imul eax, eax, WAVLEN
    lea  rcx, [waves]
    add  rcx, rax
    xor  edx, edx
    mov  r8d, 7                 ; from memory, in the background, or not at all
    call [PlaySoundA]
.paused:
    call render

    ; the largest 8 by 5 picture that fits, in the middle
    mov  rcx, [window]
    lea  rdx, [area]
    call [GetClientRect]
    mov  r9d, [area + 8]        ; width
    lea  eax, [r9 + r9*4]
    shr  eax, 3                 ; height, if it is as wide as the window
    cmp  eax, [area + 12]
    jbe  .fits
    mov  eax, [area + 12]
    lea  ecx, [rax*8]
    mov  r10d, eax
    mov  eax, ecx
    xor  edx, edx
    mov  ecx, 5
    div  ecx
    mov  r9d, eax
    mov  eax, r10d
.fits:
    mov  [rsp + 32], rax
    mov  edx, [area + 8]
    sub  edx, r9d
    shr  edx, 1
    mov  r8d, [area + 12]
    sub  r8d, eax
    shr  r8d, 1
    xor  eax, eax
    mov  [rsp + 40], rax
    mov  [rsp + 48], rax
    mov  qword [rsp + 56], W
    mov  qword [rsp + 64], H
    lea  rcx, [fb]
    mov  [rsp + 72], rcx
    lea  rcx, [bitmap]
    mov  [rsp + 80], rcx
    mov  [rsp + 88], rax
    mov  qword [rsp + 96], SRCCOPY
    mov  rcx, [canvas]
    call [StretchDIBits]

    ; sixty times a second, forgiving the odd long pause
    mov  rax, [second]
    xor  edx, edx
    mov  ecx, 60
    div  rcx
    add  [due], rax
.wait:
    lea  rcx, [now]
    call [QueryPerformanceCounter]
    mov  rax, [now]
    mov  rcx, rax
    sub  rcx, [due]
    jge  .on_time
    mov  ecx, 1
    call [Sleep]
    jmp  .wait
.on_time:
    mov  rdx, [second]
    shr  rdx, 3
    cmp  rcx, rdx
    jle  .poll
    mov  [due], rax
    jmp  .poll

.quit:
    xor  ecx, ecx
    call [ExitProcess]
%endif
