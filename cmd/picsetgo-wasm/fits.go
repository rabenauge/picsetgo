//go:build js && wasm

package main

import "github.com/rabenauge/picsetgo/formats/fits"

func init() {
	fitsOptions = func(bitpix int) any { return &fits.EncodeOptions{Bitpix: bitpix} }
}
