//go:build js && wasm

package main

import (
	"errors"
	"syscall/js"
)

// Retain the original integer shortcut for uncompressed mipmaps.
func parseTextureOptions(v js.Value, build func(int, string) any) (any, error) {
	var compression string
	if v.Type() == js.TypeObject {
		keys := js.Global().Get("Object").Call("keys", v)
		for i := range keys.Length() {
			switch keys.Index(i).String() {
			case "compression", "mipmaps":
			default:
				return nil, errors.New("expected texture compression and mipmaps, with metadata transfer passed separately")
			}
		}
		if c := v.Get("compression"); !c.IsUndefined() {
			if c.Type() != js.TypeString {
				return nil, errors.New("expected a texture compression name")
			}
			compression = c.String()
		}
		v = v.Get("mipmaps")
		if v.IsUndefined() {
			return build(0, compression), nil
		}
	}
	if v.Type() != js.TypeNumber || v.Float() != float64(v.Int()) {
		return nil, errors.New("expected an integer texture mipmap count")
	}
	return build(v.Int(), compression), nil
}
