package main

import "github.com/rabenauge/picsetgo/formats/ktx2"

func init() {
	matchKTX2Texture = (ktx2.Decoder{}).MatchSignature
	decodeKTX2Mipmap = ktx2.DecodeMipLevel
	ktx2EncodeOptions = func(mipmaps, pvrtc2BPP int) any { return &ktx2.EncodeOptions{Mipmaps: mipmaps, PVRTC2BPP: pvrtc2BPP} }
}
