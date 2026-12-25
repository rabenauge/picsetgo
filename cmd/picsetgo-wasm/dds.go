//go:build js && wasm

package main

import "github.com/rabenauge/picsetgo/formats/dds"

func init() {
	ddsOptions = func(mipmaps int, compression string) any {
		return &dds.EncodeOptions{Mipmaps: mipmaps, Compression: compression}
	}
}
