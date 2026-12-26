// Package txtr decodes Retro Studios GameCube and Wii textures.
package txtr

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

func (Decoder) Format() string { return "txtr" }

func (d Decoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{
		Format: d.Format(), Description: "Retro Studios GameCube and Wii textures",
		Extensions: []string{".txtr"}, MimeTypes: []string{"image/x-txtr"},
	}
}

func (Decoder) DecoderFeatures() picsetgo.DecoderFeatures {
	return picsetgo.DecoderFeatures{
		MaxBitDepth: 8, SupportsTransparency: new(true), SupportsAnimation: new(false),
		SupportsHDR: new(false), SupportsMipmaps: new(true), SupportsMultipleImages: new(false),
		SupportsEmbeddedPreview: new(false),
	}
}

func (d Decoder) Match(b []byte) bool        { return d.MatchStructure(b) }
func (Decoder) MatchStructure(b []byte) bool { return nintex.MatchTXTR(b, int64(len(b))) }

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

func (d Decoder) CollectionEntries(b []byte) ([]picsetgo.CollectionEntry, error) {
	return nindecode.Entries(d.Format(), b)
}

// DecodeMipmap selects a zero-based mip level.
func DecodeMipmap(r io.Reader, level int) (*picsetgo.Image, error) {
	return nindecode.DecodeTexture(Decoder{}.Format(), r, 0, level)
}
