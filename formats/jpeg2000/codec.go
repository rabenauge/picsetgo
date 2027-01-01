// Package jpeg2000 registers decoders and encoders for JP2 containers and
// raw J2K codestreams. Use [github.com/rabenauge/picsetgo/metadata/jpeg2000]
// to edit JP2 metadata or inspect a J2K header without decoding samples.
package jpeg2000

import (
	"bytes"
	"context"
	"errors"
	"image"

	codec "github.com/mrjoshuak/go-jpeg2000"
	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/jpeg2000"
)

type format struct {
	name, description, magic, mime string
	container                      codec.Format
}

var jp2 = format{"jp2", "JPEG 2000 JP2 image", jpeg2000.JP2Signature, "image/jp2", codec.FormatJP2}
var j2k = format{"j2k", "JPEG 2000 codestream", jpeg2000.J2KSignature, "image/j2c", codec.FormatJ2K}

func init() {
	for _, f := range []format{jp2, j2k} {
		picsetgo.Register(f)
		if err := picsetgo.RegisterEncoder(encoder{f}); err != nil {
			panic(err)
		}
	}
}

func (f format) Format() string { return f.name }

func (format) DecoderFeatures() picsetgo.DecoderFeatures {
	return picsetgo.DecoderFeatures{
		MaxBitDepth: 16, SupportsTransparency: new(true),
		SupportsAnimation: new(false), SupportsHDR: new(false),
		SupportsMipmaps: new(false), SupportsMultipleImages: new(false),
		SupportsEmbeddedPreview: new(false),
	}
}

func (f format) Match(data []byte) bool          { return bytes.HasPrefix(data, []byte(f.magic)) }
func (f format) MatchSignature(data []byte) bool { return f.Match(data) }
func (f format) FormatInfo() picsetgo.FormatInfo {
	info := picsetgo.FormatInfo{Format: f.name, Description: f.description, Extensions: []string{"." + f.name}, MimeTypes: []string{f.mime}}
	if f.name == "j2k" {
		info.Extensions = append(info.Extensions, ".jpc", ".j2c")
		info.MimeTypes = append(info.MimeTypes, "image/j2k", "image/x-jp2-codestream")
	} else {
		info.MimeTypes = append(info.MimeTypes, "image/jpeg2000")
	}
	return info
}

func (f format) Decode(data []byte) (*picsetgo.Image, error) {
	return f.DecodeLimited(data, picsetgo.DecodeLimits{})
}

// ColorSpace describes the unlabelled components of a raw J2K codestream.
type ColorSpace uint8

const (
	RGB   ColorSpace = iota // Keep the normal grayscale/RGB interpretation.
	YCbCr                   // Interpret the first three components as full-range sYCC.
)

// DecodeCodestream selects the interpretation explicitly for raw J2K.
func DecodeCodestream(data []byte, space ColorSpace) (*picsetgo.Image, error) {
	return j2k.decode(data, space, picsetgo.DecodeLimits{}, image.Point{})
}

func (f format) ImageConfig(data []byte) (image.Config, error) {
	// Inspect dimensions independently of the color model so callers
	// can enforce pixel limits even for a variant that needs a fallback.
	meta, err := jpeg2000.Metadata(data)
	if err != nil {
		return image.Config{}, err
	}
	return image.Config{Width: meta.Width, Height: meta.Height}, nil
}

// PreviewSource reuses the inspected header for the raster checks and
// reconstruction. Only unlabelled streams need a chroma sampling hint.
func (f format) PreviewSource(ctx context.Context, data []byte, o picsetgo.PreviewOptions) (*picsetgo.Image, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if o.Palette != nil {
		return nil, errors.New(f.name + " does not accept a companion palette")
	}
	space := RGB
	// SIZ stores a three-byte precision and spacing record per component.
	// Require full-resolution luma and matching 4:2:0 or 4:2:2 chroma.
	if f.name == "j2k" && len(data) >= 51 && data[40] == 0 && data[41] == 3 &&
		data[43] == 1 && data[44] == 1 && data[46] == 2 && (data[47] == 1 || data[47] == 2) && bytes.Equal(data[46:48], data[49:51]) {
		space = YCbCr
	}
	var box image.Point
	if !o.FullSize {
		box = image.Pt(o.MaxWidth, o.MaxHeight)
	}
	return f.decode(data, space, o.Limits(), box)
}

// DecodeLimited validates dimensions and the full component workspace before
// reconstruction, so a separate ImageConfig pass would parse the header twice.
func (format) ChecksRasterLimits() bool { return true }

func (f format) DecodeLimited(data []byte, l picsetgo.DecodeLimits) (*picsetgo.Image, error) {
	return f.decode(data, RGB, l, image.Point{})
}

func (f format) decode(data []byte, space ColorSpace, limits picsetgo.DecodeLimits, box image.Point) (*picsetgo.Image, error) {
	if !f.Match(data) {
		return nil, errors.New("invalid JPEG 2000 signature")
	}
	h, err := jpeg2000.Inspect(data)
	if errors.Is(err, jpeg2000.ErrWorkspace) {
		return nil, errors.Join(picsetgo.ErrDecodeLimit, err)
	}
	if err != nil {
		return nil, err
	}
	// Keep the original pixel and raster limits even for reduced previews.
	// DecodePreview separately checks the component planes it reconstructs.
	if err := limits.CheckRaster(h.Width, h.Height, 4); err != nil {
		return nil, err
	}
	if space > YCbCr || (space == YCbCr && h.Components < 3) {
		return nil, errors.New("invalid J2K color space or channel count")
	}
	if space == YCbCr {
		h.YCbCr = true
	}
	pixels, err := h.DecodePreview(data, box, limits.CheckRaster)
	if err != nil {
		return nil, err
	}
	return &picsetgo.Image{Image: pixels, Format: f.name, Meta: map[string]any{"width": h.Width, "height": h.Height, "components": h.Components, "bitDepth": h.BitDepth}}, nil
}
