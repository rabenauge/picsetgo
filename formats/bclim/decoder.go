// Package bclim imports Nintendo 3DS Binary CTR Layout Images.
package bclim

import (
	"bytes"
	"image"
	"image/color"
	"io"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/ctrtexture"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/imagereader"
)

type Decoder struct{}

func init() { picsetgo.Register(Decoder{}) }

func (Decoder) Format() string { return "bclim" }

func (d Decoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{
		Format: d.Format(), Description: "Nintendo 3DS Binary CTR Layout Image",
		Extensions: []string{".bclim"}, MimeTypes: []string{"image/x-bclim"},
	}
}

func (Decoder) DecoderFeatures() picsetgo.DecoderFeatures {
	return picsetgo.DecoderFeatures{
		MaxBitDepth: 8, SupportsTransparency: new(true),
		SupportsAnimation: new(false), SupportsHDR: new(false),
		SupportsMipmaps: new(false), SupportsMultipleImages: new(false),
		SupportsEmbeddedPreview: new(false),
	}
}

func (d Decoder) Match(b []byte) bool { return d.MatchSignature(b) }

func (Decoder) MatchSignature(b []byte) bool {
	return len(b) >= ctrtexture.FooterSize && ctrtexture.MatchFooter(b[len(b)-ctrtexture.FooterSize:])
}

func (d Decoder) MatchFooterSignature(b []byte) bool { return d.MatchSignature(b) }

func (d Decoder) Decode(data []byte) (*picsetgo.Image, error) {
	return d.DecodeLimited(data, picsetgo.DecodeLimits{})
}

func (d Decoder) DecodeLimited(data []byte, l picsetgo.DecodeLimits) (*picsetgo.Image, error) {
	return d.decode(bytes.NewReader(data), int64(len(data)), l)
}

func (d Decoder) decode(r io.ReaderAt, size int64, l picsetgo.DecodeLimits) (*picsetgo.Image, error) {
	t, err := ctrtexture.FooterAt(r, size)
	if err != nil {
		return nil, err
	}
	s, err := t.Level(0)
	if err != nil {
		return nil, err
	}
	if err := l.CheckRaster(s.Width, s.Height, 4); err != nil {
		return nil, err
	}
	img, err := s.Pixels(r)
	if err != nil {
		return nil, err
	}
	return &picsetgo.Image{Image: img, Format: d.Format(), Meta: t.Fields(s, 0)}, nil
}

// Decode reads a single 3DS layout image.
func Decode(r io.Reader) (image.Image, error) {
	s, err := imagelimit.InputSection(r)
	if err != nil {
		return nil, err
	}
	if s == nil {
		return imagereader.Decode(r, Decoder{})
	}
	img, err := (Decoder{}).decode(s, s.Size(), picsetgo.DecodeLimits{})
	if err != nil {
		return nil, err
	}
	return img, nil
}

func (Decoder) ImageConfig(b []byte) (image.Config, error) { return DecodeConfig(bytes.NewReader(b)) }

// DecodeConfig only needs the footer when r supports random access.
func DecodeConfig(r io.Reader) (image.Config, error) {
	s, err := imagelimit.InputSection(r)
	if err != nil {
		return image.Config{}, err
	}
	var t ctrtexture.Texture
	if s == nil {
		t, err = ctrtexture.ReadFooter(r)
	} else {
		t, err = ctrtexture.FooterAt(s, s.Size())
	}
	if err != nil {
		return image.Config{}, err
	}
	if _, err = t.Level(0); err != nil {
		return image.Config{}, err
	}
	return image.Config{Width: t.Width, Height: t.Height, ColorModel: color.NRGBAModel}, nil
}
