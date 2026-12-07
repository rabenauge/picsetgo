// Package degas registers a decoder for Atari ST DEGAS and DEGAS Elite images.
package degas

import (
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"

	"github.com/rabenauge/picsetgo"
)

const (
	headerSize     = 34
	screenDataSize = 32000
	degasSize      = headerSize + screenDataSize
	degasEliteSize = degasSize + 32
	compressedFlag = 0x8000
)

type Decoder struct{}

func init() { picsetgo.Register(Decoder{}) }

func (Decoder) Format() string { return "degas" }

func (Decoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{
		Format:      "degas",
		Description: "Atari ST DEGAS and DEGAS Elite image",
		Extensions:  []string{".pi1", ".pi2", ".pi3", ".pc1", ".pc2", ".pc3"},
	}
}

func (Decoder) Match(data []byte) bool {
	if len(data) < headerSize {
		return false
	}
	resWord := binary.BigEndian.Uint16(data[:2])
	res := int(resWord & 0x0003)
	if res > 2 {
		return false
	}
	if resWord&compressedFlag != 0 {
		return len(data) > headerSize
	}
	return len(data) == degasSize || len(data) == degasEliteSize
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
		return nil, errors.New("not a DEGAS image")
	}

	resWord := binary.BigEndian.Uint16(data[:2])
	compressed := resWord&compressedFlag != 0
	resID := int(resWord & 0x0003)
	res, err := resolutionFor(resID)
	if err != nil {
		return nil, err
	}
	palWords := readPaletteWords(data[2:headerSize])
	palette := degasPalette(resID, palWords)

	var img image.Image
	mode := "uncompressed"
	if compressed {
		mode = "compressed"
		var planar [screenDataSize]byte
		if err := unpackPackBits(data[headerSize:], planar[:]); err != nil {
			return nil, err
		}
		img = renderPlanarRows(res, palette, planar[:])
	} else {
		img = renderScreenMemory(res, palette, data[headerSize:headerSize+screenDataSize])
	}

	return &picsetgo.Image{
		Image:  img,
		Format: d.Format(),
		Meta: map[string]any{
			"width":       res.width,
			"height":      res.height,
			"resolution":  res.name,
			"planes":      res.planes,
			"compressed":  compressed,
			"mode":        mode,
			"paletteBits": 3,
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
		return resolution{}, fmt.Errorf("unsupported DEGAS resolution %d", id)
	}
}

func readPaletteWords(data []byte) [16]uint16 {
	var pal [16]uint16
	for i := range pal {
		pal[i] = binary.BigEndian.Uint16(data[i*2 : i*2+2])
	}
	return pal
}

func degasPalette(resID int, words [16]uint16) color.Palette {
	if resID == 2 {
		if words[0]&1 != 0 {
			return color.Palette{color.White, color.Black}
		}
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
			start := y*img.Stride + group*16
			pixels := img.Pix[start : start+16]
			for plane := 0; plane < res.planes; plane++ {
				word := binary.BigEndian.Uint16(screen[groupStart+plane*2:])
				for i := range pixels {
					bit := byte(word>>(15-i)) & 1
					pixels[i] |= bit << plane
				}
			}
		}
	}
	return img
}

func renderPlanarRows(res resolution, pal color.Palette, planar []byte) image.Image {
	img := image.NewPaletted(image.Rect(0, 0, res.width, res.height), pal)
	rowBytes := res.planes * res.rowBytesPerPlane
	for y := 0; y < res.height; y++ {
		rowStart := y * rowBytes
		for x := 0; x < res.width; x++ {
			idx := uint8(0)
			byteOffset := x / 8
			mask := byte(1 << uint(7-(x%8)))
			for plane := 0; plane < res.planes; plane++ {
				planeStart := rowStart + plane*res.rowBytesPerPlane
				if planar[planeStart+byteOffset]&mask != 0 {
					idx |= 1 << uint(plane)
				}
			}
			img.SetColorIndex(x, y, idx)
		}
	}
	return img
}

func unpackPackBits(src, dst []byte) error {
	written := 0
	for i := 0; i < len(src) && written < len(dst); {
		n := int(int8(src[i]))
		i++
		switch {
		case n >= 0:
			count := n + 1
			if count > len(src)-i {
				return errors.New("DEGAS PackBits literal overruns input")
			}
			// Legacy DEGAS accepts a final packet extending past the screen.
			written += copy(dst[written:], src[i:i+count])
			i += count
		case n != -128:
			if i >= len(src) {
				return errors.New("DEGAS PackBits repeat missing byte")
			}
			end := written + min(1-n, len(dst)-written)
			for ; written < end; written++ {
				dst[written] = src[i]
			}
			i++
		}
	}
	if written < len(dst) {
		return fmt.Errorf("DEGAS PackBits output too short: got %d bytes, need %d", written, len(dst))
	}
	return nil
}
