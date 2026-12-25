// Package ser imports individual astronomy video frames without demosaicing.
package ser

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"io"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/serfile"
	"github.com/rabenauge/picsetgo/metadata"
)

const Magic = serfile.Magic

type Decoder struct{}

func init() { picsetgo.Register(Decoder{}) }

func (Decoder) Format() string { return "ser" }

func (Decoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{Format: "ser", Description: "SER astronomical video frames", Extensions: []string{".ser"}, MimeTypes: []string{"video/x-ser"}}
}

func (Decoder) DecoderFeatures() picsetgo.DecoderFeatures {
	return picsetgo.DecoderFeatures{
		MaxBitDepth:             16,
		SupportsMultipleImages:  new(true),
		SupportsEmbeddedPreview: new(false),
		SupportsMipmaps:         new(false),
		SupportsHDR:             new(false),
		SupportsTransparency:    new(false),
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
	h, err := parse(b)
	if err != nil {
		return nil, err
	}
	return frame(bytes.NewReader(b), h, 0, l)
}

func (Decoder) ImageConfig(b []byte) (image.Config, error) { return DecodeConfig(bytes.NewReader(b)) }

func DecodeConfig(r io.Reader) (image.Config, error) {
	h, err := serfile.Parse(r)
	if err != nil {
		return image.Config{}, err
	}
	return image.Config{Width: h.Width, Height: h.Height, ColorModel: model(h.Channels)}, nil
}

func Decode(r io.Reader) (image.Image, error) {
	v, err := DecodeFrame(r, 0)
	if err != nil {
		return nil, err
	}
	return v, nil
}

// DecodeFrame reads a zero-based frame. Seekable inputs need only one frame in memory.
func DecodeFrame(r io.Reader, index int) (*picsetgo.Image, error) {
	if s, ok := r.(interface {
		io.ReaderAt
		io.Seeker
	}); ok {
		start, err := s.Seek(0, io.SeekCurrent)
		if err != nil {
			return nil, err
		}
		end, err := s.Seek(0, io.SeekEnd)
		if err != nil {
			return nil, err
		}
		if _, err = s.Seek(start, io.SeekStart); err != nil {
			return nil, err
		}
		sr := io.NewSectionReader(s, start, end-start)
		h, err := serfile.Parse(sr)
		if err != nil {
			return nil, err
		}
		if err = h.ReadTrailer(sr, sr.Size()); err != nil {
			return nil, err
		}
		return frame(sr, h, index, picsetgo.DecodeLimits{})
	}
	b, err := imagelimit.ReadInput(r)
	if err != nil {
		return nil, err
	}
	return DecodeFrame(bytes.NewReader(b), index)
}

func parse(b []byte) (serfile.Header, error) {
	r := bytes.NewReader(b)
	h, err := serfile.Parse(r)
	if err == nil {
		err = h.ReadTrailer(r, int64(len(b)))
	}
	return h, err
}

func (Decoder) CollectionEntries(b []byte) ([]picsetgo.CollectionEntry, error) {
	h, err := parse(b)
	if err != nil {
		return nil, err
	}
	r := bytes.NewReader(b)
	out := make([]picsetgo.CollectionEntry, h.Frames)
	for i := range out {
		ticks := h.Ticks(i)
		info := picsetgo.EntryInfo{Kind: picsetgo.EntryFrame, SourceIndex: i, Width: h.Width, Height: h.Height, Ticks: ticks, TimeBase: serfile.TimeBase, Delay: int((uint64(ticks) + 50000) / 100000)}
		out[i] = picsetgo.CollectionEntry{Info: info, Decode: func(l picsetgo.DecodeLimits) (*picsetgo.Image, error) { return frame(r, h, i, l) }}
	}
	return out, nil
}

// Image keeps the exact interleaved samples in file byte and channel order.
type Image struct {
	Pix                   []byte
	rect                  image.Rectangle
	channels, step, depth int
	order                 binary.ByteOrder
	bgr                   bool
}

func model(channels int) color.Model {
	if channels == 1 {
		return color.Gray16Model
	}
	return color.NRGBA64Model
}

func (im *Image) ColorModel() color.Model { return model(im.channels) }

func (im *Image) Bounds() image.Rectangle { return im.rect }

func (im *Image) At(x, y int) color.Color {
	if !image.Pt(x, y).In(im.rect) {
		return color.NRGBA64{}
	}
	p := (y*im.rect.Dx() + x) * im.channels * im.step
	value := func(c int) uint16 {
		var raw uint32
		if im.step == 1 {
			raw = uint32(im.Pix[p+c]) >> (8 - im.depth)
		} else {
			raw = uint32(im.order.Uint16(im.Pix[p+2*c:]))
		}
		maxValue := uint32(1<<im.depth) - 1
		return uint16((min(raw, maxValue)*65535 + maxValue/2) / maxValue)
	}
	if im.channels == 1 {
		return color.Gray16{Y: value(0)}
	}
	r, b := value(0), value(2)
	if im.bgr {
		r, b = b, r
	}
	return color.NRGBA64{R: r, G: value(1), B: b, A: 65535}
}

func frame(r io.ReaderAt, h serfile.Header, i int, l picsetgo.DecodeLimits) (*picsetgo.Image, error) {
	if i < 0 || i >= h.Frames {
		return nil, fmt.Errorf("SER: frame %d out of range", i)
	}
	step := (h.Depth + 7) / 8
	if err := l.CheckRaster(h.Width, h.Height, h.Channels*step); err != nil {
		return nil, err
	}
	im := &Image{rect: image.Rect(0, 0, h.Width, h.Height), channels: h.Channels, step: step, depth: h.Depth, bgr: h.ColorID == 101, order: binary.LittleEndian}
	if h.ByteOrder == "big" {
		im.order = binary.BigEndian
	}
	im.Pix = make([]byte, h.Size)
	if _, err := r.ReadAt(im.Pix, serfile.HeaderSize+int64(i)*int64(h.Size)); err != nil {
		return nil, err
	}
	return &picsetgo.Image{Image: im, Format: "ser", Meta: map[string]any{"ser": metadata.SERMetadata(h.At(i))}}, nil
}
