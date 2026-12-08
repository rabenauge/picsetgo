//go:build js && wasm

package main

import "github.com/rabenauge/picsetgo/formats/tim"

func init() {
	timOptions = func(depth int) any { return &tim.EncodeOptions{BitDepth: depth} }
}
