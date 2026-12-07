// Package tpl reads and writes GameCube and Wii Texture Palette Library files.
package tpl

import (
	"math/bits"

	"github.com/rabenauge/picsetgo/internal/gxtexture"
)

const (
	magic             = "\x00\x20\xaf\x30"
	fileHeaderSize    = 12
	descriptorSize    = 8
	textureHeaderSize = 36
	paletteHeaderSize = 12
	tileAlignment     = 32
	maxGXDimension    = 1024
)

// PixelFormat is a GameCube/Wii GX texture format.
type PixelFormat gxtexture.PixelFormat

const (
	I4     = PixelFormat(gxtexture.I4)
	I8     = PixelFormat(gxtexture.I8)
	IA4    = PixelFormat(gxtexture.IA4)
	IA8    = PixelFormat(gxtexture.IA8)
	RGB565 = PixelFormat(gxtexture.RGB565)
	RGB5A3 = PixelFormat(gxtexture.RGB5A3)
	RGBA8  = PixelFormat(gxtexture.RGBA8)
	C4     = PixelFormat(gxtexture.C4)
	C8     = PixelFormat(gxtexture.C8)
	C14X2  = PixelFormat(gxtexture.C14X2)
	CMPR   = PixelFormat(gxtexture.CMPR)
)

func (f PixelFormat) String() string { return gxtexture.PixelFormat(f).String() }

func (f PixelFormat) layout() (blockWidth, blockHeight, blockBytes int) {
	return gxtexture.PixelFormat(f).Layout()
}

func (f PixelFormat) paletteLimit() int { return gxtexture.PixelFormat(f).PaletteLimit() }

func (f PixelFormat) byteSize(w, h int) (int, error) { return gxtexture.PixelFormat(f).ByteSize(w, h) }

// ParsePixelFormat parses a GX pixel format name case-insensitively.
func ParsePixelFormat(name string) (PixelFormat, error) {
	f, err := gxtexture.ParsePixelFormat(name)
	return PixelFormat(f), err
}

// PaletteFormat is a GX texture lookup table format.
type PaletteFormat gxtexture.PaletteFormat

const (
	PaletteIA8    = PaletteFormat(gxtexture.PaletteIA8)
	PaletteRGB565 = PaletteFormat(gxtexture.PaletteRGB565)
	PaletteRGB5A3 = PaletteFormat(gxtexture.PaletteRGB5A3)
)

func (f PaletteFormat) String() string { return gxtexture.PaletteFormat(f).String() }

// ParsePaletteFormat parses a GX palette format name case-insensitively.
func ParsePaletteFormat(name string) (PaletteFormat, error) {
	f, err := gxtexture.ParsePaletteFormat(name)
	return PaletteFormat(f), err
}

func maxMipLevel(w, h int) int { return bits.Len(uint(max(w, h))) - 1 }

func mipSize(w, h, level int) (int, int) { return max(1, w>>level), max(1, h>>level) }
