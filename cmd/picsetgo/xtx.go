package main

import "github.com/rabenauge/picsetgo/formats/xtx"

func init() {
	matchXTXTexture = (xtx.Decoder{}).MatchSignature
	decodeXTXTexture = xtx.DecodeTexture
}
