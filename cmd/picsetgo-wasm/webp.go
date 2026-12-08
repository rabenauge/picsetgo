//go:build js && wasm

package main

import "github.com/rabenauge/picsetgo/formats/webp"

func init() {
	webpOptions = func(quality int) any { return &webp.EncodeOptions{Quality: quality} }
}
