// Package bti reads standalone GameCube and Wii Binary Texture Images.
package bti

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"io"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/gxtexture"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/imagereader"
)

// Decoder reads the largest mip level of a BTI texture.
type Decoder struct{}

func init() { picsetgo.Register(Decoder{}) }

func (Decoder) Format() string { return "bti" }

func (Decoder) DecoderFeatures() picsetgo.DecoderFeatures {
	return picsetgo.DecoderFeatures{
		MaxBitDepth: 8, SupportsTransparency: new(true),
		SupportsAnimation: new(false), SupportsHDR: new(false),
		SupportsMipmaps: new(false), SupportsMultipleImages: new(false),
		SupportsEmbeddedPreview: new(false),
	}
}

func (d Decoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{
		Format: d.Format(), Description: "GameCube/Wii Binary Texture Image",
		Extensions: []string{".bti"}, MimeTypes: []string{"image/x-nintendo-bti"},
	}
}

func (d Decoder) Match(data []byte) bool { return d.MatchStructure(data) }

func (Decoder) MatchStructure(data []byte) bool {
	return gxtexture.MatchBTI(data, int64(len(data)))
}

func (d Decoder) Decode(data []byte) (*picsetgo.Image, error) {
	if len(data) > imagelimit.MaxBytes {
		return nil, imagelimit.ErrInputTooLarge
	}
	h, err := gxtexture.ParseBTI(data)
	if err != nil {
		return nil, err
	}
	if h.End() > int64(len(data)) {
		return nil, fmt.Errorf("BTI texture or palette: %w", io.ErrUnexpectedEOF)
	}
	var palette []color.NRGBA
	meta := map[string]any{
		"width": h.Width, "height": h.Height, "pixelFormat": h.Format.String(),
		"mipLevel": 0, "mipmapCount": h.Mipmaps,
	}
	if h.PaletteEntries > 0 {
		palette, err = gxtexture.DecodePalette(h.PaletteFormat, data[h.PaletteStart:h.PaletteEnd])
		if err != nil {
			return nil, err
		}
		meta["paletteEntries"], meta["paletteFormat"] = h.PaletteEntries, h.PaletteFormat.String()
	}
	pixels, err := gxtexture.DecodePixels(h.Format, h.Width, h.Height, data[h.DataStart:h.DataEnd], palette)
	if err != nil {
		return nil, err
	}
	return &picsetgo.Image{Image: pixels, Format: d.Format(), Meta: meta}, nil
}

// Decode reads the base image of a BTI texture.
func Decode(r io.Reader) (image.Image, error) { return imagereader.Decode(r, Decoder{}) }

// DecodeConfig reads the dimensions and color model from the 32-byte BTI header.
func DecodeConfig(r io.Reader) (image.Config, error) {
	data, err := imagereader.Header(r, gxtexture.BTIHeaderSize)
	if err != nil {
		return image.Config{}, err
	}
	h, err := gxtexture.ParseBTI(data)
	if err != nil {
		return image.Config{}, err
	}
	return image.Config{Width: h.Width, Height: h.Height, ColorModel: color.NRGBAModel}, nil
}

func (Decoder) ImageConfig(data []byte) (image.Config, error) {
	return DecodeConfig(bytes.NewReader(data))
}
