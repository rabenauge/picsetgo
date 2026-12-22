// Package atari8scr registers a decoder for Atari 8-bit Graphics 0 screen dumps.
package atari8scr

import (
	"encoding/hex"
	"errors"
	"image"
	"image/color"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/bitplane"
)

const (
	columns         = 40
	rows            = 24
	characterWidth  = 8
	characterHeight = 8
	width           = columns * characterWidth
	height          = rows * characterHeight
	screenSize      = columns * rows
	paddedSize      = 1024
)

type Decoder struct{}

func init() { picsetgo.Register(Decoder{}) }

func (Decoder) Format() string { return "atari8-scr" }

func (Decoder) DecoderFeatures() picsetgo.DecoderFeatures {
	return picsetgo.DecoderFeatures{
		MaxBitDepth: 8, SupportsTransparency: new(false),
		SupportsAnimation: new(false), SupportsHDR: new(false),
		SupportsMipmaps: new(false), SupportsMultipleImages: new(false),
		SupportsEmbeddedPreview: new(false),
	}
}

func (Decoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{
		Format:      "atari8-scr",
		Description: "Atari 8-bit Graphics 0 character screen dump",
		Extensions:  []string{".gr0", ".asc", ".scr"},
	}
}

func (Decoder) Match(data []byte) bool {
	return len(data) == screenSize || len(data) == paddedSize
}

func (d Decoder) Decode(data []byte) (*picsetgo.Image, error) {
	if !d.Match(data) {
		return nil, errors.New("not a 960-byte or 1024-byte Atari 8-bit Graphics 0 screen dump")
	}

	palette := atariPalette()
	bitmap := image.NewPaletted(image.Rect(0, 0, width, height), palette)
	hasInverse := false
	for characterY := 0; characterY < rows; characterY++ {
		for characterX := 0; characterX < columns; characterX++ {
			code := data[characterY*columns+characterX]
			inverse := code&0x80 != 0
			hasInverse = hasInverse || inverse
			glyphOffset := int(code&0x7f) * characterHeight
			offset := characterY*characterHeight*bitmap.Stride + characterX*characterWidth
			for _, bits := range atariCharset[glyphOffset : glyphOffset+characterHeight] {
				if inverse {
					bits = ^bits
				}
				bitplane.PutMonoByte(bitmap.Pix[offset:], bits, 0, 1)
				offset += bitmap.Stride
			}
		}
	}

	return &picsetgo.Image{
		Image:  bitmap,
		Format: d.Format(),
		Meta: map[string]any{
			"width":         width,
			"height":        height,
			"columns":       columns,
			"rows":          rows,
			"mode":          "atari-8bit-graphics-0",
			"charset":       "atari-8bit-standard",
			"colors":        2,
			"defaultColors": true,
			"inverseVideo":  hasInverse,
		},
	}, nil
}

func atariPalette() color.Palette {
	return color.Palette{
		color.RGBA{R: 0x00, G: 0x00, B: 0x00, A: 0xff},
		color.RGBA{R: 0xee, G: 0xee, B: 0xee, A: 0xff},
	}
}

// Standard Atari 8-bit 128-character ROM font, 8 bytes per 8x8 glyph.
// Cross-checked against RECOIL's atari8.fnt resource.
const atariCharsetHex = "0000000000000000001818181800180000666666000000000066ff6666ff6600183e603c067c180000666c18306646001c361c386f663b000018181800000000" +
	"000e1c18181c0e00007038181838700000663cff3c6600000018187e1818000000000000001818300000007e00000000000000000018180000060c1830604000" +
	"003c666e76663c000018381818187e00003c660c18307e00007e0c180c663c00000c1c3c6c7e0c00007e607c06663c00003c607c66663c00007e060c18303000" +
	"003c663c66663c00003c663e060c380000001818001818000000181800181830060c1830180c060000007e00007e00006030180c18306000003c660c18001800" +
	"003c666e6e603e0000183c66667e6600007c667c66667c00003c666060663c0000786c66666c7800007e607c60607e00007e607c60606000003e60606e663e00" +
	"0066667e66666600007e181818187e000006060606663c0000666c78786c66000060606060607e000063777f6b6363000066767e7e6e6600003c666666663c00" +
	"007c66667c606000003c6666666c3600007c66667c6c6600003c603c06063c00007e1818181818000066666666667e0000666666663c18000063636b7f776300" +
	"0066663c3c6666000066663c18181800007e0c1830607e00001e181818181e0000406030180c0600007818181818780000081c3663000000000000000000ff00" +
	"00367f7f3e1c08001818181f1f1818180303030303030303181818f8f8000000181818f8f8181818000000f8f818181803070e1c3870e0c0c0e070381c0e0703" +
	"0103070f1f3f7fff000000000f0f0f0f80c0e0f0f8fcfeff0f0f0f0f00000000f0f0f0f000000000ffff000000000000000000000000ffff00000000f0f0f0f0" +
	"001c1c7777081c000000001f1f181818000000ffff000000181818ffff18181800003c7e7e7e3c0000000000ffffffffc0c0c0c0c0c0c0c0000000ffff181818" +
	"181818ffff000000f0f0f0f0f0f0f0f01818181f1f000000786078607e181e0000183c7e18181800001818187e3c18000018307e3018000000180c7e0c180000" +
	"00183c7e7e3c180000003c063e663e000060607c66667c0000003c6060603c000006063e66663e0000003c667e603c00000e183e1818180000003e66663e067c" +
	"0060607c666666000018003818183c00000600060606063c0060606c786c66000038181818183c000000667f7f6b630000007c666666660000003c6666663c00" +
	"00007c66667c606000003e66663e060600007c666060600000003e603c067c0000187e1818180e000000666666663e0000006666663c18000000636b7f3e3600" +
	"0000663c183c660000006666663e0c7800007e0c18307e0000183c7e7e183c001818181818181818007e787c6e660600081838783818080010181c1e1c181000"

var atariCharset = func() []byte {
	font, err := hex.DecodeString(atariCharsetHex)
	if err != nil || len(font) != 1024 {
		panic("invalid embedded Atari 8-bit character set")
	}
	return font
}()

func (d Decoder) ImageConfig(data []byte) (image.Config, error) {
	if !d.Match(data) {
		return image.Config{}, image.ErrFormat
	}
	return image.Config{Width: width, Height: height}, nil
}
