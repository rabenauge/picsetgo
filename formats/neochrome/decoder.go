// Package neochrome registers a decoder for Atari ST NEOchrome images.
package neochrome

import (
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"strings"

	"github.com/rabenauge/picsetgo"
)

const (
	headerSize     = 128
	screenDataSize = 32000
	neoSize        = headerSize + screenDataSize
)

type Decoder struct{}

func init() { picsetgo.Register(Decoder{}) }

func (Decoder) Format() string { return "neochrome" }

func (Decoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{
		Format:      "neochrome",
		Description: "Atari ST NEOchrome image",
		Extensions:  []string{".neo"},
	}
}

func (Decoder) Match(data []byte) bool {
	if len(data) != neoSize {
		return false
	}
	flag := binary.BigEndian.Uint16(data[0:2])
	res := binary.BigEndian.Uint16(data[2:4])
	return flag == 0 && res <= 2
}

type resolution struct {
	name             string
	width            int
	height           int
	planes           int
	rowBytesPerPlane int
}

func (d Decoder) Decode(data []byte) (*picsetgo.Image, error) {
	if !d.Match(data) {
		return nil, errors.New("not a NEOchrome image")
	}

	resID := int(binary.BigEndian.Uint16(data[2:4]))
	res, err := resolutionFor(resID)
	if err != nil {
		return nil, err
	}
	palWords := readPaletteWords(data[4:36])
	palette := neochromePalette(resID, palWords)
	img := renderScreenMemory(res, palette, data[headerSize:])

	return &picsetgo.Image{
		Image:  img,
		Format: d.Format(),
		Meta: map[string]any{
			"width":           res.width,
			"height":          res.height,
			"resolution":      res.name,
			"planes":          res.planes,
			"paletteBits":     3,
			"filename":        neochromeFilename(data[36:48]),
			"animationValid":  binary.BigEndian.Uint16(data[48:50])&0x8000 != 0,
			"animationActive": binary.BigEndian.Uint16(data[50:52])&0x8000 != 0,
		},
	}, nil
}

func resolutionFor(id int) (resolution, error) {
	switch id {
	case 0:
		return resolution{name: "low", width: 320, height: 200, planes: 4, rowBytesPerPlane: 40}, nil
	case 1:
		return resolution{name: "medium", width: 640, height: 200, planes: 2, rowBytesPerPlane: 80}, nil
	case 2:
		return resolution{name: "high", width: 640, height: 400, planes: 1, rowBytesPerPlane: 80}, nil
	default:
		return resolution{}, fmt.Errorf("unsupported NEOchrome resolution %d", id)
	}
}

func readPaletteWords(data []byte) [16]uint16 {
	var pal [16]uint16
	for i := range pal {
		pal[i] = binary.BigEndian.Uint16(data[i*2 : i*2+2])
	}
	return pal
}

func neochromePalette(resID int, words [16]uint16) color.Palette {
	if resID == 2 {
		return color.Palette{color.Black, color.White}
	}

	pal := make(color.Palette, 16)
	for i, w := range words {
		w &= 0x0777
		r := scale3Bit(uint8((w >> 8) & 0x07))
		g := scale3Bit(uint8((w >> 4) & 0x07))
		b := scale3Bit(uint8(w & 0x07))
		pal[i] = color.RGBA{R: r, G: g, B: b, A: 255}
	}
	return pal
}

func scale3Bit(v uint8) uint8 {
	return uint8((uint16(v) * 255) / 7)
}

func renderScreenMemory(res resolution, pal color.Palette, screen []byte) image.Image {
	img := image.NewPaletted(image.Rect(0, 0, res.width, res.height), pal)
	rowBytes := res.planes * res.rowBytesPerPlane
	groups := res.width / 16
	for y := 0; y < res.height; y++ {
		rowStart := y * rowBytes
		for group := 0; group < groups; group++ {
			groupStart := rowStart + group*res.planes*2
			for bit := 0; bit < 16; bit++ {
				idx := uint8(0)
				mask := uint16(1 << uint(15-bit))
				for plane := 0; plane < res.planes; plane++ {
					word := binary.BigEndian.Uint16(screen[groupStart+plane*2 : groupStart+plane*2+2])
					if word&mask != 0 {
						idx |= 1 << uint(plane)
					}
				}
				img.SetColorIndex(group*16+bit, y, idx)
			}
		}
	}
	return img
}

func neochromeFilename(data []byte) string {
	return strings.TrimRight(string(data), "\x00 ")
}
