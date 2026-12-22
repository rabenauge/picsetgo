// Package pvr decodes Sega Dreamcast and PowerVR texture files.
package pvr

import (
	"bytes"
	"errors"
	"image"
	"io"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/imagereader"
)

type Decoder struct{}

func init() { picsetgo.Register(Decoder{}) }

func (Decoder) Format() string { return "pvr" }

func (Decoder) DecoderFeatures() picsetgo.DecoderFeatures {
	return picsetgo.DecoderFeatures{
		MaxBitDepth: 32, SupportsTransparency: new(true),
		SupportsAnimation: new(false), SupportsHDR: new(true),
		SupportsMipmaps: new(false), SupportsMultipleImages: new(false),
		SupportsEmbeddedPreview: new(false),
	}
}

// PaletteExtension names the sibling palette used only by indexed Dreamcast textures.
func (Decoder) PaletteExtension() string { return ".pvp" }

func (Decoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{Format: "pvr", Description: "Dreamcast PVR and PowerVR textures", Extensions: []string{".pvr"}, MimeTypes: []string{"image/x-pvr"}}
}
func (d Decoder) Match(b []byte) bool { return d.MatchSignature(b) }
func (Decoder) MatchSignature(b []byte) bool {
	return powerV3(b) || dreamcastMatch(b) || legacyMatch(b)
}
func powerV3(b []byte) bool {
	return len(b) >= 4 && (string(b[:4]) == "PVR\x03" || string(b[:4]) == "\x03RVP")
}

func (d Decoder) Decode(b []byte) (*picsetgo.Image, error) { return d.DecodeWithPalette(b, nil) }

// DecodeWithPalette uses a separate PVPL palette for indexed Dreamcast PVR.
func (d Decoder) DecodeWithPalette(b, palette []byte) (*picsetgo.Image, error) {
	return d.decode(b, palette, picsetgo.DecodeLimits{})
}

func (d Decoder) DecodeLimited(data []byte, limits picsetgo.DecodeLimits) (*picsetgo.Image, error) {
	return d.decode(data, nil, limits)
}

func (Decoder) decode(b, palette []byte, limits picsetgo.DecodeLimits) (*picsetgo.Image, error) {
	if len(b) > imagelimit.MaxBytes || len(palette) > imagelimit.MaxBytes-len(b) {
		return nil, imagelimit.ErrInputTooLarge
	}
	if !powerV3(b) && !legacyMatch(b) {
		return decodeDreamcast(b, palette)
	}
	if palette != nil {
		return nil, errors.New("PowerVR texture does not take a companion palette")
	}
	if legacyMatch(b) {
		return decodeLegacy(b)
	}
	h, err := readPower(b)
	if err != nil {
		return nil, err
	}
	if err := limits.CheckRaster(h.width, h.height, max(4, h.bytesPerPixel)); err != nil {
		return nil, err
	}
	return h.decode(b)
}

func Decode(r io.Reader) (image.Image, error) { return imagereader.Decode(r, Decoder{}) }
func DecodeConfig(r io.Reader) (image.Config, error) {
	magic, err := imagereader.Header(r, 4)
	if err != nil {
		return image.Config{}, err
	}
	r = io.MultiReader(bytes.NewReader(magic), r)
	if string(magic) == "4\x00\x00\x00" || string(magic) == "\x00\x00\x004" {
		return legacyConfig(r)
	}
	if !powerV3(magic) {
		return dreamcastConfig(r)
	}
	b, err := imagereader.Header(r, 52)
	if err != nil {
		return image.Config{}, err
	}
	h, err := readPower(b)
	if err != nil {
		return image.Config{}, err
	}
	return image.Config{Width: h.width, Height: h.height, ColorModel: h.model}, nil
}

func (Decoder) ImageConfig(data []byte) (image.Config, error) {
	return DecodeConfig(bytes.NewReader(data))
}
