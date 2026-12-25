// Package xisf reads monolithic PixInsight XISF images.
package xisf

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"io"
	"math"
	"strings"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/xisffile"
	"github.com/rabenauge/picsetgo/metadata"
)

const Magic = xisffile.Magic

type Decoder struct{}

func init() { picsetgo.Register(Decoder{}) }

func (Decoder) Format() string { return "xisf" }

func (Decoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{Format: "xisf", Description: "PixInsight Extensible Image Serialization Format", Extensions: []string{".xisf"}, MimeTypes: []string{"image/x-xisf"}}
}

func (Decoder) DecoderFeatures() picsetgo.DecoderFeatures {
	return picsetgo.DecoderFeatures{
		MaxBitDepth:             64,
		SupportsMultipleImages:  new(true),
		SupportsEmbeddedPreview: new(false),
		SupportsMipmaps:         new(false),
		SupportsTransparency:    new(true),
		SupportsHDR:             new(true),
		SupportsAnimation:       new(false),
	}
}

func (Decoder) MatchSignature(b []byte) bool { return bytes.HasPrefix(b, []byte(Magic)) }

func (d Decoder) Match(b []byte) bool { return d.MatchSignature(b) }

func (d Decoder) Decode(b []byte) (*picsetgo.Image, error) {
	return d.DecodeLimited(b, picsetgo.DecodeLimits{})
}

func (Decoder) DecodeLimited(b []byte, l picsetgo.DecodeLimits) (*picsetgo.Image, error) {
	if l.MaxInputBytes > 0 && int64(len(b)) > l.MaxInputBytes {
		return nil, picsetgo.ErrDecodeLimit
	}
	return decode(b, 0, l)
}

func (Decoder) ImageConfig(b []byte) (image.Config, error) { return DecodeConfig(bytes.NewReader(b)) }

func DecodeConfig(r io.Reader) (image.Config, error) {
	d, err := xisffile.Parse(r)
	if err != nil {
		return image.Config{}, err
	}
	h := &d.Images[0]
	return image.Config{Width: h.Width, Height: h.Height, ColorModel: model(h.Channels)}, nil
}

func Decode(r io.Reader) (image.Image, error) {
	v, err := DecodeImage(r, 0)
	if err != nil {
		return nil, err
	}
	return v, nil
}

// DecodeImage reads a zero-based Image element.
func DecodeImage(r io.Reader, index int) (*picsetgo.Image, error) {
	b, err := imagelimit.ReadInput(r)
	if err != nil {
		return nil, err
	}
	return decode(b, index, picsetgo.DecodeLimits{})
}

func decode(b []byte, index int, l picsetgo.DecodeLimits) (*picsetgo.Image, error) {
	if len(b) > imagelimit.MaxBytes {
		return nil, imagelimit.ErrInputTooLarge
	}
	d, err := xisffile.Parse(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	if index < 0 || index >= len(d.Images) {
		return nil, fmt.Errorf("XISF: image %d out of range", index)
	}
	return read(b, d, index, l)
}

func (Decoder) CollectionEntries(b []byte) ([]picsetgo.CollectionEntry, error) {
	d, err := xisffile.Parse(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	out := make([]picsetgo.CollectionEntry, len(d.Images))
	for i := range d.Images {
		h := &d.Images[i]
		if h.Length > len(b)-h.Offset {
			return nil, io.ErrUnexpectedEOF
		}
		info := picsetgo.EntryInfo{Kind: picsetgo.EntryPart, Name: h.ID, SourceIndex: i, Width: h.Width, Height: h.Height}
		out[i] = picsetgo.CollectionEntry{Info: info, Decode: func(l picsetgo.DecodeLimits) (*picsetgo.Image, error) { return read(b, d, i, l) }}
	}
	return out, nil
}

func read(b []byte, d *xisffile.Document, index int, l picsetgo.DecodeLimits) (*picsetgo.Image, error) {
	h := &d.Images[index]
	if err := l.CheckRaster(h.Width, h.Height, h.Bytes*h.Channels); err != nil {
		return nil, err
	}
	data, err := pixels(h, b)
	if err != nil {
		return nil, err
	}
	im := &Image{
		Pix: data, format: h.SampleFormat, rect: image.Rect(0, 0, h.Width, h.Height),
		channels: h.Channels, width: h.Bytes, planar: h.PixelStorage == "Planar",
		floating: strings.HasPrefix(h.SampleFormat, "Float"),
		low:      h.Low, high: h.High, order: binary.LittleEndian,
	}
	if h.ByteOrder == "big" {
		im.order = binary.BigEndian
	}
	return &picsetgo.Image{Image: im, Format: "xisf", Meta: map[string]any{"xisf": metadata.XISFMetadata(d.Info(index))}}, nil
}

// Image retains decompressed samples in their declared byte and pixel order.
type Image struct {
	Pix              []byte
	format           string
	rect             image.Rectangle
	channels, width  int
	planar, floating bool
	low, high        float64
	order            binary.ByteOrder
}

func model(channels int) color.Model {
	if channels == 1 {
		return color.Gray16Model
	}
	return color.NRGBA64Model
}

func (im *Image) ColorModel() color.Model { return model(im.channels) }

func (im *Image) Bounds() image.Rectangle { return im.rect }

func (im *Image) Channels() int { return im.channels }

func (im *Image) SampleFormat() string { return im.format }

// RawSampleAt returns the exact unsigned integer or IEEE bit pattern.
func (im *Image) RawSampleAt(x, y, c int) (uint64, bool) {
	if !image.Pt(x, y).In(im.rect) || c < 0 || c >= im.channels {
		return 0, false
	}
	i := y*im.rect.Dx() + x
	if im.planar {
		i += c * im.rect.Dx() * im.rect.Dy()
	} else {
		i = i*im.channels + c
	}
	b := im.Pix[i*im.width:]
	switch im.width {
	case 1:
		return uint64(b[0]), true
	case 2:
		return uint64(im.order.Uint16(b)), true
	case 4:
		return uint64(im.order.Uint32(b)), true
	default:
		return im.order.Uint64(b), true
	}
}

// PhysicalAt returns a native sample before display normalization.
func (im *Image) PhysicalAt(x, y, c int) (float64, bool) {
	u, ok := im.RawSampleAt(x, y, c)
	if !ok {
		return 0, false
	}
	v := float64(u)
	if im.floating {
		if im.width == 4 {
			v = float64(math.Float32frombits(uint32(u)))
		} else {
			v = math.Float64frombits(u)
		}
	}
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, false
	}
	return v, true
}

func (im *Image) At(x, y int) color.Color {
	if !image.Pt(x, y).In(im.rect) {
		return color.NRGBA64{}
	}
	sample := func(c int) uint16 {
		v, ok := im.PhysicalAt(x, y, c)
		if !ok {
			return 0
		}
		if !im.floating || !(im.channels == 2 || im.channels == 4) || c != im.channels-1 {
			v = (v - im.low) / (im.high - im.low)
		}
		return uint16(math.Round(min(1, max(0, v)) * 65535))
	}
	r := sample(0)
	switch im.channels {
	case 1:
		return color.Gray16{Y: r}
	case 2:
		return color.NRGBA64{R: r, G: r, B: r, A: sample(1)}
	case 3:
		return color.NRGBA64{R: r, G: sample(1), B: sample(2), A: 65535}
	default:
		return color.NRGBA64{R: r, G: sample(1), B: sample(2), A: sample(3)}
	}
}
