//go:build js && wasm

package main

import "github.com/rabenauge/picsetgo/formats/tga"

func init() {
	tgaOptions = func(rle int) any { return &tga.EncodeOptions{RLE: rle == 1} }
}
