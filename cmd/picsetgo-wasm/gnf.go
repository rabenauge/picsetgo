//go:build js && wasm

package main

import (
	"errors"
	"syscall/js"

	"github.com/rabenauge/picsetgo/formats/gnf"
)

func init() { gnfOptions = parseGNFOptions }

// Retain the original integer shortcut for uncompressed mipmaps.
func parseGNFOptions(v js.Value) (any, error) {
	opts := &gnf.EncodeOptions{}
	if v.Type() == js.TypeObject {
		keys := js.Global().Get("Object").Call("keys", v)
		for i := range keys.Length() {
			switch keys.Index(i).String() {
			case "compression", "mipmaps":
			default:
				return nil, errors.New("expected GNF compression and mipmaps, with metadata transfer passed separately")
			}
		}
		if c := v.Get("compression"); !c.IsUndefined() {
			if c.Type() != js.TypeString {
				return nil, errors.New("expected a GNF compression name")
			}
			opts.Compression = c.String()
		}
		v = v.Get("mipmaps")
		if v.IsUndefined() {
			return opts, nil
		}
	}
	if v.Type() != js.TypeNumber || v.Float() != float64(v.Int()) {
		return nil, errors.New("expected an integer GNF mipmap count")
	}
	opts.Mipmaps = v.Int()
	return opts, nil
}
