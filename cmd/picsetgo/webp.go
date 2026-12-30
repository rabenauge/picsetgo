package main

import "github.com/rabenauge/picsetgo/formats/webp"

func init() {
	webpOptions = func(quality int, lowMemory, fast bool) any {
		return &webp.EncodeOptions{Quality: quality, LowMemory: lowMemory, Fast: fast}
	}
}
