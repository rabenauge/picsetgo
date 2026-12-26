// Package xtx decodes Nintendo Switch Tegra X1 textures.
package xtx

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

func (Decoder) Format() string { return "xtx" }

func (d Decoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{
		Format: d.Format(), Description: "Nintendo Switch Tegra X1 textures",
		Extensions: []string{".xtx"}, MimeTypes: []string{"image/x-xtx"},
	}
}

func (Decoder) DecoderFeatures() picsetgo.DecoderFeatures {
	return picsetgo.DecoderFeatures{
		MaxBitDepth: 16, SupportsTransparency: new(true), SupportsAnimation: new(false),
		SupportsHDR: new(true), SupportsMipmaps: new(true), SupportsMultipleImages: new(true),
		SupportsEmbeddedPreview: new(false),
	}
}

const Magic = nintex.XTXMagic

func (d Decoder) Match(b []byte) bool               { return d.MatchSignature(b) }
func (Decoder) MatchSignature(b []byte) bool        { return bytes.HasPrefix(b, []byte(Magic)) }
func (d Decoder) MatchReaderAtPrefix(b []byte) bool { return d.Match(b) }

func (d Decoder) DecodeReaderAt(r io.ReaderAt, size int64) (*picsetgo.Image, bool, error) {
	var sig [4]byte
	if _, err := r.ReadAt(sig[:], 0); err != nil || !d.Match(sig[:]) {
		return nil, false, nil
	}
	img, err := DecodeTexture(io.NewSectionReader(r, 0, size), 0, 0)
	return img, true, err
}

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

// DecodeTexture selects a zero-based texture and mip level.
func DecodeTexture(r io.Reader, index, level int) (*picsetgo.Image, error) {
	return nindecode.DecodeTexture(Decoder{}.Format(), r, index, level)
}
