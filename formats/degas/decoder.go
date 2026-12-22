// Package degas registers a decoder for Atari ST DEGAS and DEGAS Elite images.
package degas

import (
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/bitplane"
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
		Format:      "degas",
		Description: "Atari ST DEGAS and DEGAS Elite image",
		Extensions:  []string{".pi1", ".pi2", ".pi3", ".pc1", ".pc2", ".pc3"},
	}
}

func (Decoder) Match(data []byte) bool {
	if !matchesHeader(data) {
		return false
	}
	// A raw screen can start with the same two bytes. Count complete
	// PackBits packets without allocating a destination for identification.
	return binary.BigEndian.Uint16(data[:2])&compressedFlag == 0 || walkPackBits(data[headerSize:], nil, screenDataSize) == nil
}

func matchesHeader(data []byte) bool {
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
	name   string
	width  int
	height int
	planes int
}

func (d Decoder) Decode(data []byte) (*picsetgo.Image, error) {
	if !matchesHeader(data) {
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

	var img *image.Paletted
	mode := "uncompressed"
	if compressed {
		mode = "compressed"
		var planar [screenDataSize]byte
		if err := unpackPackBits(data[headerSize:], planar[:]); err != nil {
			return nil, err
		}
		img = image.NewPaletted(image.Rect(0, 0, res.width, res.height), palette)
		bitplane.DecodePlaneRows(img.Pix, planar[:], res.width, res.planes)
	} else {
		img = image.NewPaletted(image.Rect(0, 0, res.width, res.height), palette)
		bitplane.DecodeInterleaved(img.Pix, data[headerSize:headerSize+screenDataSize], res.planes)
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
		return resolution{name: "low", width: 320, height: 200, planes: 4}, nil
	case 1:
		return resolution{name: "medium", width: 640, height: 200, planes: 2}, nil
	case 2:
		return resolution{name: "high", width: 640, height: 400, planes: 1}, nil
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

func unpackPackBits(src, dst []byte) error {
	return walkPackBits(src, dst, len(dst))
}

func walkPackBits(src, dst []byte, size int) error {
	written := 0
	for i := 0; i < len(src) && written < size; {
		n := int(int8(src[i]))
		i++
		switch {
		case n >= 0:
			count := n + 1
			if count > len(src)-i {
				return errors.New("DEGAS PackBits literal overruns input")
			}
			// Legacy DEGAS accepts a final packet extending past the screen.
			if dst != nil {
				copy(dst[written:], src[i:i+count])
			}
			written += min(count, size-written)
			i += count
		case n != -128:
			if i >= len(src) {
				return errors.New("DEGAS PackBits repeat missing byte")
			}
			end := written + min(1-n, size-written)
			if dst != nil {
				for j := written; j < end; j++ {
					dst[j] = src[i]
				}
			}
			written = end
			i++
		}
	}
	if written < size {
		return fmt.Errorf("DEGAS PackBits output too short: got %d bytes, need %d", written, size)
	}
	return nil
}

func (d Decoder) ImageConfig(data []byte) (image.Config, error) {
	if !d.Match(data) {
		return image.Config{}, image.ErrFormat
	}
	res, err := resolutionFor(int(binary.BigEndian.Uint16(data[:2]) & 3))
	return image.Config{Width: res.width, Height: res.height}, err
}
