// Package gxtexture handles tiled GameCube and Wii GX texture data.
package gxtexture

import (
	"fmt"
	"strings"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

// PixelFormat is a GameCube/Wii GX texture format.
type PixelFormat uint32

const (
	I4     PixelFormat = 0x00
	I8     PixelFormat = 0x01
	IA4    PixelFormat = 0x02
	IA8    PixelFormat = 0x03
	RGB565 PixelFormat = 0x04
	RGB5A3 PixelFormat = 0x05
	RGBA8  PixelFormat = 0x06
	C4     PixelFormat = 0x08
	C8     PixelFormat = 0x09
	C14X2  PixelFormat = 0x0A
	CMPR   PixelFormat = 0x0E
)

var pixelNames = [...]string{
	I4: "I4", I8: "I8", IA4: "IA4", IA8: "IA8", RGB565: "RGB565", RGB5A3: "RGB5A3",
	RGBA8: "RGBA8", C4: "C4", C8: "C8", C14X2: "C14X2", CMPR: "CMPR",
}

func (f PixelFormat) String() string {
	if f < PixelFormat(len(pixelNames)) && pixelNames[f] != "" {
		return pixelNames[f]
	}
	return fmt.Sprintf("0x%X", uint32(f))
}

// ParsePixelFormat parses a GX pixel format name case-insensitively.
func ParsePixelFormat(name string) (PixelFormat, error) {
	switch name = strings.ToUpper(strings.TrimSpace(name)); name {
	case "RGBA32":
		return RGBA8, nil
	case "CI4":
		return C4, nil
	case "CI8":
		return C8, nil
	case "CI14", "CI14X2":
		return C14X2, nil
	}
	for format, n := range pixelNames {
		if name == n && n != "" {
			return PixelFormat(format), nil
		}
	}
	return 0, fmt.Errorf("unknown GX pixel format %q", name)
}

func (f PixelFormat) Layout() (blockWidth, blockHeight, blockBytes int) {
	switch f {
	case I4, C4, CMPR:
		return 8, 8, 32
	case I8, IA4, C8:
		return 8, 4, 32
	case IA8, RGB565, RGB5A3, C14X2:
		return 4, 4, 32
	case RGBA8:
		return 4, 4, 64
	default:
		return 0, 0, 0
	}
}

func (f PixelFormat) PaletteLimit() int {
	switch f {
	case C4:
		return 16
	case C8:
		return 256
	case C14X2:
		return 16384
	default:
		return 0
	}
}

// ByteSize includes the padding to complete tiles at the right and bottom edges.
func (f PixelFormat) ByteSize(w, h int) (int, error) {
	if err := imagelimit.Dimensions(w, h); err != nil {
		return 0, err
	}
	tw, th, n := f.Layout()
	if n == 0 {
		return 0, fmt.Errorf("unsupported GX pixel format %s", f)
	}
	return imagelimit.Bytes((w+tw-1)/tw, (h+th-1)/th, n)
}

// PaletteFormat is a GX texture lookup table format.
type PaletteFormat uint32

const (
	PaletteIA8 PaletteFormat = iota
	PaletteRGB565
	PaletteRGB5A3
)

var paletteNames = [...]string{"IA8", "RGB565", "RGB5A3"}

func (f PaletteFormat) String() string {
	if f < PaletteFormat(len(paletteNames)) {
		return paletteNames[f]
	}
	return fmt.Sprintf("0x%X", uint32(f))
}

// ParsePaletteFormat parses a GX palette format name case-insensitively.
func ParsePaletteFormat(name string) (PaletteFormat, error) {
	name = strings.ToUpper(strings.TrimSpace(name))
	for format, n := range paletteNames {
		if name == n {
			return PaletteFormat(format), nil
		}
	}
	return 0, fmt.Errorf("unknown GX palette format %q", name)
}
