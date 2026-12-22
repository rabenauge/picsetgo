// Package wbmp decodes still Type 0 Wireless Bitmap files.
package wbmp

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/bitplane"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/imagereader"
)

type Decoder struct{}

func init() { picsetgo.Register(Decoder{}) }

func (Decoder) Format() string { return "wbmp" }

func (Decoder) DecoderFeatures() picsetgo.DecoderFeatures {
	return picsetgo.DecoderFeatures{
		MaxBitDepth: 1, SupportsTransparency: new(false),
		SupportsAnimation: new(false), SupportsHDR: new(false),
		SupportsMipmaps: new(false), SupportsMultipleImages: new(false),
		SupportsEmbeddedPreview: new(false),
	}
}

func (d Decoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{
		Format:      d.Format(),
		Description: "Wireless Bitmap (WBMP Type 0)",
		Extensions:  []string{".wbmp"},
		MimeTypes:   []string{"image/vnd.wap.wbmp"},
	}
}

func (d Decoder) Match(data []byte) bool { return d.MatchStructure(data) }

func (Decoder) MatchStructure(data []byte) bool {
	if len(data) < 5 || data[0] != 0 || data[1] != 0 {
		return false
	}
	_, _, err := readBitmap(data)
	return err == nil
}

// Decode reads a still Type 0 WBMP image.
func Decode(r io.Reader) (image.Image, error) {
	return imagereader.Decode(r, Decoder{})
}

// DecodeConfig reads the dimensions and color model without consuming the raster.
func DecodeConfig(r io.Reader) (image.Config, error) {
	if r == nil {
		return image.Config{}, errors.New("wbmp: nil reader")
	}
	var header [2]byte
	if _, err := io.ReadFull(r, header[:]); err != nil {
		return image.Config{}, fmt.Errorf("wbmp: read header: %w", err)
	}
	if header[0] != 0 {
		return image.Config{}, errors.New("wbmp: unsupported image type")
	}
	if header[1] != 0 {
		return image.Config{}, errors.New("wbmp: invalid Type 0 fixed header")
	}
	width, err := readDimension(r)
	if err != nil {
		return image.Config{}, fmt.Errorf("wbmp: read width: %w", err)
	}
	height, err := readDimension(r)
	if err != nil {
		return image.Config{}, fmt.Errorf("wbmp: read height: %w", err)
	}
	if err := imagelimit.Dimensions(width, height); err != nil {
		return image.Config{}, fmt.Errorf("wbmp: %w", err)
	}
	return image.Config{ColorModel: color.GrayModel, Width: width, Height: height}, nil
}

func readDimension(r io.Reader) (int, error) {
	var value uint64
	var b [1]byte
	// WBMP encodes uint32 values in up to five big-endian 7-bit groups.
	for i := range 5 {
		if _, err := io.ReadFull(r, b[:]); err != nil {
			return 0, err
		}
		if i == 0 && b[0] == 0x80 {
			return 0, errors.New("non-minimal integer encoding")
		}
		value = (value << 7) | uint64(b[0]&0x7f)
		if b[0]&0x80 == 0 {
			if value > imagelimit.MaxPixels {
				return 0, errors.New("dimension exceeds pixel limit")
			}
			return int(value), nil
		}
	}
	return 0, errors.New("unterminated multi-byte integer")
}

func readBitmap(data []byte) (image.Config, []byte, error) {
	if len(data) > imagelimit.MaxBytes {
		return image.Config{}, nil, imagelimit.ErrInputTooLarge
	}
	r := bytes.NewReader(data)
	cfg, err := DecodeConfig(r)
	if err != nil {
		return image.Config{}, nil, err
	}
	// The stride is at most the width, so this fits the validated pixel limit.
	expected := ((cfg.Width + 7) / 8) * cfg.Height
	if r.Len() != expected {
		return image.Config{}, nil, fmt.Errorf("wbmp: raster length is %d bytes, expected %d", r.Len(), expected)
	}
	return cfg, data[len(data)-expected:], nil
}

func (d Decoder) Decode(data []byte) (*picsetgo.Image, error) {
	cfg, raster, err := readBitmap(data)
	if err != nil {
		return nil, err
	}
	width, height := cfg.Width, cfg.Height
	stride := (width + 7) / 8
	img := image.NewGray(image.Rect(0, 0, width, height))
	for y := range height {
		row := raster[y*stride:][:stride]
		pixels := img.Pix[y*img.Stride:][:width]
		bitplane.DecodeMonoRow(pixels, row, 0, 255)
	}
	return &picsetgo.Image{
		Image:  img,
		Format: d.Format(),
		Meta:   map[string]any{"width": width, "height": height, "bitsPerPixel": 1},
	}, nil
}

func (Decoder) ImageConfig(data []byte) (image.Config, error) {
	return DecodeConfig(bytes.NewReader(data))
}
