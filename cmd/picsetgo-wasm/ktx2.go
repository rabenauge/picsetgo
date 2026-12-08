//go:build js && wasm

package main

import "github.com/rabenauge/picsetgo/formats/ktx2"

func init() {
	ktx2Options = func(bitrate int) any { return &ktx2.EncodeOptions{PVRTC2BPP: bitrate} }
}
