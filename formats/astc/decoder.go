// Package astc decodes standalone 2D Adaptive Scalable Texture Compression
// files. The ASTC file header does not identify a color profile. Decode uses
// the linear LDR profile.
package astc

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/imagereader"
	"github.com/rabenauge/picsetgo/internal/texturemobile"
)

// Magic is the four-byte ASTC file identifier.
const Magic = "\x13\xab\xa1\x5c"

type Decoder struct{}

func init()                    { picsetgo.Register(Decoder{}) }
func (Decoder) Format() string { return "astc" }

func (Decoder) DecoderFeatures() picsetgo.DecoderFeatures {
	return picsetgo.DecoderFeatures{
		MaxBitDepth: 8, SupportsTransparency: new(true),
		SupportsAnimation: new(false), SupportsHDR: new(false),
		SupportsMipmaps: new(false), SupportsMultipleImages: new(false),
		SupportsEmbeddedPreview: new(false),
	}
}

func (Decoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{Format: "astc", Description: "ASTC 2D LDR textures", Extensions: []string{".astc"}, MimeTypes: []string{"image/astc"}}
}
func (d Decoder) Match(b []byte) bool        { return d.MatchSignature(b) }
func (Decoder) MatchSignature(b []byte) bool { return len(b) >= 4 && string(b[:4]) == Magic }

type header struct {
	w, h   int
	format texturemobile.Format
}

func parseHeader(b []byte) (header, error) {
	if len(b) < 16 {
		return header{}, io.ErrUnexpectedEOF
	}
	if !(Decoder{}).MatchSignature(b) {
		return header{}, errors.New("invalid ASTC identifier")
	}
	u24 := func(p int) int { return int(b[p]) | int(b[p+1])<<8 | int(b[p+2])<<16 }
	if b[6] != 1 || u24(13) != 1 {
		return header{}, errors.New("unsupported ASTC block or image depth")
	}
	f := texturemobile.ASTCFootprint(int(b[4]), int(b[5]))
	if f == 0 {
		return header{}, fmt.Errorf("invalid 2D ASTC footprint %dx%d", b[4], b[5])
	}
	w, h := u24(7), u24(10)
	if err := imagelimit.Dimensions(w, h); err != nil {
		return header{}, err
	}
	return header{w, h, f}, nil
}

func (Decoder) Decode(b []byte) (*picsetgo.Image, error) {
	if len(b) > imagelimit.MaxBytes {
		return nil, imagelimit.ErrInputTooLarge
	}
	h, err := parseHeader(b)
	if err != nil {
		return nil, err
	}
	out, err := h.format.Decode(b[16:], h.w, h.h, false)
	if err != nil {
		return nil, err
	}
	return &picsetgo.Image{Image: out, Format: "astc", Meta: map[string]any{"width": h.w, "height": h.h, "pixelFormat": h.format.String(), "blockWidth": int(b[4]), "blockHeight": int(b[5])}}, nil
}

func Decode(r io.Reader) (image.Image, error) { return imagereader.Decode(r, Decoder{}) }
func DecodeConfig(r io.Reader) (image.Config, error) {
	b, err := imagereader.Header(r, 16)
	if err != nil {
		return image.Config{}, err
	}
	h, err := parseHeader(b)
	if err != nil {
		return image.Config{}, err
	}
	return image.Config{Width: h.w, Height: h.h, ColorModel: color.NRGBAModel}, nil
}

func (Decoder) ImageConfig(data []byte) (image.Config, error) {
	return DecodeConfig(bytes.NewReader(data))
}
