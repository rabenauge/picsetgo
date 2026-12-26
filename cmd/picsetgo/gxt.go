package main

import "github.com/rabenauge/picsetgo/formats/gxt"

func init() {
	matchGXTTexture = (gxt.Decoder{}).MatchSignature
	decodeGXTTexture = gxt.DecodeTexture
}
