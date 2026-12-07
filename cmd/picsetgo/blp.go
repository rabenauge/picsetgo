package main

import "github.com/rabenauge/picsetgo/formats/blp"

func init() {
	matchBLPTexture = (blp.Decoder{}).MatchSignature
	decodeBLPMipmap = blp.DecodeMipLevel
}
