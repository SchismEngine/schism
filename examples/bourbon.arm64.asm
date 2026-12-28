; bourbon.arm64.asm - THE THIRD BOURBON, a windowed game for macOS and Windows.
;   schism run bourbon.arm64.asm
; Yours to keep, change and sell. No credit needed (0BSD).
;
; Things fall. Drink exactly three bourbons and the Voice protects you: crates
; become points and everything counts triple. Drink a fourth and left is right.
; Everything above the "platform" line touches nothing but memory.

%if !MACOS && !WINDOWS
%error "this game needs a window; build it with -t macos-arm64 or windows-arm64"
%endif

%macro get 2                    ; register, variable
    adrp x17, %2
    ldr  %1, [x17, :lo12:%2]
%endmacro
%macro put 2
    adrp x17, %2
    str  %1, [x17, :lo12:%2]
%endmacro
%macro countdown 1              ; one step toward zero
    get  w16, %1
    cmp  w16, #0
    cset w15, ne
    sub  w16, w16, w15
    put  w16, %1
%endmacro
%macro enter 0
    stp  x29, x30, [sp, #-96]!
    stp  x19, x20, [sp, #16]
    stp  x21, x22, [sp, #32]
    stp  x23, x24, [sp, #48]
    stp  x25, x26, [sp, #64]
    stp  x27, x28, [sp, #80]
%endmacro
%macro leave 0
    ldp  x19, x20, [sp, #16]
    ldp  x21, x22, [sp, #32]
    ldp  x23, x24, [sp, #48]
    ldp  x25, x26, [sp, #64]
    ldp  x27, x28, [sp, #80]
    ldp  x29, x30, [sp], #96
    ret
%endmacro

%include "bourbon.art.asm"

; ------------------------------------------------------------------ the rules
section .text

rand:                           ; w0 = the next number (xorshift)
    get  w0, rng
    eor  w0, w0, w0, lsl #13
    eor  w0, w0, w0, lsr #17
    eor  w0, w0, w0, lsl #5
    put  w0, rng
    ret

say:                            ; w0 = message
    put  w0, saying
    mov  w0, #100
    put  w0, sayfor
    ret

set_drams:                      ; w0 = bourbons aboard, 0 to 5
    stp  x29, x30, [sp, #-16]!
    get  w1, drams
    put  w0, drams
    mov  w2, #HOLD
    put  w2, hold
    cmp  w0, #3
    b.ne .other
    cmp  w1, #3
    b.eq .done
    mov  w0, #3
    put  w0, sound
    mov  w0, #1                 ; the Voice speaks
    bl   say
    b    .done
.other:
    cmp  w1, #3
    b.ne .done                  ; only leaving the Peak is worth a remark
    cmp  w0, #3
    mov  w0, #2                 ; too far
    mov  w1, #4                 ; the Voice fades
    csel w0, w0, w1, hi
    bl   say
.done:
    ldp  x29, x30, [sp], #16
    ret

award:                          ; w0 = points, tripled at the Peak
    get  w1, drams
    add  w2, w0, w0, lsl #1
    cmp  w1, #3
    csel w0, w2, w0, eq
    get  w1, score
    add  w1, w1, w0
    put  w1, score
    ret

tick:                           ; w0 = keys held. One sixtieth of a second.
    enter
    mov  w19, w0
    get  w1, held
    put  w0, held
    bic  w20, w0, w1            ; w20 = keys pressed just now
    get  w1, frame
    add  w1, w1, #1
    put  w1, frame
    put  wzr, sound
    countdown shake
    countdown sayfor
    countdown mercy

    get  w0, state
    cmp  w0, #1
    b.eq .play
    bl   rand                   ; waiting makes the next game different
    tst  w20, #GO
    b.eq .light

    ; begin
    put  wzr, score
    put  wzr, drams
    put  wzr, hold
    put  wzr, clock
    put  wzr, mercy
    put  wzr, shake
    put  wzr, sayfor
    put  wzr, pvx
    mov  w0, #3
    put  w0, lives
    mov  w0, #30
    put  w0, spawn
    mov  w0, #(W / 2) << 8
    put  w0, px_
    mov  w0, #1
    put  w0, state
    adrl x0, objs
    mov  w1, #MAXOBJ
.clear:
    stp  xzr, xzr, [x0], #16
    subs w1, w1, #1
    b.ne .clear
    b    .light

.play:
    ; move, with the wrong hands if we have had too many
    ubfx w1, w19, #1, #1
    and  w2, w19, #LEFT
    sub  w1, w1, w2             ; -1, 0 or 1
    get  w0, drams
    cmp  w0, #4
    cneg w1, w1, hs
    get  w2, pvx
    mov  w3, #96
    madd w2, w1, w3, w2
    sub  w2, w2, w2, asr #3     ; friction
    get  w3, px_
    add  w3, w3, w2
    mov  w4, #10 << 8
    cmp  w3, w4
    b.ge .not_left
    mov  w3, w4
    mov  w2, #0
.not_left:
    mov  w4, #(W - 10) << 8
    cmp  w3, w4
    b.le .not_right
    mov  w3, w4
    mov  w2, #0
.not_right:
    put  w2, pvx
    put  w3, px_

    ; a bourbon wears off
    cbz  w0, .sober
    get  w1, hold
    subs w1, w1, #1
    put  w1, hold
    b.ne .sober
    sub  w0, w0, #1
    bl   set_drams
.sober:

    ; it gets worse every ten seconds
    get  w0, clock
    add  w0, w0, #1
    put  w0, clock
    mov  w1, #600
    udiv w21, w0, w1
    mov  w1, #10
    cmp  w21, w1
    csel w21, w21, w1, lo       ; w21 = level, 0 to 10

    ; something new falls
    get  w0, spawn
    subs w0, w0, #1
    put  w0, spawn
    b.gt .fall
    mov  w0, #44
    mov  w1, #3
    msub w0, w21, w1, w0
    put  w0, spawn
    bl   rand
    and  w0, w0, #15
    mov  w22, #1                ; 1 crate
    mov  w1, #2                 ; 2 glass
    mov  w2, #3                 ; 3 manual
    cmp  w0, #6
    csel w22, w2, w22, lo
    cmp  w0, #3
    csel w22, w1, w22, lo
    bl   rand
    lsr  w0, w0, #8
    mov  w1, #W - 32
    udiv w2, w0, w1
    msub w0, w2, w1, w0
    add  w0, w0, #16
    lsl  w23, w0, #8            ; w23 = x
    bl   rand
    and  w24, w0, #127
    mov  w1, #30
    madd w24, w21, w1, w24
    add  w24, w24, #300         ; w24 = speed
    adrl x0, objs
    mov  w1, #MAXOBJ
.slot:
    ldr  w2, [x0]
    cbz  w2, .free
    add  x0, x0, #16
    subs w1, w1, #1
    b.ne .slot
    b    .fall
.free:
    mov  w1, #-16 << 8
    stp  w22, w23, [x0]
    stp  w1, w24, [x0, #8]

.fall:
    adrl x25, objs
    mov  w26, #MAXOBJ
.each:
    ldp  w22, w23, [x25]        ; kind, x
    cbz  w22, .next
    ldp  w0, w1, [x25, #8]      ; y, speed
    add  w0, w0, w1
    str  w0, [x25, #8]
    asr  w0, w0, #8
    cmp  w0, #H + 10
    b.lt .falling
    str  wzr, [x25]
    cmp  w22, #1                ; a dodged crate is worth a point
    b.ne .next
    mov  w0, #1
    bl   award
    b    .next
.falling:
    sub  w0, w0, #FLOOR         ; near enough to touch?
    cmp  w0, #0
    cneg w0, w0, lt
    cmp  w0, #16
    b.ge .next
    get  w1, px_
    asr  w1, w1, #8
    sub  w1, w1, w23, asr #8
    cmp  w1, #0
    cneg w1, w1, lt
    cmp  w1, #13
    b.ge .next

    cmp  w22, #2
    b.eq .drink
    b.hi .read
    get  w0, drams              ; a crate
    cmp  w0, #3
    b.eq .smash
    get  w0, mercy
    cbnz w0, .next
    str  wzr, [x25]
    mov  w0, #2
    put  w0, sound
    mov  w0, #90
    put  w0, mercy
    mov  w0, #14
    put  w0, shake
    mov  w0, #3
    bl   say
    get  w0, lives
    subs w0, w0, #1
    put  w0, lives
    b.ne .next
    mov  w0, #2                 ; buried
    put  w0, state
    mov  w0, #5
    put  w0, sound
    put  wzr, sayfor
    get  w0, score
    get  w1, best
    cmp  w0, w1
    csel w0, w0, w1, hi
    put  w0, best
    b    .light
.smash:
    str  wzr, [x25]
    mov  w0, #1
    put  w0, sound
    mov  w0, #10
    bl   award
    b    .next
.drink:
    str  wzr, [x25]
    mov  w0, #1
    put  w0, sound
    mov  w0, #5
    bl   award
    get  w0, drams
    add  w0, w0, #1
    mov  w1, #5
    cmp  w0, w1
    csel w0, w0, w1, lo
    bl   set_drams
    b    .next
.read:
    str  wzr, [x25]
    mov  w0, #4
    put  w0, sound
    mov  w0, #10
    bl   award
.next:
    add  x25, x25, #16
    subs w26, w26, #1
    b.ne .each

.light:                         ; the room follows the mood
    get  w0, state
    mov  w1, #256
    cbz  w0, .toward
    mov  w1, #60
    cmp  w0, #2
    b.eq .toward
    mov  w1, #92
    get  w0, drams
    cmp  w0, #3
    mov  w2, #240
    csel w1, w2, w1, eq
.toward:
    get  w0, bright
    sub  w1, w1, w0
    mov  w2, #6
    cmp  w1, w2
    csel w1, w1, w2, lt
    mov  w2, #-6
    cmp  w1, w2
    csel w1, w1, w2, gt
    add  w0, w0, w1
    put  w0, bright
    leave

; ---------------------------------------------------------------- the picture

rect:                           ; w0 x, w1 y, w2 width, w3 height, w4 color
    adrl x5, fb
    mov  w6, #W
.row:
    cbz  w3, .done
    cmp  w1, #H
    b.hs .skip
    madd w7, w1, w6, w0
    mov  w8, #0
.col:
    cmp  w8, w2
    b.ge .skip
    add  w9, w0, w8
    cmp  w9, #W
    b.hs .off
    add  w9, w7, w8
    str  w4, [x5, w9, uxtw #2]
.off:
    add  w8, w8, #1
    b    .col
.skip:
    add  w1, w1, #1
    sub  w3, w3, #1
    b    .row
.done:
    ret

blit:                           ; w0 x, w1 y, x2 sprite
    ldrb w3, [x2], #1
    ldrb w4, [x2], #1
    adrl x5, fb
    adrl x6, colors
    mov  w7, #W
.row:
    cbz  w4, .done
    mov  w8, #0
.col:
    ldrb w9, [x2], #1
    subs w9, w9, #'a'
    b.lo .skip
    add  w10, w0, w8
    cmp  w10, #W
    b.hs .skip
    cmp  w1, #H
    b.hs .skip
    ldr  w9, [x6, w9, uxtw #2]
    madd w10, w1, w7, w10
    str  w9, [x5, w10, uxtw #2]
.skip:
    add  w8, w8, #1
    cmp  w8, w3
    b.lo .col
    add  w1, w1, #1
    sub  w4, w4, #1
    b    .row
.done:
    ret

letters:                        ; w0 x, w1 y, x2 text, w3 color, w4 scale
    enter
    mov  w19, w0
    mov  w20, w1
    mov  x21, x2
    mov  w22, w3
    mov  w23, w4
.letter:
    ldrb w0, [x21], #1
    cbz  w0, .done
    sub  w0, w0, #' '
    adrl x24, font
    add  w0, w0, w0, lsl #2
    add  x24, x24, x0
    mov  w25, #5
.column:
    ldrb w26, [x24], #1
    mov  w27, w20
.dot:
    cbz  w26, .blank
    tbz  w26, #0, .clear
    mov  w0, w19
    mov  w1, w27
    mov  w2, w23
    mov  w3, w23
    mov  w4, w22
    bl   rect
.clear:
    lsr  w26, w26, #1
    add  w27, w27, w23
    b    .dot
.blank:
    add  w19, w19, w23
    subs w25, w25, #1
    b.ne .column
    add  w19, w19, w23
    b    .letter
.done:
    leave

text:                           ; the same, with a shadow
    enter
    mov  w19, w0
    mov  w20, w1
    mov  x21, x2
    mov  w22, w3
    mov  w23, w4
    add  w0, w0, w4
    add  w1, w1, w4
    mov  w3, #0
    bl   letters
    mov  w0, w19
    mov  w1, w20
    mov  x2, x21
    mov  w3, w22
    mov  w4, w23
    bl   letters
    leave

center:                         ; w1 y, x2 text, w3 color, w4 scale
    mov  x5, x2
    mov  w0, #W
    mov  w6, #6
    mul  w6, w6, w4
.more:
    ldrb w7, [x5], #1
    cbz  w7, .counted
    sub  w0, w0, w6
    b    .more
.counted:
    asr  w0, w0, #1
    b    text

number:                         ; w0 x, w1 y, w2 value: five digits
    adrl x3, digits + 5
    strb wzr, [x3]
    mov  w4, #5
    mov  w5, #10
.digit:
    udiv w6, w2, w5
    msub w7, w6, w5, w2
    add  w7, w7, #'0'
    strb w7, [x3, #-1]!
    mov  w2, w6
    subs w4, w4, #1
    b.ne .digit
    mov  x2, x3
    mov  w3, #CREAM
    mov  w4, #1
    b    text

backdrop:                       ; x0 = image: 256 colors, then pixels
    ; dim the colors, two channels at a time
    adrl x1, shades
    get  w2, bright
    mov  w3, #256
.shade:
    ldr  w4, [x0], #4
    and  w5, w4, #0xff00ff
    and  w6, w4, #0xff00
    mul  w5, w5, w2
    mul  w6, w6, w2
    lsr  w5, w5, #8
    lsr  w6, w6, #8
    and  w5, w5, #0xff00ff
    and  w6, w6, #0xff00
    orr  w5, w5, w6
    str  w5, [x1], #4
    subs w3, w3, #1
    b.ne .shade

    adrl x1, shades
    adrl x2, fb
    get  w3, frame
    get  w4, shake
    get  w5, drams
    get  w6, state
    cmp  w6, #1
    csel w5, w5, wzr, eq
    subs w5, w5, #3
    csel w5, w5, wzr, gt        ; w5 = bourbons past the Peak
    mov  w7, #0                 ; row
.row:
    ; past the Peak the walls breathe
    add  w8, w7, w7, lsl #1
    add  w8, w8, w3, lsl #1
    and  w8, w8, #127
    subs w8, w8, #64
    cneg w8, w8, mi
    sub  w8, w8, #32
    mul  w8, w8, w5
    asr  w8, w8, #3
    cbz  w4, .steady
    and  w9, w3, #2
    sub  w9, w9, #1
    add  w9, w9, w9, lsl #1
    add  w8, w8, w9
.steady:
    cmp  w8, #0
    add  w9, w8, #W
    csel w8, w9, w8, lt         ; w8 = first column, wrapped
    mov  w9, #W
.col:
    ldrb w10, [x0, w8, uxtw]
    ldr  w10, [x1, w10, uxtw #2]
    str  w10, [x2], #4
    add  w8, w8, #1
    cmp  w8, #W
    csel w8, wzr, w8, eq
    subs w9, w9, #1
    b.ne .col
    add  x0, x0, #W
    add  w7, w7, #1
    cmp  w7, #H
    b.ne .row
    ret

halo:                           ; w0 x, w1 y of the center
    adrl x2, fb
    mov  w3, #W
    mov  w4, #GOLD
    get  w5, frame
    mov  w6, #-21               ; dy
.row:
    mov  w7, #-21               ; dx
.col:
    mul  w8, w6, w6
    madd w8, w7, w7, w8
    sub  w9, w8, #225           ; the ring: radius 15 to 17
    cmp  w9, #64
    b.ls .plot
    tbz  w5, #3, .skip          ; the rays flicker
    sub  w9, w8, #324
    cmp  w9, #117
    b.hi .skip
    cbz  w6, .plot
    cbz  w7, .plot
    cmp  w6, w7
    b.eq .plot
    cmn  w6, w7
    b.ne .skip
.plot:
    add  w9, w0, w7
    add  w10, w1, w6
    cmp  w9, #W
    b.hs .skip
    cmp  w10, #H
    b.hs .skip
    madd w9, w10, w3, w9
    str  w4, [x2, w9, uxtw #2]
.skip:
    add  w7, w7, #1
    cmp  w7, #21
    b.le .col
    add  w6, w6, #1
    cmp  w6, #21
    b.le .row
    ret

render:
    enter
    get  w19, state
    adrl x0, arbiter_img
    adrl x1, crypt_img
    cmp  w19, #0
    csel x0, x0, x1, eq
    bl   backdrop
    cbnz w19, .game

    mov  w1, #12
    adrl x2, t_name
    mov  w3, #GOLD
    mov  w4, #3
    bl   center
    mov  w1, #166
    adrl x2, t_rule1
    mov  w3, #CREAM
    mov  w4, #1
    bl   center
    get  w0, frame
    tbnz w0, #5, .done
    mov  w1, #182
    adrl x2, t_rule2
    mov  w3, #EMBER
    mov  w4, #1
    bl   center
    b    .done

.game:
    adrl x20, objs
    mov  w21, #MAXOBJ
.object:
    ldp  w0, w1, [x20]          ; kind, x
    ldr  w3, [x20, #8]
    add  x20, x20, #16
    cbz  w0, .none
    adrl x2, spr_crate
    adrl x4, spr_glass
    adrl x5, spr_manual
    cmp  w0, #2
    csel x2, x4, x2, eq
    csel x2, x5, x2, hi
    ldrb w4, [x2]
    ldrb w5, [x2, #1]
    asr  w0, w1, #8
    asr  w1, w3, #8
    sub  w0, w0, w4, lsr #1
    sub  w1, w1, w5, lsr #1
    bl   blit
.none:
    subs w21, w21, #1
    b.ne .object

    get  w22, px_
    asr  w22, w22, #8           ; w22 = the Arbiter's x
    get  w23, drams
    cmp  w19, #1
    b.ne .over
    cmp  w23, #3
    b.ne .plain
    mov  w0, w22
    mov  w1, #FLOOR - 5
    bl   halo
.plain:
    get  w0, mercy              ; blink while forgiven
    tbnz w0, #2, .hud
    get  w0, frame
    get  w1, pvx
    cmp  w1, #0
    cneg w1, w1, lt
    cmp  w1, #128
    cset w1, hi
    and  w1, w1, w0, lsr #2     ; a small bounce when walking
    mov  w2, #FLOOR - 12
    sub  w1, w2, w1
    sub  w0, w22, #10
    adrl x2, spr_arbiter
    bl   blit

.hud:
    mov  w0, #8
    mov  w1, #8
    adrl x2, t_score
    mov  w3, #DUST
    mov  w4, #1
    bl   text
    mov  w0, #44
    mov  w1, #8
    get  w2, score
    bl   number
    mov  w21, #0
.candle:
    get  w0, lives
    cmp  w21, w0
    b.hs .candles
    mov  w0, #10
    mul  w0, w0, w21
    add  w0, w0, #146
    mov  w1, #5
    adrl x2, spr_candle
    bl   blit
    add  w21, w21, #1
    b    .candle
.candles:
    mov  w21, #0
.dram:
    mov  w0, #10
    mul  w0, w0, w21
    add  w0, w0, #262
    mov  w1, #7
    adrl x2, spr_dram
    adrl x3, spr_dry
    cmp  w21, w23
    csel x2, x2, x3, lo
    bl   blit
    add  w21, w21, #1
    cmp  w21, #5
    b.ne .dram
    mov  w0, #283               ; the third glass is the one that matters
    mov  w1, #15
    adrl x2, spr_mark
    bl   blit

    get  w0, sayfor
    cbz  w0, .done
    get  w0, saying
    adrl x2, messages
    add  x2, x2, x0, lsl #3
    ldur x2, [x2, #-8]
    mov  w1, #56
    mov  w3, #GOLD
    mov  w4, #2
    bl   center
    b    .done

.over:
    mov  w1, #48
    adrl x2, t_over
    mov  w3, #EMBER
    mov  w4, #5
    bl   center
    mov  w1, #96
    adrl x2, t_why
    mov  w3, #CREAM
    mov  w4, #1
    bl   center
    mov  w0, #127
    mov  w1, #116
    adrl x2, t_score
    mov  w3, #DUST
    mov  w4, #1
    bl   text
    mov  w0, #163
    mov  w1, #116
    get  w2, score
    bl   number
    mov  w0, #127
    mov  w1, #128
    adrl x2, t_best
    mov  w3, #DUST
    mov  w4, #1
    bl   text
    mov  w0, #163
    mov  w1, #128
    get  w2, best
    bl   number
    get  w0, frame
    tbnz w0, #5, .done
    mov  w1, #156
    adrl x2, t_again
    mov  w3, #GOLD
    mov  w4, #1
    bl   center
.done:
    leave

; Every sound is a square wave, drawn into memory with a WAV header on it.
make_waves:
    enter
    mov  w19, #0
.sound:
    adrl x20, waves             ; x20 = this sound's bytes
    mov  w0, #WAVLEN
    umaddl x20, w19, w0, x20
    adrl x0, wav_header
    mov  x1, #0
.header:
    ldrb w2, [x0, x1]
    strb w2, [x20, x1]
    add  x1, x1, #1
    cmp  x1, #44
    b.ne .header
    adrl x21, tones
    mov  w0, #12
    umaddl x21, w19, w0, x21
    ldp  w0, w1, [x21]          ; pitch, slide
    ldr  w2, [x21, #8]          ; length
    mov  w3, #0                 ; sample
    mov  w4, #0                 ; phase
    add  x5, x20, #44
    mov  w9, #SNDLEN
.sample:
    mov  w6, #128
    cmp  w3, w2
    b.hs .silent
    sub  w7, w2, w3             ; fade as it goes
    mov  w8, #36
    mul  w7, w7, w8
    udiv w7, w7, w2
    tst  w4, #1 << 23
    cneg w7, w7, ne
    add  w6, w6, w7
.silent:
    strb w6, [x5], #1
    add  w4, w4, w0
    add  w0, w0, w1
    add  w3, w3, #1
    cmp  w3, w9
    b.ne .sample
    add  w19, w19, #1
    cmp  w19, #NSOUND
    b.ne .sound
    leave

; ------------------------------------------------------------------- platform
%macro invoke 1                 ; call an imported function
    adrp x16, %1
    ldr  x16, [x16, :lo12:%1]
    blr  x16
%endmacro

%ifdef HEADLESS
; For tests: each byte of input is one frame of held keys. At the end of the
; input, write out the picture and the variables.
extern read
extern write
extern exit

_start:
    mov  w0, #0xbad
    put  w0, rng
.frame:
    mov  x0, #0
    adrl x1, digits
    mov  x2, #1
    invoke read
    cmp  x0, #1
    b.ne .end
    adrl x1, digits
    ldrb w0, [x1]
    bl   tick
    b    .frame
.end:
    bl   render
    mov  x0, #1
    adrl x1, fb
    mov  x2, #vars_end - fb
    invoke write
    mov  x0, #0
    invoke exit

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

%macro class 1                  ; x0 = a class, by name
    adrl x0, %1
    invoke objc_getClass
%endmacro
%macro send 1                   ; [x0 %1 x2 x3 x4 x5], also d0 to d3
    adrl x1, %1
    bl   message
%endmacro

section .text
message:
    stp  x29, x30, [sp, #-96]!
    stp  x0, x2, [sp, #16]
    stp  x3, x4, [sp, #32]
    str  x5, [sp, #48]
    stp  d0, d1, [sp, #64]
    stp  d2, d3, [sp, #80]
    mov  x0, x1
    invoke sel_registerName
    mov  x1, x0
    ldp  x0, x2, [sp, #16]
    ldp  x3, x4, [sp, #32]
    ldr  x5, [sp, #48]
    ldp  d0, d1, [sp, #64]
    ldp  d2, d3, [sp, #80]
    ldp  x29, x30, [sp], #96
    adrp x16, objc_msgSend
    ldr  x16, [x16, :lo12:objc_msgSend]
    br   x16

string:                         ; x0 = an NSString made from x2
    stp  x29, x30, [sp, #-32]!
    str  x2, [sp, #16]
    class c_string
    ldr  x2, [sp, #16]
    send s_utf8
    send s_retain
    ldp  x29, x30, [sp], #32
    ret

load_sounds:
    enter
    mov  w19, #0
.sound:
    class c_data
    adrl x2, waves
    mov  w3, #WAVLEN
    umaddl x2, w19, w3, x2
    mov  x3, #WAVLEN
    send s_bytes
    mov  x21, x0
    class c_sound
    send s_alloc
    mov  x2, x21
    send s_init_data
    adrl x1, sounds
    str  x0, [x1, w19, uxtw #3]
    add  w19, w19, #1
    cmp  w19, #NSOUND
    b.ne .sound
    leave

_start:
    stp  x29, x30, [sp, #-16]!
    invoke objc_autoreleasePoolPush
    invoke NSApplicationLoad
    mrs  x0, cntvct_el0
    orr  w0, w0, #1
    put  w0, rng

    class c_app
    send s_shared
    put  x0, app
    mov  x2, #0                 ; a regular application, with a Dock icon
    send s_policy
    get  x0, app
    send s_launch

    class c_window
    send s_alloc
    fmov d0, xzr
    fmov d1, xzr
    mov  x2, #W * 3
    scvtf d2, x2
    mov  x2, #H * 3
    scvtf d3, x2
    mov  x2, #15                ; titled, closable, miniaturizable, resizable
    mov  x3, #2                 ; buffered
    mov  x4, #0
    send s_init_window
    put  x0, window
    mov  x2, #0
    send s_keep
    adrl x2, t_window
    bl   string
    mov  x2, x0
    get  x0, window
    send s_title
    mov  x2, #W
    scvtf d0, x2
    mov  x2, #H
    scvtf d1, x2
    get  x0, window
    send s_aspect
    get  x0, window
    send s_center

    class c_layer
    send s_layer
    send s_retain
    put  x0, layer
    adrl x2, t_nearest
    bl   string
    mov  x2, x0
    get  x0, layer
    send s_magnify
    get  x0, window
    send s_view
    mov  x19, x0
    get  x2, layer
    send s_set_layer
    mov  x0, x19
    mov  x2, #1
    send s_wants_layer

    invoke CGColorSpaceCreateDeviceRGB
    mov  x5, x0
    adrl x0, fb
    mov  x1, #W
    mov  x2, #H
    mov  x3, #8
    mov  x4, #W * 4
    mov  x6, #0x2006            ; little-endian, ignore the top byte
    invoke CGBitmapContextCreate
    put  x0, canvas
    bl   make_waves
    bl   load_sounds
    adrl x2, t_mode
    bl   string
    put  x0, mode

    get  x0, window
    mov  x2, #0
    send s_front
    get  x0, app
    mov  x2, #1
    send s_activate
    invoke CFAbsoluteTimeGetCurrent
    put  d0, due

.frame:
    invoke objc_autoreleasePoolPush
    mov  x19, x0
.poll:                          ; listen until the next frame is due
    class c_date
    get  d0, due
    send s_date
    mov  x3, x0
    get  x0, app
    mov  x2, #-1
    get  x4, mode
    mov  x5, #1
    send s_next
    cbz  x0, .due
    mov  x20, x0
    send s_type
    sub  x21, x0, #10           ; 0 key down, 1 key up
    cmp  x21, #1
    b.ls .key
    get  x0, app
    mov  x2, x20
    send s_send
    b    .poll

.key:
    mov  x0, x20
    send s_code
    and  w22, w0, #0xffff
    mov  x0, x20
    send s_flags
    tbz  x0, #20, .no_command   ; Command-Q and Command-W
    sub  w1, w22, #12
    cmp  w1, #1
    b.ls .quit
.no_command:
    cmp  w22, #53               ; escape
    b.eq .quit
    adrl x1, keymap
.lookup:
    ldrb w2, [x1], #1
    ldrb w3, [x1], #1
    cbz  w3, .poll
    cmp  w2, w22
    b.ne .lookup
    get  w0, keys
    orr  w4, w0, w3
    bic  w5, w0, w3
    cmp  w21, #0
    csel w0, w4, w5, eq
    put  w0, keys
    b    .poll

.due:
    get  x0, window             ; closed?
    send s_visible
    tst  w0, #0xff
    b.ne .open
    get  x0, window
    send s_minimized
    tst  w0, #0xff
    b.eq .quit
.open:
    get  x0, app                ; hold still while another window has the keys
    send s_active
    tst  w0, #0xff
    b.ne .active
    put  wzr, keys
    get  w0, state
    cmp  w0, #1
    b.eq .paused
.active:
    get  w0, keys
    bl   tick
    get  w0, sound
    cbz  w0, .paused
    adrl x1, sounds
    sub  w0, w0, #1
    ldr  x20, [x1, w0, uxtw #3]
    mov  x0, x20
    send s_stop
    mov  x0, x20
    send s_play
.paused:
    bl   render

    get  x0, canvas
    invoke CGBitmapContextCreateImage
    mov  x20, x0
    class c_transaction
    mov  x21, x0
    send s_begin
    mov  x0, x21
    mov  x2, #1
    send s_no_fade
    get  x0, layer
    mov  x2, x20
    send s_contents
    mov  x0, x21
    send s_commit
    mov  x0, x20
    invoke CGImageRelease
    mov  x0, x19
    invoke objc_autoreleasePoolPop

    ; sixty times a second, forgiving the odd long pause
    invoke CFAbsoluteTimeGetCurrent
    get  d1, due
    mov  x0, #60
    scvtf d2, x0
    fmov d3, #1.0
    fdiv d2, d3, d2
    fadd d1, d1, d2
    fsub d3, d0, d1
    fmov d2, #0.125
    fcmp d3, d2
    fcsel d1, d0, d1, gt
    put  d1, due
    b    .frame

.quit:
    mov  x0, #0
    invoke exit

%else ; ------------------------------------------------------------- Windows
%include "bourbon.win.asm"

section .text
window_proc:                    ; x0 window, w1 message, x2 wParam, x3 lParam
    cmp  w1, #WM_KEYDOWN
    b.eq .key
    cmp  w1, #WM_KEYUP
    b.eq .key
    cmp  w1, #WM_KILLFOCUS
    b.eq .blur
    cmp  w1, #WM_DESTROY
    b.eq .leave
    adrp x16, DefWindowProcA
    ldr  x16, [x16, :lo12:DefWindowProcA]
    br   x16
.key:
    cmp  w2, #27                ; escape
    b.eq .leave
    adrl x8, keymap
.lookup:
    ldrb w9, [x8], #1
    ldrb w10, [x8], #1
    cbz  w10, .handled
    cmp  w9, w2
    b.ne .lookup
    get  w11, keys
    orr  w12, w11, w10
    bic  w13, w11, w10
    cmp  w1, #WM_KEYDOWN
    csel w11, w12, w13, eq
    put  w11, keys
.handled:
    mov  x0, #0
    ret
.blur:
    put  wzr, keys
    b    .handled
.leave:
    stp  x29, x30, [sp, #-16]!
    mov  w0, #0
    invoke PostQuitMessage
    ldp  x29, x30, [sp], #16
    b    .handled

_start:
    sub  sp, sp, #48            ; for arguments past the eighth
    adrl x0, now
    invoke QueryPerformanceCounter
    get  x0, now
    put  x0, due
    orr  w0, w0, #1
    put  w0, rng
    adrl x0, second
    invoke QueryPerformanceFrequency
    mov  w0, #1                 ; let Sleep be brief
    invoke timeBeginPeriod

    ; three screen pixels to each of ours, more on dense screens
    invoke SetProcessDPIAware
    invoke GetDpiForSystem
    mov  w1, #10
    mul  w1, w0, w1
    put  w1, area + 8
    mov  w1, #25
    mul  w1, w0, w1
    lsr  w1, w1, #2
    put  w1, area + 12
    adrl x0, area
    mov  w1, #STYLE
    mov  w2, #0
    invoke AdjustWindowRect

    mov  x0, #0
    invoke GetModuleHandleA
    put  x0, class_module
    mov  x0, #0
    mov  x1, #32512             ; the arrow
    invoke LoadCursorA
    put  x0, class_cursor
    mov  w0, #4                 ; black
    invoke GetStockObject
    put  x0, class_brush
    adrl x0, class
    invoke RegisterClassExA

    str  xzr, [sp]              ; parent
    str  xzr, [sp, #8]          ; menu
    get  x0, class_module
    str  x0, [sp, #16]
    str  xzr, [sp, #24]
    adrl x8, area
    ldp  w9, w10, [x8]
    ldp  w6, w7, [x8, #8]
    sub  w6, w6, w9
    sub  w7, w7, w10
    mov  w0, #0
    adrl x1, t_class
    adrl x2, t_window
    mov  w3, #STYLE | VISIBLE
    mov  w4, #ANYWHERE
    mov  w5, #ANYWHERE
    invoke CreateWindowExA
    put  x0, window
    cbz  x0, .quit
    invoke GetDC
    put  x0, canvas
    mov  w1, #3                 ; drop pixels rather than blend them
    invoke SetStretchBltMode
    bl   make_waves

.poll:
    adrl x0, msg
    mov  x1, #0
    mov  w2, #0
    mov  w3, #0
    mov  w4, #1                 ; remove it from the queue
    invoke PeekMessageA
    cbz  w0, .due
    get  w0, msg + 8
    cmp  w0, #WM_QUIT
    b.eq .quit
    adrl x0, msg
    invoke DispatchMessageA
    b    .poll

.due:                           ; hold still while another window has the keys
    invoke GetForegroundWindow
    get  x1, window
    cmp  x0, x1
    b.eq .active
    put  wzr, keys
    get  w0, state
    cmp  w0, #1
    b.eq .paused
.active:
    get  w0, keys
    bl   tick
    get  w0, sound
    cbz  w0, .paused
    sub  w0, w0, #1
    adrl x1, waves
    mov  w2, #WAVLEN
    umaddl x0, w0, w2, x1
    mov  x1, #0
    mov  w2, #7                 ; from memory, in the background, or not at all
    invoke PlaySoundA
.paused:
    bl   render

    ; the largest 8 by 5 picture that fits, in the middle
    get  x0, window
    adrl x1, area
    invoke GetClientRect
    adrl x8, area
    ldp  w8, w9, [x8, #8]       ; room
    mov  w10, #5
    mov  w11, #8
    mul  w12, w8, w10
    udiv w4, w12, w11           ; height, if it is as wide as the window
    mov  w3, w8
    cmp  w4, w9
    b.ls .fits
    mov  w4, w9
    mul  w12, w9, w11
    udiv w3, w12, w10
.fits:
    sub  w1, w8, w3
    lsr  w1, w1, #1
    sub  w2, w9, w4
    lsr  w2, w2, #1
    mov  w5, #0
    mov  w6, #0
    mov  w7, #W
    mov  w8, #H
    str  x8, [sp]
    adrl x8, fb
    str  x8, [sp, #8]
    adrl x8, bitmap
    str  x8, [sp, #16]
    str  xzr, [sp, #24]
    mov  w8, #SRCCOPY
    str  x8, [sp, #32]
    get  x0, canvas
    invoke StretchDIBits

    ; sixty times a second, forgiving the odd long pause
    get  x19, second
    mov  x0, #60
    udiv x0, x19, x0
    get  x20, due
    add  x20, x20, x0
.wait:
    adrl x0, now
    invoke QueryPerformanceCounter
    get  x0, now
    subs x1, x0, x20
    b.ge .on_time
    mov  w0, #1
    invoke Sleep
    b    .wait
.on_time:
    cmp  x1, x19, lsr #3
    csel x20, x0, x20, gt
    put  x20, due
    b    .poll

.quit:
    mov  w0, #0
    invoke ExitProcess
%endif
