package main

import "github.com/rabenauge/picsetgo/formats/gtx"

func init() {
	matchGTXTexture = (gtx.Decoder{}).MatchSignature
	decodeGTXTexture = gtx.DecodeTexture
}
