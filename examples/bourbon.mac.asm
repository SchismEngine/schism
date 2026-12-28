; bourbon.mac.asm - names and storage for the macOS window, shared by both versions.

section .bss
align 16
app     resq 1
window  resq 1
layer   resq 1
canvas  resq 1
mode    resq 1
due     resq 1                  ; when the next frame should appear
sounds  resq NSOUND
keys    resd 1

section .rodata
keymap: ; key code, what it means
    db 123, LEFT, 0, LEFT, 124, RIGHT, 2, RIGHT, 49, GO, 36, GO, 0, 0

t_window:       db "The Third Bourbon", 0
t_nearest:      db "nearest", 0
t_mode:         db "kCFRunLoopDefaultMode", 0

c_app:          db "NSApplication", 0
c_window:       db "NSWindow", 0
c_layer:        db "CALayer", 0
c_string:       db "NSString", 0
c_date:         db "NSDate", 0
c_data:         db "NSData", 0
c_sound:        db "NSSound", 0
c_transaction:  db "CATransaction", 0

s_shared:       db "sharedApplication", 0
s_policy:       db "setActivationPolicy:", 0
s_launch:       db "finishLaunching", 0
s_activate:     db "activateIgnoringOtherApps:", 0
s_active:       db "isActive", 0
s_next:         db "nextEventMatchingMask:untilDate:inMode:dequeue:", 0
s_send:         db "sendEvent:", 0
s_type:         db "type", 0
s_code:         db "keyCode", 0
s_flags:        db "modifierFlags", 0
s_alloc:        db "alloc", 0
s_retain:       db "retain", 0
s_init_window:  db "initWithContentRect:styleMask:backing:defer:", 0
s_keep:         db "setReleasedWhenClosed:", 0
s_title:        db "setTitle:", 0
s_aspect:       db "setContentAspectRatio:", 0
s_center:       db "center", 0
s_front:        db "makeKeyAndOrderFront:", 0
s_visible:      db "isVisible", 0
s_minimized:    db "isMiniaturized", 0
s_view:         db "contentView", 0
s_layer:        db "layer", 0
s_set_layer:    db "setLayer:", 0
s_wants_layer:  db "setWantsLayer:", 0
s_magnify:      db "setMagnificationFilter:", 0
s_contents:     db "setContents:", 0
s_begin:        db "begin", 0
s_commit:       db "commit", 0
s_no_fade:      db "setDisableActions:", 0
s_utf8:         db "stringWithUTF8String:", 0
s_date:         db "dateWithTimeIntervalSinceReferenceDate:", 0
s_bytes:        db "dataWithBytes:length:", 0
s_init_data:    db "initWithData:", 0
s_play:         db "play", 0
s_stop:         db "stop", 0
