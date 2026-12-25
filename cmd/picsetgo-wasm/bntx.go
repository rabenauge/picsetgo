//go:build js && wasm

package main

import "github.com/rabenauge/picsetgo/formats/bntx"

func init() {
	bntxOptions = func(mipmaps int) any { return &bntx.EncodeOptions{Mipmaps: mipmaps} }
}
