//go:build js && wasm

package main

import "github.com/rabenauge/picsetgo/formats/gnf"

func init() {
	gnfOptions = func(mipmaps int, compression string) any {
		return &gnf.EncodeOptions{Mipmaps: mipmaps, Compression: compression}
	}
}
