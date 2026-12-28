; bourbon.win.asm - names and storage for the Windows window, shared by both versions.

gui                             ; no console, please

extern ExitProcess
extern GetModuleHandleA
extern QueryPerformanceCounter
extern QueryPerformanceFrequency
extern Sleep
extern SetProcessDPIAware,  "user32.dll"
extern GetDpiForSystem,     "user32.dll"
extern LoadCursorA,         "user32.dll"
extern RegisterClassExA,    "user32.dll"
extern AdjustWindowRect,    "user32.dll"
extern CreateWindowExA,     "user32.dll"
extern DefWindowProcA,      "user32.dll"
extern PostQuitMessage,     "user32.dll"
extern PeekMessageA,        "user32.dll"
extern DispatchMessageA,    "user32.dll"
extern GetForegroundWindow, "user32.dll"
extern GetClientRect,       "user32.dll"
extern GetDC,               "user32.dll"
extern GetStockObject,      "gdi32.dll"
extern SetStretchBltMode,   "gdi32.dll"
extern StretchDIBits,       "gdi32.dll"
extern PlaySoundA,          "winmm.dll"
extern timeBeginPeriod,     "winmm.dll"

WM_DESTROY      equ 0x02
WM_KILLFOCUS    equ 0x08
WM_QUIT         equ 0x12
WM_KEYDOWN      equ 0x100
WM_KEYUP        equ 0x101
STYLE           equ 0xcf0000    ; WS_OVERLAPPEDWINDOW
VISIBLE         equ 0x10000000
ANYWHERE        equ 0x80000000  ; CW_USEDEFAULT
SRCCOPY         equ 0xcc0020

section .bss
align 16
window  resq 1
canvas  resq 1                  ; the window's device context
now     resq 1
due     resq 1                  ; when the next frame should appear
second  resq 1                  ; clock ticks in one
msg     resb 48                 ; MSG: the message is at 8, its wParam at 16
area    resd 4                  ; RECT: left, top, right, bottom
keys    resd 1

section .data
align 8
class:                          ; WNDCLASSEXA
    dd 80, 0x23                 ; redraw when resized, keep one device context
    dq window_proc
    dd 0, 0
class_module: dq 0
    dq 0
class_cursor: dq 0
class_brush:  dq 0
    dq 0, t_class, 0

section .rodata
align 4
bitmap: ; BITMAPINFOHEADER. A negative height puts the first row on top.
    dd 40, W, -H
    dw 1, 32
    dd 0, 0, 0, 0, 0, 0

keymap: ; virtual key, what it means
    db 0x25, LEFT, 'A', LEFT, 0x27, RIGHT, 'D', RIGHT, 0x20, GO, 0x0d, GO, 0, 0

t_class:        db "Schism", 0
t_window:       db "The Third Bourbon", 0
