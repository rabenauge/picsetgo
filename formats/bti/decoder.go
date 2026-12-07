// Package bti reads standalone GameCube and Wii Binary Texture Images.
package bti

import (
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"
	"math/bits"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/gxtexture"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/imagereader"
)

const headerSize = 32

// Decoder reads the largest mip level of a BTI texture.
type Decoder struct{}

func init() { picsetgo.Register(Decoder{}) }

func (Decoder) Format() string { return "bti" }

func (d Decoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{
		Format: d.Format(), Description: "GameCube/Wii Binary Texture Image",
		Extensions: []string{".bti"}, MimeTypes: []string{"image/x-nintendo-bti"},
	}
}

func (d Decoder) Match(data []byte) bool { return d.MatchStructure(data) }

func (Decoder) MatchStructure(data []byte) bool {
	h, err := parseHeader(data)
	if err != nil {
		return false
	}
	// Standalone files end with the texture or palette, sometimes padded to
	// a 32-byte GX boundary. BTI has no magic to distinguish embedded headers.
	end := h.end()
	length := int64(len(data))
	return length == end || length == (end+31)&^31
}

type texture struct {
	width, height, mipmaps   int
	format                   gxtexture.PixelFormat
	paletteFormat            gxtexture.PaletteFormat
	paletteEntries           int
	paletteStart, paletteEnd int64
	dataStart, dataEnd       int64
}

func (h texture) end() int64 { return max(h.dataEnd, h.paletteEnd) }

func parseHeader(data []byte) (texture, error) {
	var h texture
	if len(data) < headerSize {
		return h, io.ErrUnexpectedEOF
	}
	h.format = gxtexture.PixelFormat(data[0])
	h.width = int(binary.BigEndian.Uint16(data[2:4]))
	h.height = int(binary.BigEndian.Uint16(data[4:6]))
	if err := imagelimit.Dimensions(h.width, h.height); err != nil {
		return h, err
	}
	if data[6] > 2 || data[7] > 2 || data[8] > 1 || data[20] > 5 || data[21] > 1 {
		return h, errors.New("invalid BTI sampler or palette flags")
	}
	h.mipmaps = int(data[24])
	// Some single-level files leave the image count at zero.
	if h.mipmaps == 0 && data[16] == 0 && data[23] == 0 {
		h.mipmaps = 1
	}
	if h.mipmaps < 1 || h.mipmaps > bits.Len(uint(max(h.width, h.height))) {
		return h, errors.New("invalid BTI mipmap count")
	}

	h.dataStart = int64(binary.BigEndian.Uint32(data[28:32]))
	if h.dataStart < headerSize {
		return h, errors.New("invalid BTI texture offset")
	}
	h.dataEnd = h.dataStart
	for level := range h.mipmaps {
		size, err := h.format.ByteSize(max(1, h.width>>level), max(1, h.height>>level))
		if err != nil {
			return h, err
		}
		h.dataEnd += int64(size)
	}

	h.paletteEntries = int(binary.BigEndian.Uint16(data[10:12]))
	if limit := h.format.PaletteLimit(); limit > 0 {
		h.paletteFormat = gxtexture.PaletteFormat(data[9])
		h.paletteStart = int64(binary.BigEndian.Uint32(data[12:16]))
		h.paletteEnd = h.paletteStart + int64(2*h.paletteEntries)
		if h.paletteFormat > gxtexture.PaletteRGB5A3 || h.paletteEntries < 1 || h.paletteEntries > limit {
			return h, errors.New("invalid BTI palette format or entry count")
		}
		if h.paletteStart < headerSize || (h.paletteStart < h.dataEnd && h.dataStart < h.paletteEnd) {
			return h, errors.New("invalid or overlapping BTI palette offset")
		}
	} else if h.paletteEntries != 0 || data[8] != 0 {
		return h, errors.New("unexpected BTI palette for nonindexed texture")
	}
	if h.end() > imagelimit.MaxBytes {
		return h, errors.New("BTI texture layout exceeds input limit")
	}
	return h, nil
}

func (d Decoder) Decode(data []byte) (*picsetgo.Image, error) {
	if len(data) > imagelimit.MaxBytes {
		return nil, imagelimit.ErrInputTooLarge
	}
	h, err := parseHeader(data)
	if err != nil {
		return nil, err
	}
	if h.end() > int64(len(data)) {
		return nil, fmt.Errorf("BTI texture or palette: %w", io.ErrUnexpectedEOF)
	}
	var palette []color.NRGBA
	meta := map[string]any{
		"width": h.width, "height": h.height, "pixelFormat": h.format.String(),
		"mipLevel": 0, "mipmapCount": h.mipmaps,
	}
	if h.paletteEntries > 0 {
		palette, err = gxtexture.DecodePalette(h.paletteFormat, data[h.paletteStart:h.paletteEnd])
		if err != nil {
			return nil, err
		}
		meta["paletteEntries"], meta["paletteFormat"] = h.paletteEntries, h.paletteFormat.String()
	}
	pixels, err := gxtexture.DecodePixels(h.format, h.width, h.height, data[h.dataStart:h.dataEnd], palette)
	if err != nil {
		return nil, err
	}
	return &picsetgo.Image{Image: pixels, Format: d.Format(), Meta: meta}, nil
}

// Decode reads the base image of a BTI texture.
func Decode(r io.Reader) (image.Image, error) { return imagereader.Decode(r, Decoder{}) }

// DecodeConfig reads the dimensions and color model from the 32-byte BTI header.
func DecodeConfig(r io.Reader) (image.Config, error) {
	data, err := imagereader.Header(r, headerSize)
	if err != nil {
		return image.Config{}, err
	}
	h, err := parseHeader(data)
	if err != nil {
		return image.Config{}, err
	}
	return image.Config{Width: h.width, Height: h.height, ColorModel: color.NRGBAModel}, nil
}
