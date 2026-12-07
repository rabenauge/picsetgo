// Package gim reads Sony GIM 1.00 images.
package gim

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"io"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/imagereader"
)

// Decoder reads the first picture, frame and mipmap level.
type Decoder struct{}

func init() { picsetgo.Register(Decoder{}) }

func (Decoder) Format() string { return "gim" }

func (d Decoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{Format: d.Format(), Description: "Sony PlayStation GIM image", Extensions: []string{".gim"}}
}

func byteOrder(b []byte) binary.ByteOrder {
	if len(b) >= 8 {
		switch string(b[:8]) {
		case "MIG.00.1":
			return binary.LittleEndian
		case ".GIM1.00":
			return binary.BigEndian
		}
	}
	return nil
}

func (Decoder) Match(data []byte) bool { return byteOrder(data) != nil }

func (d Decoder) MatchSignature(data []byte) bool { return d.Match(data) }

func (d Decoder) Decode(data []byte) (*picsetgo.Image, error) {
	if len(data) > imagelimit.MaxBytes {
		return nil, imagelimit.ErrInputTooLarge
	}
	p, err := readPicture(bytes.NewReader(data), len(data), false)
	if err != nil {
		return nil, err
	}
	s := p.image
	img := image.NewNRGBA(image.Rect(0, 0, s.width, s.height))
	if s.compressed() {
		s.decodeDXT(img, data[s.base:], p.bo)
	} else {
		var pal []byte
		if s.indexed() {
			pal = data[p.palette.base:]
		}
		for y := 0; y < s.height; y++ {
			for x := 0; x < s.width; x++ {
				offset := s.offset(x, y)
				var c color.NRGBA
				if s.indexed() {
					i := s.index(data[s.base+offset:], x)
					if i >= uint32(p.palette.width*p.palette.height) {
						return nil, errors.New("GIM index exceeds palette dimensions")
					}
					px, py := int(i)%p.palette.width, int(i)/p.palette.width
					c = p.palette.color(pal[p.palette.offset(px, py):])
				} else {
					c = s.color(data[s.base+offset:])
				}
				img.SetNRGBA(x, y, c)
			}
		}
	}
	meta := map[string]any{"width": s.width, "height": s.height, "pixelFormat": s.formatName(), "pixelOrder": s.order, "mipmapCount": s.levels, "frameCount": s.frames, "mipLevel": 0}
	if s.indexed() {
		meta["paletteEntries"] = p.palette.width * p.palette.height
		meta["paletteFormat"] = p.palette.formatName()
	}
	return &picsetgo.Image{Image: img, Format: d.Format(), Meta: meta}, nil
}

// Decode reads the base level of the first image.
func Decode(r io.Reader) (image.Image, error) { return imagereader.Decode(r, Decoder{}) }

// DecodeConfig reads through the first image descriptor and its frame index.
func DecodeConfig(r io.Reader) (image.Config, error) {
	p, err := readPicture(r, imagelimit.MaxBytes, true)
	if err != nil {
		return image.Config{}, err
	}
	return image.Config{Width: p.image.width, Height: p.image.height, ColorModel: color.NRGBAModel}, nil
}
