package main

import "github.com/rabenauge/picsetgo/formats/basis"

func init() {
	matchBasisTexture = (basis.Decoder{}).MatchSignature
	decodeBasisMipmap = basis.DecodeMipLevel
}
