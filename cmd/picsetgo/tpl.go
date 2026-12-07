package main

import "github.com/rabenauge/picsetgo/formats/tpl"

func init() {
	matchTPLTexture = (tpl.Decoder{}).MatchSignature
	decodeTPLTexture = tpl.DecodeTexture
	tplEncodeOptions = parseTPLEncodeOptions
}

func parseTPLEncodeOptions(pixel, palette string, mipmaps int) (any, error) {
	format, err := tpl.ParsePixelFormat(pixel)
	if err != nil {
		return nil, err
	}
	paletteFormat, err := tpl.ParsePaletteFormat(palette)
	if err != nil {
		return nil, err
	}
	return &tpl.EncodeOptions{Format: format, PaletteFormat: paletteFormat, Mipmaps: mipmaps}, nil
}
