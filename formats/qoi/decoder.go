// Package qoi registers a Quite OK Image (QOI) decoder and encoder.
// Use [Encode] to write a still image with straight 8-bit RGB or RGBA
// samples. Decoding and re-encoding a QOI preserves its color space flag.
package qoi

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

type Decoder struct{}

func init() { picsetgo.Register(Decoder{}) }

func (Decoder) Format() string { return "qoi" }

func (Decoder) DecoderFeatures() picsetgo.DecoderFeatures {
	return picsetgo.DecoderFeatures{
		MaxBitDepth: 8, SupportsTransparency: new(true),
		SupportsAnimation: new(false), SupportsHDR: new(false),
		SupportsMipmaps: new(false), SupportsMultipleImages: new(false),
		SupportsEmbeddedPreview: new(false),
	}
}

func (Decoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{
		Format:      "qoi",
		Description: "Quite OK Image (QOI) lossless image format",
		Extensions:  []string{".qoi"},
		MimeTypes:   []string{"image/x-qoi"},
	}
}

func (Decoder) Match(data []byte) bool {
	return len(data) >= 4 && string(data[:4]) == "qoif"
}

func qoiIndexPos(px color.NRGBA) int {
	return int((uint32(px.R)*3 + uint32(px.G)*5 + uint32(px.B)*7 + uint32(px.A)*11) % 64)
}

func (Decoder) Decode(data []byte) (*picsetgo.Image, error) {
	d := Decoder{}
	if !d.Match(data) {
		return nil, errors.New("not a QOI image")
	}
	if len(data) < 22 {
		return nil, errors.New("truncated QOI header")
	}
	if string(data[:4]) != "qoif" {
		return nil, errors.New("invalid QOI magic")
	}

	width := int(binary.BigEndian.Uint32(data[4:8]))
	height := int(binary.BigEndian.Uint32(data[8:12]))
	channels := data[12]
	if width <= 0 || height <= 0 {
		return nil, errors.New("invalid QOI dimensions")
	}
	if channels != 3 && channels != 4 {
		return nil, fmt.Errorf("unsupported QOI channel count %d", channels)
	}
	if data[13] > 1 {
		return nil, fmt.Errorf("unsupported QOI colorspace %d", data[13])
	}

	pixelCount, err := imagelimit.PixelCount(width, height)
	if err != nil {
		return nil, err
	}
	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	index := [64]color.NRGBA{}

	prev := color.NRGBA{R: 0, G: 0, B: 0, A: 255}
	pos := 14
	px := 0
	writePixel := func() {
		dest := img.Pix[4*px : 4*px+4]
		dest[0], dest[1], dest[2], dest[3] = prev.R, prev.G, prev.B, prev.A
		px++
	}

	for px < pixelCount {
		if pos >= len(data) {
			return nil, errors.New("truncated QOI data")
		}
		b := data[pos]
		pos++

		switch {
		case b == 0xfe:
			if pos+2 >= len(data) {
				return nil, errors.New("truncated QOI RGB chunk")
			}
			prev.R = data[pos]
			prev.G = data[pos+1]
			prev.B = data[pos+2]
			pos += 3
			writePixel()
		case b == 0xff:
			if pos+3 >= len(data) {
				return nil, errors.New("truncated QOI RGBA chunk")
			}
			prev.R = data[pos]
			prev.G = data[pos+1]
			prev.B = data[pos+2]
			prev.A = data[pos+3]
			pos += 4
			writePixel()
		case b&0xc0 == 0x00:
			prev = index[int(b)]
			writePixel()
		case b&0xc0 == 0x40:
			prev.R += ((b >> 4) & 0x03) - 2
			prev.G += ((b >> 2) & 0x03) - 2
			prev.B += (b & 0x03) - 2
			writePixel()
		case b&0xc0 == 0x80:
			if pos >= len(data) {
				return nil, errors.New("truncated QOI LUMA chunk")
			}
			b2 := data[pos]
			pos++
			dg := int8(b&0x3f) - 32
			drDg := int8((b2>>4)&0x0f) - 8
			dbDg := int8(b2&0x0f) - 8
			prev.R = uint8(int(prev.R) + int(dg) + int(drDg))
			prev.G = uint8(int(prev.G) + int(dg))
			prev.B = uint8(int(prev.B) + int(dg) + int(dbDg))
			writePixel()
		case b&0xc0 == 0xc0:
			run := int(b&0x3f) + 1
			if px+run > pixelCount {
				return nil, errors.New("QOI run exceeds image size")
			}
			span := img.Pix[4*px : 4*(px+run)]
			rgba := uint32(prev.R) | uint32(prev.G)<<8 | uint32(prev.B)<<16 | uint32(prev.A)<<24
			for i := 0; i < len(span); i += 4 {
				binary.LittleEndian.PutUint32(span[i:i+4], rgba)
			}
			px += run
		}

		index[qoiIndexPos(prev)] = prev
	}

	if pos+8 != len(data) {
		return nil, errors.New("invalid QOI end marker")
	}
	if !bytes.Equal(data[pos:pos+8], []byte{0, 0, 0, 0, 0, 0, 0, 1}) {
		return nil, errors.New("invalid QOI end marker")
	}

	return &picsetgo.Image{Image: img, Format: "qoi", Meta: map[string]any{
		"width": width, "height": height, "channels": channels, "colorSpace": data[13],
	}}, nil
}

func (Decoder) ImageConfig(data []byte) (image.Config, error) {
	return DecodeConfig(bytes.NewReader(data))
}

func (d Decoder) MatchHeader(data []byte) bool { return d.Match(data) }
