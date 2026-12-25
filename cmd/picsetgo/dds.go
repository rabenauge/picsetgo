package main

import "github.com/rabenauge/picsetgo/formats/dds"

func init() {
	decodeDDSMipmap = dds.DecodeMipLevel
	ddsEncodeOptions = func(mipmaps int, linear bool, compression string) any {
		opts := &dds.EncodeOptions{Mipmaps: mipmaps, Compression: compression}
		if linear {
			opts.SRGB = new(false)
		}
		return opts
	}
}
