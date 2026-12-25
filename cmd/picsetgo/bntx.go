package main

import "github.com/rabenauge/picsetgo/formats/bntx"

func init() {
	matchBNTXTexture = (bntx.Decoder{}).MatchSignature
	decodeBNTXTexture = bntx.DecodeTexture
	bntxEncodeOptions = func(name string, mipmaps int, linear bool) any {
		opts := &bntx.EncodeOptions{Name: name, Mipmaps: mipmaps}
		if linear {
			opts.SRGB = new(false)
		}
		return opts
	}
}
