//go:build js && wasm

package main

import "github.com/rabenauge/picsetgo/formats/webp"

func init() {
	webpOptions = func(setting int) any {
		if setting == -1 {
			return &webp.EncodeOptions{LowMemory: true}
		}
		return &webp.EncodeOptions{Quality: setting}
	}
}
