// Package pxr decodes Pixar Image Computer and Photoshop raster pictures.
package pxr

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
	"github.com/rabenauge/picsetgo/internal/pxrfile"
)

const Magic = pxrfile.Magic

// Header describes the original picture in Image.Meta["pxr"].
type Header = pxrfile.Header

type Decoder struct{}

func init() { picsetgo.Register(Decoder{}) }

func (Decoder) Format() string { return "pxr" }

func (Decoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{Format: "pxr", Description: "Pixar Raster image", Extensions: []string{".pxr"}, MimeTypes: []string{"image/x-pxr"}}
}

func (Decoder) DecoderFeatures() picsetgo.DecoderFeatures {
	return picsetgo.DecoderFeatures{
		MaxBitDepth: 12, SupportsTransparency: new(true), SupportsHDR: new(false),
		SupportsAnimation: new(false), SupportsMipmaps: new(false),
		SupportsMultipleImages: new(false), SupportsEmbeddedPreview: new(false),
	}
}

func (d Decoder) Match(b []byte) bool { return d.MatchSignature(b) }

func (Decoder) MatchSignature(b []byte) bool { return bytes.HasPrefix(b, []byte(Magic)) }

// Decode reads one Pixar picture, including its original header fields.
func Decode(r io.Reader) (image.Image, error) { return imagereader.Decode(r, Decoder{}) }

// DecodeConfig reads just the 512-byte header.
func DecodeConfig(r io.Reader) (image.Config, error) {
	b, err := imagereader.Header(r, pxrfile.HeaderSize)
	if err != nil {
		return image.Config{}, err
	}
	return (Decoder{}).ImageConfig(b)
}

func (Decoder) ImageConfig(b []byte) (image.Config, error) {
	h, err := pxrfile.Parse(b)
	if err != nil {
		return image.Config{}, err
	}
	return image.Config{Width: h.Width, Height: h.Height, ColorModel: model(h)}, nil
}

func (d Decoder) Decode(b []byte) (*picsetgo.Image, error) {
	return d.DecodeLimited(b, picsetgo.DecodeLimits{})
}

func (Decoder) DecodeLimited(b []byte, l picsetgo.DecodeLimits) (*picsetgo.Image, error) {
	if len(b) > imagelimit.MaxBytes || l.MaxInputBytes > 0 && int64(len(b)) > l.MaxInputBytes {
		return nil, picsetgo.ErrInputTooLarge
	}
	h, err := pxrfile.Parse(b)
	if err != nil {
		return nil, err
	}
	stride := 4
	if h.Channels() == 1 {
		stride = 1
	}
	if h.Depth() == 12 {
		stride *= 2
	}
	if err = l.CheckRaster(h.Width, h.Height, stride); err != nil {
		return nil, err
	}
	// Validate pointers, lengths and packet expansion before allocating pixels.
	if err = tiles(h, b, nil); err != nil {
		return nil, err
	}
	dst := newRaster(h)
	if err = tiles(h, b, dst); err != nil {
		return nil, err
	}
	return &picsetgo.Image{Image: dst.img, Format: "pxr", Meta: map[string]any{
		"pxr": h, "width": h.Width, "height": h.Height, "channels": h.Channels(), "bitsPerChannel": h.Depth(),
	}}, nil
}

func tiles(h Header, b []byte, dst *raster) error {
	nx, ny := 1+(h.Width-1)/h.TileWidth, 1+(h.Height-1)/h.TileHeight
	end := pxrfile.HeaderSize + 8*nx*ny
	if end > len(b) {
		return io.ErrUnexpectedEOF
	}
	// Directory entries may alias. Bound the total packet work even when
	// many tiles refer to the same padded region.
	remaining := imagelimit.MaxBytes
	for i := range nx * ny {
		p := b[pxrfile.HeaderSize+i*8:]
		offset, length := binary.LittleEndian.Uint32(p), binary.LittleEndian.Uint32(p[4:])
		if offset == 0 && length == 0 {
			if h.Storage >= 2 && nx*ny == 1 && binary.LittleEndian.Uint32(b[420:]) == 0 {
				// Flat Photoshop-style layout with no usable directory.
				offset = 1024
			} else {
				continue
			}
		}
		if offset < uint32(end) || offset > uint32(len(b)) || length > uint32(len(b))-offset {
			return fmt.Errorf("pxr: invalid tile %d range", i)
		}
		data := b[offset:]
		// The simple dumped layout allows a zero length with a valid offset.
		if length != 0 {
			data = data[:length]
		} else if nx*ny != 1 || h.Storage < 2 {
			return fmt.Errorf("pxr: missing tile %d length", i)
		}
		if h.Storage < 2 {
			remaining -= len(data)
			if remaining < 0 {
				return imagelimit.ErrInputTooLarge
			}
		}
		x, y := (i%nx)*h.TileWidth, (i/nx)*h.TileHeight
		t := tile{h: h, x: x, y: y, step: 1 + h.Storage%2, dst: dst}
		if err := t.decode(data); err != nil {
			return fmt.Errorf("pxr: tile %d: %w", i, err)
		}
	}
	return nil
}

func model(h Header) color.Model {
	if h.Depth() == 12 {
		if h.Channels() == 1 {
			return color.Gray16Model
		}
		if h.HasAlpha() && h.AlphaMode == 0 {
			return color.RGBA64Model
		}
		return color.NRGBA64Model
	}
	if h.Channels() == 1 {
		return color.GrayModel
	}
	if h.HasAlpha() && h.AlphaMode == 0 {
		return color.RGBAModel
	}
	return color.NRGBAModel
}
