package tga

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"io"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/nativeexport"
	"github.com/rabenauge/picsetgo/internal/texturemip"
)

// Encoder writes top-left TGA 2.0 truecolor images.
type Encoder struct{}

// EncodeOptions selects optional scanline compression.
type EncodeOptions struct{ RLE bool }

func init() {
	if err := picsetgo.RegisterEncoder(Encoder{}); err != nil {
		panic(err)
	}
}

func (Encoder) FormatInfo() picsetgo.ExportFormatInfo {
	info := (Decoder{}).FormatInfo()
	info.Description = "Truevision TGA 2.0 truecolor image with optional RLE"
	return picsetgo.ExportFormatInfo{FormatInfo: info, SupportsTransparency: true, SupportsPartialAlpha: true, MaxBitDepth: 8}
}

// Encode writes an uncompressed TGA image.
func Encode(w io.Writer, img image.Image) error {
	if v, ok := img.(*picsetgo.Image); ok {
		return picsetgo.Encode(w, v, "tga", nil)
	}
	return picsetgo.Encode(w, &picsetgo.Image{Image: img}, "tga", nil)
}

func (Encoder) Encode(w io.Writer, img *picsetgo.Image, options any) error {
	opts, ok := options.(*EncodeOptions)
	if options != nil && !ok {
		return fmt.Errorf("%w: expected *tga.EncodeOptions", picsetgo.ErrInvalidEncodeOptions)
	}
	if nativeexport.NilWriter(w) || img == nil || nativeexport.NilImage(img.Image) {
		return errors.New("TGA export requires a writer and image")
	}
	b := img.Image.Bounds()
	width, height := b.Dx(), b.Dy()
	if width > 65535 || height > 65535 || b.Empty() {
		return fmt.Errorf("invalid TGA bounds %v", b)
	}
	if err := imagelimit.Dimensions(width, height); err != nil {
		return err
	}
	var h [headerSize]byte
	h[2], h[16], h[17] = 2, 32, 0x28
	if opaque, ok := img.Image.(interface{ Opaque() bool }); ok && opaque.Opaque() {
		h[16], h[17] = 24, 0x20
	}
	binary.LittleEndian.PutUint16(h[12:], uint16(width))
	binary.LittleEndian.PutUint16(h[14:], uint16(height))
	step := int(h[16] / 8)
	row := make([]byte, width*step)
	var packed []byte
	if opts != nil && opts.RLE {
		h[2] = 10
		packed = make([]byte, 0, len(row)+width)
	}
	if err := nativeexport.Write(w, h[:]); err != nil {
		return err
	}
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x, i := b.Min.X, 0; x < b.Max.X; x, i = x+1, i+step {
			c := texturemip.StraightRGBA8(img.Image.At(x, y))
			row[i], row[i+1], row[i+2] = c.B, c.G, c.R
			if step == 4 {
				row[i+3] = c.A
			}
		}
		data := row
		if packed != nil {
			data = packRow(packed[:0], row, step)
		}
		if err := nativeexport.Write(w, data); err != nil {
			return err
		}
	}
	return nativeexport.Write(w, []byte("\x00\x00\x00\x00\x00\x00\x00\x00TRUEVISION-XFILE.\x00"))
}

// Packets hold at most 128 pixels and never cross scanlines.
func packRow(dst, row []byte, step int) []byte {
	repeat := func(i int) bool { return i+2*step <= len(row) && bytes.Equal(row[i:i+step], row[i+step:i+2*step]) }
	for len(row) > 0 {
		n := 1
		limit := min(128, len(row)/step)
		if repeat(0) {
			for n < limit && repeat((n-1)*step) {
				n++
			}
			dst = append(dst, 0x80|byte(n-1))
			dst = append(dst, row[:step]...)
		} else {
			for n < limit && !repeat(n*step) {
				n++
			}
			dst = append(dst, byte(n-1))
			dst = append(dst, row[:n*step]...)
		}
		row = row[n*step:]
	}
	return dst
}
