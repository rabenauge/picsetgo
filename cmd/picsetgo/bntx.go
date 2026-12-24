package main

import "github.com/rabenauge/picsetgo/formats/bntx"

func init() {
	matchBNTXTexture = (bntx.Decoder{}).MatchSignature
	decodeBNTXTexture = bntx.DecodeTexture
}
