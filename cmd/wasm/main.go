//go:build js && wasm

// Command wasm exposes the real assembler to the website.
package main

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"syscall/js"

	"schism/asm"
	"schism/examples"
)

func main() {
	js.Global().Set("schismAssemble", js.FuncOf(func(_ js.Value, a []js.Value) (ret any) {
		type out struct {
			OK      bool           `json:"ok"`
			Errors  []asm.Error    `json:"errors,omitempty"`
			Listing []asm.Line     `json:"listing,omitempty"`
			Sizes   map[string]int `json:"sizes,omitempty"`
			Size    int            `json:"size"`
		}
		var o out
		obj := js.Global().Get("Object").New()
		t, err := asm.ParseTarget(a[1].String())
		var r *asm.Result
		if err == nil {
			r, err = asm.Assemble("game.asm", a[0].String(), asm.Options{Target: t, Name: "game"})
		}
		if err != nil {
			var es asm.Errors
			if !errors.As(err, &es) {
				es = asm.Errors{{Line: 1, Msg: err.Error()}}
			}
			o.Errors = es
		} else {
			o.OK, o.Size, o.Sizes = true, len(r.Binary), r.Sizes
			for _, l := range r.Listing {
				l.Hex = hex.EncodeToString(l.Bytes)
				o.Listing = append(o.Listing, l)
			}
			b := js.Global().Get("Uint8Array").New(len(r.Binary))
			js.CopyBytesToJS(b, r.Binary)
			obj.Set("binary", b)
		}
		s, _ := json.Marshal(o)
		obj.Set("json", string(s))
		return obj
	}))
	js.Global().Set("schismExample", js.FuncOf(func(_ js.Value, a []js.Value) any {
		b, err := examples.FS.ReadFile(a[0].String())
		if err != nil {
			return nil
		}
		return string(b)
	}))
	js.Global().Get("document").Call("dispatchEvent", js.Global().Get("Event").New("schism-ready"))
	select {}
}
