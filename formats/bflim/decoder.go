// Package bflim decodes Wii U Binary Cafe Layout Images.
package bflim

import (
	"bytes"
	"image"
	"io"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/nindecode"
	"github.com/rabenauge/picsetgo/internal/nintex"
)

// Decoder imports the base image by default.
type Decoder struct{}

func init() { picsetgo.Register(Decoder{}) }

func (Decoder) Format() string { return "bflim" }

func (d Decoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{
		Format: d.Format(), Description: "Wii U Binary Cafe Layout Images",
		Extensions: []string{".bflim"}, MimeTypes: []string{"image/x-bflim"},
	}
}

func (Decoder) DecoderFeatures() picsetgo.DecoderFeatures {
	return picsetgo.DecoderFeatures{
		MaxBitDepth: 10, SupportsTransparency: new(true), SupportsAnimation: new(false),
		SupportsHDR: new(false), SupportsMipmaps: new(false), SupportsMultipleImages: new(false),
		SupportsEmbeddedPreview: new(false),
	}
}

func (d Decoder) Match(b []byte) bool        { return d.MatchSignature(b) }
func (Decoder) MatchSignature(b []byte) bool { return nintex.MatchBFLIM(b) }

func (d Decoder) MatchFooterSignature(b []byte) bool { return d.MatchSignature(b) }

func (d Decoder) Decode(b []byte) (*picsetgo.Image, error) {
	return d.DecodeLimited(b, picsetgo.DecodeLimits{})
}

func (d Decoder) DecodeLimited(b []byte, l picsetgo.DecodeLimits) (*picsetgo.Image, error) {
	return nindecode.Decode(d.Format(), b, l)
}

func (Decoder) ImageConfig(b []byte) (image.Config, error) { return DecodeConfig(bytes.NewReader(b)) }

// Decode reads the base image.
func Decode(r io.Reader) (image.Image, error) {
	img, err := nindecode.DecodeTexture(Decoder{}.Format(), r, 0, 0)
	if err != nil {
		return nil, err
	}
	return img, nil
}

// DecodeConfig reads the base dimensions and color model.
func DecodeConfig(r io.Reader) (image.Config, error) { return nindecode.Config(Decoder{}.Format(), r) }
