package main

import "github.com/rabenauge/picsetgo/formats/gnf"

func init() {
	matchGNFTexture = (gnf.Decoder{}).MatchSignature
	decodeGNFTexture = gnf.DecodeTexture
	gnfEncodeOptions = func(mipmaps int, linear bool, compression string) any {
		opts := &gnf.EncodeOptions{Mipmaps: mipmaps, Compression: compression}
		if linear {
			opts.SRGB = new(false)
		}
		return opts
	}
}
