// Package jpegls decodes JPEG-LS images.
package jpegls

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"io"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/imagereader"
	"github.com/rabenauge/picsetgo/internal/jlsfile"
)

// Header describes the source in Image.Meta["jpegls"].
type Header = jlsfile.Header

type Decoder struct{}

func init() { picsetgo.Register(Decoder{}) }

func (Decoder) Format() string { return "jpegls" }

func (Decoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{Format: "jpegls", Description: "JPEG-LS", Extensions: []string{".jls", ".jpegls"}, MimeTypes: []string{"image/jls"}}
}

func (Decoder) DecoderFeatures() picsetgo.DecoderFeatures {
	return picsetgo.DecoderFeatures{
		MaxBitDepth: 16, SupportsTransparency: new(false), SupportsHDR: new(false),
		SupportsAnimation: new(false), SupportsMipmaps: new(false),
		SupportsMultipleImages: new(false), SupportsEmbeddedPreview: new(false),
	}
}

func (d Decoder) Match(b []byte) bool { return d.MatchSignature(b) }

func (Decoder) MatchSignature(b []byte) bool { return jlsfile.Match(b) }

// Decode reads an image and returns a *picsetgo.Image with source metadata.
func Decode(r io.Reader) (image.Image, error) { return imagereader.Decode(r, Decoder{}) }

func (d Decoder) Decode(b []byte) (*picsetgo.Image, error) {
	return d.DecodeLimited(b, picsetgo.DecodeLimits{})
}

func (Decoder) SpecializesFormat() string { return "jpeg" }

func (Decoder) ImageConfig(b []byte) (image.Config, error) { return DecodeConfig(bytes.NewReader(b)) }

// DecodeConfig reads the header without decoding any pixel data.
func DecodeConfig(r io.Reader) (image.Config, error) {
	s, err := jlsfile.Read(r)
	if err != nil {
		return image.Config{}, err
	}
	model := color.GrayModel
	if s.Channels == 3 {
		model = color.NRGBAModel
	}
	if s.Precision > 8 {
		model = color.Gray16Model
		if s.Channels == 3 {
			model = color.NRGBA64Model
		}
	}
	return image.Config{Width: s.Width, Height: s.Height, ColorModel: model}, nil
}

type raster struct {
	image.Image
	pix           []byte
	stride, depth int
}

func allocate(h Header) raster {
	rect := image.Rect(0, 0, h.Width, h.Height)
	if h.Channels == 1 {
		if h.Precision <= 8 {
			g := image.NewGray(rect)
			return raster{g, g.Pix, 1, 1}
		}
		g := image.NewGray16(rect)
		return raster{g, g.Pix, 2, 2}
	}
	if h.Precision <= 8 {
		img := image.NewNRGBA(rect)
		return raster{img, img.Pix, 4, 1}
	}
	img := image.NewNRGBA64(rect)
	return raster{img, img.Pix, 8, 2}
}

func (dst raster) store(offset, channel, maximum int, values []int) {
	pos := offset*dst.stride + channel*dst.depth
	for _, v := range values {
		if dst.depth == 1 {
			dst.pix[pos] = byte((v*255 + maximum/2) / maximum)
			if dst.stride == 4 && channel == 0 {
				dst.pix[pos+3] = 255
			}
		} else {
			sample := (uint32(v)*65535 + uint32(maximum/2)) / uint32(maximum)
			binary.BigEndian.PutUint16(dst.pix[pos:], uint16(sample))
			if dst.stride == 8 && channel == 0 {
				dst.pix[pos+6], dst.pix[pos+7] = 255, 255
			}
		}
		pos += dst.stride
	}
}

func (Decoder) DecodeLimited(b []byte, l picsetgo.DecodeLimits) (*picsetgo.Image, error) {
	if len(b) > imagelimit.MaxBytes || l.MaxInputBytes > 0 && int64(len(b)) > l.MaxInputBytes {
		return nil, picsetgo.ErrInputTooLarge
	}
	r := bytes.NewReader(b)
	s, err := jlsfile.Read(r)
	if err != nil {
		return nil, err
	}
	h := s.Header
	bpp := 1
	if h.Channels == 3 {
		bpp = 4
	}
	if h.Precision > 8 {
		bpp *= 2
	}
	if err = l.CheckRaster(h.Width, h.Height, bpp); err != nil {
		return nil, err
	}
	// Even a flat scan requires at least one run bit per coded row.
	rows := h.Height
	if h.Interleave != 2 {
		rows *= h.Channels
	}
	if r.Len() < (rows+7)/8+2 {
		return nil, io.ErrUnexpectedEOF
	}
	var dst raster
	for len(s.Order) > 0 {
		d := newScan(s, b[len(b)-r.Len():])
		if err = d.decode(s, &dst); err != nil {
			return nil, fmt.Errorf("jpegls: scan: %w", err)
		}
		r.Reset(d.data)
		if err = s.Next(r); err != nil {
			return nil, err
		}
	}
	return &picsetgo.Image{Image: dst.Image, Format: "jpegls", Meta: map[string]any{"jpegls": h, "width": h.Width, "height": h.Height, "channels": h.Channels, "bitsPerChannel": h.Precision}}, nil
}

func (d *scan) decode(s *jlsfile.Stream, dst *raster) error {
	w := s.Width
	lines := make([]line, len(s.Order))
	for i := range lines {
		lines[i] = line{above: make([]int, w+2), current: make([]int, w+2)}
	}
	group := 1
	if s.Interleave == 2 {
		group = len(lines)
	}
	for y := range s.Height {
		for i := 0; i < len(lines); i += group {
			if err := d.row(lines[i:i+group], w); err != nil {
				return err
			}
		}
		if dst.Image == nil {
			*dst = allocate(s.Header)
		}
		for i := range lines {
			l := &lines[i]
			dst.store(y*w, s.Order[i], s.MaxVal, l.current[1:w+1])
			l.above, l.current = l.current, l.above
		}
	}
	return d.finish()
}
