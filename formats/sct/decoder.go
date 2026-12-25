// Package sct decodes Scitex CT images.
package sct

import (
	"image"
	"image/color"
	"io"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/imagereader"
	"github.com/rabenauge/picsetgo/internal/sctfile"
)

// Header describes the source in Image.Meta["sct"].
type Header = sctfile.Header

type Decoder struct{}

func init() { picsetgo.Register(Decoder{}) }

func (Decoder) Format() string { return "sct" }

func (Decoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{Format: "sct", Description: "Scitex CT", Extensions: []string{".sct", ".ct"}, MimeTypes: []string{"image/x-scitex-ct"}}
}

func (Decoder) DecoderFeatures() picsetgo.DecoderFeatures {
	return picsetgo.DecoderFeatures{
		MaxBitDepth: 8, SupportsTransparency: new(false), SupportsHDR: new(false),
		SupportsAnimation: new(false), SupportsMipmaps: new(false),
		SupportsMultipleImages: new(false), SupportsEmbeddedPreview: new(false),
	}
}

func (d Decoder) Match(b []byte) bool { return d.MatchSignature(b) }

func (Decoder) MatchSignature(b []byte) bool { return sctfile.Match(b) }

// Decode reads an image and returns a *picsetgo.Image with source metadata.
func Decode(r io.Reader) (image.Image, error) { return imagereader.Decode(r, Decoder{}) }

func (d Decoder) Decode(b []byte) (*picsetgo.Image, error) {
	return d.DecodeLimited(b, picsetgo.DecodeLimits{})
}

// DecodeConfig reads the header without decoding any pixel data.
func DecodeConfig(r io.Reader) (image.Config, error) {
	b, err := imagereader.Header(r, sctfile.HeaderSize)
	if err != nil {
		return image.Config{}, err
	}
	return (Decoder{}).ImageConfig(b)
}

func (Decoder) ImageConfig(b []byte) (image.Config, error) {
	h, err := sctfile.Parse(b)
	if err != nil {
		return image.Config{}, err
	}
	model := color.NRGBAModel
	if h.Channels == 1 {
		model = color.GrayModel
	} else if h.Channels == 4 {
		model = color.CMYKModel
	}
	return image.Config{Width: h.Width, Height: h.Height, ColorModel: model}, nil
}

func (Decoder) DecodeLimited(b []byte, l picsetgo.DecodeLimits) (*picsetgo.Image, error) {
	if len(b) > imagelimit.MaxBytes || l.MaxInputBytes > 0 && int64(len(b)) > l.MaxInputBytes {
		return nil, picsetgo.ErrInputTooLarge
	}
	h, err := sctfile.Parse(b)
	if err != nil {
		return nil, err
	}
	w, n := h.Width, h.Channels
	stride := (w + 1) &^ 1
	bpp := 4
	if n == 1 {
		bpp = 1
	}
	if err = l.CheckRaster(w, h.Height, bpp); err != nil {
		return nil, err
	}
	size, err := imagelimit.Bytes(stride, h.Height, n)
	if err != nil {
		return nil, err
	}
	b = b[sctfile.HeaderSize:]
	if len(b) < size {
		return nil, io.ErrUnexpectedEOF
	}
	rect := image.Rect(0, 0, w, h.Height)
	var dst image.Image
	switch n {
	case 1:
		gray := image.NewGray(rect)
		for y := range h.Height {
			copy(gray.Pix[y*w:], b[y*stride:y*stride+w])
		}
		dst = gray
	case 3:
		rgb := image.NewNRGBA(rect)
		for y := range h.Height {
			row := b[y*3*stride:]
			for x := range w {
				p := rgb.Pix[4*(y*w+x):]
				p[0], p[1], p[2], p[3] = row[x], row[x+stride], row[x+2*stride], 255
			}
		}
		dst = rgb
	case 4:
		// Scitex stores ink coverage with reversed polarity.
		cmyk := image.NewCMYK(rect)
		for y := range h.Height {
			row := b[y*4*stride:]
			for x := range w {
				p := cmyk.Pix[4*(y*w+x):]
				p[0], p[1], p[2], p[3] = ^row[x], ^row[x+stride], ^row[x+2*stride], ^row[x+3*stride]
			}
		}
		dst = cmyk
	}
	return &picsetgo.Image{Image: dst, Format: "sct", Meta: map[string]any{"sct": h, "width": w, "height": h.Height, "channels": n, "bitsPerChannel": 8}}, nil
}
