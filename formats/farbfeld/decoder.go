// Package farbfeld reads and writes the Farbfeld image format.
package farbfeld

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

type Decoder struct{}

func init() { picsetgo.Register(Decoder{}) }

func (Decoder) Format() string { return "farbfeld" }

func (Decoder) DecoderFeatures() picsetgo.DecoderFeatures {
	return picsetgo.DecoderFeatures{
		MaxBitDepth: 16, SupportsTransparency: new(true),
		SupportsAnimation: new(false), SupportsHDR: new(false),
		SupportsMipmaps: new(false), SupportsMultipleImages: new(false),
		SupportsEmbeddedPreview: new(false),
	}
}

func (Decoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{
		Format:      "farbfeld",
		Description: "farbfeld lossless RGBA format",
		Extensions:  []string{".ff"},
		MimeTypes:   []string{"image/x-farbfeld"},
	}
}

func (Decoder) Match(data []byte) bool {
	return len(data) >= 8 && string(data[:8]) == "farbfeld"
}

func (d Decoder) Decode(data []byte) (*picsetgo.Image, error) {
	return d.decode(data, false)
}

func (d Decoder) decode(data []byte, owned bool) (*picsetgo.Image, error) {
	if !d.Match(data) {
		return nil, errors.New("not a farbfeld image")
	}
	if len(data) < 16 {
		return nil, errors.New("truncated farbfeld header")
	}
	width := int(binary.BigEndian.Uint32(data[8:12]))
	height := int(binary.BigEndian.Uint32(data[12:16]))
	if width <= 0 || height <= 0 {
		return nil, fmt.Errorf("invalid dimensions %dx%d", width, height)
	}
	pixels, err := imagelimit.PixelCount(width, height)
	if err != nil {
		return nil, err
	}
	pixelBytes, err := imagelimit.Bytes(pixels, 8)
	if err != nil {
		return nil, err
	}
	expected, err := imagelimit.Add(16, pixelBytes)
	if err != nil {
		return nil, err
	}
	if len(data) < expected {
		return nil, fmt.Errorf("truncated farbfeld data: got %d bytes, need %d", len(data), expected)
	}

	// Farbfeld already has NRGBA64 byte order. Reuse an owned input buffer
	// when it ends at the raster, so trailing data never stays pinned.
	pix := data[16:expected:expected]
	if !owned || expected != len(data) {
		pix = bytes.Clone(pix)
	}
	img := &image.NRGBA64{Pix: pix, Stride: width * 8, Rect: image.Rect(0, 0, width, height)}

	var warnings []string
	if extra := len(data) - expected; extra > 0 {
		warnings = append(warnings, fmt.Sprintf("farbfeld has %d extra bytes after the %dx%d raster; ignored trailing data", extra, width, height))
	}
	return &picsetgo.Image{Image: img, Warnings: warnings, Format: "farbfeld", Meta: map[string]any{"width": width, "height": height}}, nil
}

func (Decoder) ImageConfig(data []byte) (image.Config, error) {
	return DecodeConfig(bytes.NewReader(data))
}

func (d Decoder) MatchHeader(data []byte) bool { return d.Match(data) }
