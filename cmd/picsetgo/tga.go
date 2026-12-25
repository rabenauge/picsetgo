package main

import "github.com/rabenauge/picsetgo/formats/tga"

func init() { tgaRLEOptions = func() any { return &tga.EncodeOptions{RLE: true} } }
