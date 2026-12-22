// Package bmp decodes and encodes BMP/Windows bitmap files.
package bmp

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"image"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/dib"
)

type Decoder struct{}

func init() { picsetgo.Register(Decoder{}) }

func (Decoder) Format() string { return "bmp" }

func (Decoder) DecoderFeatures() picsetgo.DecoderFeatures {
	return picsetgo.DecoderFeatures{
		MaxBitDepth: 8, SupportsTransparency: new(true),
		SupportsAnimation: new(false), SupportsHDR: new(false),
		SupportsMipmaps: new(false), SupportsMultipleImages: new(false),
		SupportsEmbeddedPreview: new(false),
	}
}

func (Decoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{
		Format:      "bmp",
		Description: "BMP / Windows bitmap image format",
		Extensions:  []string{".bmp"},
		MimeTypes:   []string{"image/bmp"},
	}
}

func (Decoder) Match(data []byte) bool {
	return len(data) >= 2 && data[0] == 'B' && data[1] == 'M'
}

func (d Decoder) Decode(data []byte) (*picsetgo.Image, error) {
	return d.decode(data, false)
}

// Preview preserves the fourth BI_RGB byte in Windows V4/V5 bitmaps,
// matching the Go desktop decoder's alpha interpretation.
func (d Decoder) Preview(ctx context.Context, data []byte, o picsetgo.PreviewOptions) (*picsetgo.Image, error) {
	return d.decode(data, true)
}

func (d Decoder) decode(data []byte, preview bool) (*picsetgo.Image, error) {
	if !d.Match(data) {
		return nil, errors.New("not a BMP image")
	}
	if len(data) < 14 {
		return nil, errors.New("truncated BMP file header")
	}
	pixelOffset := uint64(binary.LittleEndian.Uint32(data[10:14]))
	if pixelOffset <= 14 || pixelOffset > uint64(len(data)) {
		return nil, errors.New("invalid BMP pixel data offset")
	}
	decoded, err := dib.Decode(data[14:], dib.Options{PreviewAlpha: preview, PixelOffset: int(pixelOffset) - 14})
	if err != nil {
		return nil, fmt.Errorf("BMP: %w", err)
	}
	var warnings []string
	if size := binary.LittleEndian.Uint32(data[2:6]); uint64(size) != uint64(len(data)) {
		warnings = append(warnings, fmt.Sprintf("BMP header declares a file size of %d bytes, actual size is %d; decoded using the available data", size, len(data)))
	}
	if binary.LittleEndian.Uint32(data[6:10]) != 0 {
		warnings = append(warnings, "BMP file header has nonzero reserved fields; ignored them")
	}
	bounds := decoded.Image.Bounds()
	return &picsetgo.Image{Image: decoded.Image, Warnings: warnings, Format: d.Format(), Meta: map[string]any{
		"width": bounds.Dx(), "height": bounds.Dy(), "bitCount": decoded.BitCount,
	}}, nil
}

func (Decoder) ImageConfig(data []byte) (image.Config, error) {
	return DecodeConfig(bytes.NewReader(data))
}

func (d Decoder) MatchHeader(data []byte) bool { return d.Match(data) }
