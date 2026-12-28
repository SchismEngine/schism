; bourbon.art.asm - the parts of THE THIRD BOURBON that take no side:
; variables, colors, sprites, letters and words. Both versions include this.

W       equ 320
H       equ 200
FLOOR   equ 176                 ; the height at which the Arbiter stands
MAXOBJ  equ 24
HOLD    equ 480                 ; frames a bourbon lasts

section .bss
align 16
fb      resd W * H              ; the picture, one 0x00RRGGBB per pixel
shades  resd 256                ; the backdrop's colors at today's brightness
vars:
rng     resd 1
frame   resd 1
state   resd 1                  ; 0 title, 1 playing, 2 over
held    resd 1                  ; keys down last frame
px_     resd 1                  ; the Arbiter's position, in 1/256 pixels
pvx     resd 1                  ; and velocity
score   resd 1
best    resd 1
lives   resd 1
drams   resd 1                  ; bourbons aboard, 0 to 5
hold    resd 1                  ; frames until one wears off
spawn   resd 1                  ; frames until something falls
clock   resd 1                  ; frames played this game
mercy   resd 1                  ; frames of safety after a hit
shake   resd 1
bright  resd 1
saying  resd 1                  ; which message, and for how long
sayfor  resd 1
sound   resd 1                  ; set by the game, played by the platform
objs    resd MAXOBJ * 4         ; kind, x, y, falling speed
vars_end:
digits  resb 8
WAVLEN  equ 44 + SNDLEN
waves   resb WAVLEN * NSOUND    ; every sound, as a WAV file in memory

; keys, as passed to tick
LEFT    equ 1
RIGHT   equ 2
GO      equ 4

section .rodata
align 4
colors: ; a        b         c         d         e         f         g
    dd 0x1b0706, 0x4a0f0c, 0x8f1d16, 0xc8362a, 0xe3b08a, 0xa8714f, 0xf2b33d
    ;  h         i         j         k         l         m         n
    dd 0xd5822a, 0xbcd3d6, 0xf4e7d7, 0x050202, 0x8a5a33, 0x4a2c18, 0xb98350
    ;  o         p         q         r         s         t         u
    dd 0x3a2a2a, 0x7a625c, 0x1f6247, 0x8fae97, 0xff6a45, 0xcba896, 0xffe08a
GOLD    equ 0xf2b33d
CREAM   equ 0xf4e7d7
EMBER   equ 0xff6a45
DUST    equ 0xcba896

; Sprites are width, height, then one letter per pixel. A dot is nothing.

spr_arbiter:
    db 20, 24
    db "........cccc........"
    db "......ccddddcc......"
    db ".....cddddddddc....."
    db "....cdddccccdddc...."
    db "....cddckkkkcddc...."
    db "...cddckkkkkkcddc..."
    db "...cddckkkkkkcddc..."
    db "...cddckkkkkkcddc..."
    db "...ccddckkkkcddcc..."
    db "....ccddckkcddcc...."
    db "....bccccccccccb...."
    db "...bcddccccccddcb..."
    db "..bcdddcccccccddcb.."
    db ".bcdddcccccccccddcb."
    db "bcdddccccbbccccdddcb"
    db "bcddcccccbbcccccddcb"
    db "ebccbbcccbbcccbbccbe"
    db "eeb.bccccbbccccb.bee"
    db "ee..bccccbbccccb..ee"
    db "....bccccbbccccb...."
    db "...bcccccbbcccccb..."
    db "...bccbccbbccbccb..."
    db "..bbccbccbbccbccbb.."
    db "..bbbbbbbbbbbbbbbb.."

spr_crate:
    db 16, 16
    db "mmmmmmmmmmmmmmmm"
    db "mnnnnnnnnnnnnnnm"
    db "mnllllllllllllmm"
    db "mnllljjlljjlllmm"
    db "mnlljlllllljllmm"
    db "mnlljlllllljllmm"
    db "mnljjlllllljjlmm"
    db "mnlljlllllljllmm"
    db "mnlljlllllljllmm"
    db "mnllljjlljjlllmm"
    db "mnllllllllllllmm"
    db "mmmmmmmmmmmmmmmm"
    db "mnllllllllllllmm"
    db "mnllllllllllllmm"
    db "mmmmmmmmmmmmmmmm"
    db "mkkkkkkkkkkkkkkm"

spr_glass:
    db 12, 13
    db "i..........i"
    db "ij.........i"
    db "ij.........i"
    db "ij.........i"
    db ".iuuuuuuuui."
    db ".ighhhhhhhi."
    db ".ighhhhhhhi."
    db ".ighhhhhhhi."
    db ".ighhhhhhhi."
    db ".ighhhhhhhi."
    db ".iihhhhhhii."
    db ".iiiiiiiiii."
    db "..iiiiiiii.."

spr_manual:
    db 14, 12
    db ".tjjjj..jjjjt."
    db "tjjjjjttjjjjjt"
    db "tjmmmjttjmmmjt"
    db "tjjjjjttjjjjjt"
    db "tjmmjjttjmmmjt"
    db "tjjjjjttjjjjjt"
    db "tjmmmjttjjmmjt"
    db "tjjjjjttjjjjjt"
    db "tjmmmjttjmmjjt"
    db "tjjjjjttjjjjjt"
    db "ctjjjjttjjjjtc"
    db "cccccccccccccc"

spr_candle:
    db 6, 11
    db "..u..."
    db "..u..."
    db ".ugu.."
    db ".ggg.."
    db "..s..."
    db "jjjjj."
    db "jjjjt."
    db "jjjjt."
    db "jjjjt."
    db "jjjjt."
    db "ppppp."

spr_dram:
    db 8, 6
    db "i......i"
    db "ihhhhhhi"
    db "ihhhhhhi"
    db "ihhhhhhi"
    db ".ihhhhi."
    db ".iiiiii."

spr_dry:
    db 8, 6
    db "p......p"
    db "p......p"
    db "p......p"
    db "p......p"
    db ".p....p."
    db ".pppppp."

spr_mark:
    db 5, 3
    db "..g.."
    db ".ggg."
    db "ggggg"

; Letters are five columns of seven pixels, lowest bit on top.
font:
    db 0x00, 0x00, 0x00, 0x00, 0x00    ; space
    db 0x00, 0x00, 0x5F, 0x00, 0x00    ; !
    db 0x00, 0x07, 0x00, 0x07, 0x00    ; "
    db 0x14, 0x7F, 0x14, 0x7F, 0x14    ; #
    db 0x24, 0x2A, 0x7F, 0x2A, 0x12    ; $
    db 0x23, 0x13, 0x08, 0x64, 0x62    ; %
    db 0x36, 0x49, 0x56, 0x20, 0x50    ; &
    db 0x00, 0x08, 0x07, 0x03, 0x00    ; '
    db 0x00, 0x1C, 0x22, 0x41, 0x00    ; (
    db 0x00, 0x41, 0x22, 0x1C, 0x00    ; )
    db 0x2A, 0x1C, 0x7F, 0x1C, 0x2A    ; *
    db 0x08, 0x08, 0x3E, 0x08, 0x08    ; +
    db 0x00, 0x80, 0x70, 0x30, 0x00    ; ,
    db 0x08, 0x08, 0x08, 0x08, 0x08    ; -
    db 0x00, 0x00, 0x60, 0x60, 0x00    ; .
    db 0x20, 0x10, 0x08, 0x04, 0x02    ; /
    db 0x3E, 0x51, 0x49, 0x45, 0x3E    ; 0
    db 0x00, 0x42, 0x7F, 0x40, 0x00    ; 1
    db 0x72, 0x49, 0x49, 0x49, 0x46    ; 2
    db 0x21, 0x41, 0x49, 0x4D, 0x33    ; 3
    db 0x18, 0x14, 0x12, 0x7F, 0x10    ; 4
    db 0x27, 0x45, 0x45, 0x45, 0x39    ; 5
    db 0x3C, 0x4A, 0x49, 0x49, 0x31    ; 6
    db 0x41, 0x21, 0x11, 0x09, 0x07    ; 7
    db 0x36, 0x49, 0x49, 0x49, 0x36    ; 8
    db 0x46, 0x49, 0x49, 0x29, 0x1E    ; 9
    db 0x00, 0x00, 0x14, 0x00, 0x00    ; :
    db 0x00, 0x40, 0x34, 0x00, 0x00    ; ;
    db 0x00, 0x08, 0x14, 0x22, 0x41    ; <
    db 0x14, 0x14, 0x14, 0x14, 0x14    ; =
    db 0x00, 0x41, 0x22, 0x14, 0x08    ; >
    db 0x02, 0x01, 0x59, 0x09, 0x06    ; ?
    db 0x3E, 0x41, 0x5D, 0x59, 0x4E    ; @
    db 0x7C, 0x12, 0x11, 0x12, 0x7C    ; A
    db 0x7F, 0x49, 0x49, 0x49, 0x36    ; B
    db 0x3E, 0x41, 0x41, 0x41, 0x22    ; C
    db 0x7F, 0x41, 0x41, 0x41, 0x3E    ; D
    db 0x7F, 0x49, 0x49, 0x49, 0x41    ; E
    db 0x7F, 0x09, 0x09, 0x09, 0x01    ; F
    db 0x3E, 0x41, 0x41, 0x51, 0x73    ; G
    db 0x7F, 0x08, 0x08, 0x08, 0x7F    ; H
    db 0x00, 0x41, 0x7F, 0x41, 0x00    ; I
    db 0x20, 0x40, 0x41, 0x3F, 0x01    ; J
    db 0x7F, 0x08, 0x14, 0x22, 0x41    ; K
    db 0x7F, 0x40, 0x40, 0x40, 0x40    ; L
    db 0x7F, 0x02, 0x1C, 0x02, 0x7F    ; M
    db 0x7F, 0x04, 0x08, 0x10, 0x7F    ; N
    db 0x3E, 0x41, 0x41, 0x41, 0x3E    ; O
    db 0x7F, 0x09, 0x09, 0x09, 0x06    ; P
    db 0x3E, 0x41, 0x51, 0x21, 0x5E    ; Q
    db 0x7F, 0x09, 0x19, 0x29, 0x46    ; R
    db 0x26, 0x49, 0x49, 0x49, 0x32    ; S
    db 0x03, 0x01, 0x7F, 0x01, 0x03    ; T
    db 0x3F, 0x40, 0x40, 0x40, 0x3F    ; U
    db 0x1F, 0x20, 0x40, 0x20, 0x1F    ; V
    db 0x3F, 0x40, 0x38, 0x40, 0x3F    ; W
    db 0x63, 0x14, 0x08, 0x14, 0x63    ; X
    db 0x03, 0x04, 0x78, 0x04, 0x03    ; Y
    db 0x61, 0x59, 0x49, 0x4D, 0x43    ; Z

t_name:   db "THE THIRD BOURBON", 0
t_rule1:  db "CATCH EXACTLY THREE. DODGE THE DEPENDENCIES.", 0
t_rule2:  db "ARROWS MOVE. SPACE BEGINS.", 0
t_over:   db "BURIED", 0
t_why:    db "YOUR DEPENDENCIES HAVE RESOLVED YOU.", 0
t_again:  db "SPACE TO REPENT", 0
t_score:  db "SCORE", 0
t_best:   db "BEST", 0
m_peak:   db "THE VOICE SPEAKS", 0
m_far:    db "TOO FAR. LEFT IS RIGHT.", 0
m_hit:    db "TRANSITIVE DEPENDENCY!", 0
m_fade:   db "THE VOICE FADES", 0

; two backdrops, AI-generated with Higgsfield
arbiter_img: incbin "arbiter.raw"
crypt_img:   incbin "crypt.raw"

align 4
wav_header:
    db "RIFF"
    dd WAVLEN - 8
    db "WAVEfmt "
    dd 16
    dw 1, 1                     ; plain samples, one channel
    dd 22050, 22050
    dw 1, 8                     ; one byte each
    db "data"
    dd SNDLEN

section .data
align 8
messages: dq m_peak, m_far, m_hit, m_fade

; Sounds: starting pitch, change per sample, length. Pitches are Hz * 761.
NSOUND  equ 5
SNDLEN  equ 11025
tones:
    dd 400000,   30, 3000       ; 1 a glass is caught
    dd 170000,  -14, 9000       ; 2 a crate lands
    dd 300000,   50, 11000      ; 3 the Voice speaks
    dd 800000,    0, 1500       ; 4 a manual is read
    dd 260000,  -20, 11000      ; 5 the end
