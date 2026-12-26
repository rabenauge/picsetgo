package main

import "github.com/rabenauge/picsetgo/formats/ctpk"

func init() {
	matchCTPKTexture = (ctpk.Decoder{}).MatchSignature
	decodeCTPKTexture = ctpk.DecodeTexture
}
