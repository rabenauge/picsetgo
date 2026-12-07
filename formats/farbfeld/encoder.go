package farbfeld

import (
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/nativeexport"
)

// Encoder writes uncompressed 16-bit RGBA samples in row-major order.
type Encoder struct{}

func init() {
	if err := picsetgo.RegisterEncoder(Encoder{}); err != nil {
		panic(err)
	}
}

func (Encoder) FormatInfo() picsetgo.ExportFormatInfo {
	return picsetgo.ExportFormatInfo{
		FormatInfo: (Decoder{}).FormatInfo(), SupportsTransparency: true,
		SupportsPartialAlpha: true, MaxBitDepth: 16,
	}
}

// Encode writes a Farbfeld image and leaves w open.
func Encode(w io.Writer, img image.Image) error {
	return picsetgo.Encode(w, &picsetgo.Image{Image: img}, "farbfeld", nil)
}

func (Encoder) Encode(w io.Writer, img *picsetgo.Image, options any) error {
	if options != nil {
		return fmt.Errorf("%w: Farbfeld does not use format options", picsetgo.ErrInvalidEncodeOptions)
	}
	if nativeexport.NilWriter(w) || img == nil || img.Image == nil {
		return errors.New("Farbfeld requires a writer and image")
	}
	bounds := img.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	pixels, err := imagelimit.PixelCount(width, height)
	if err != nil {
		return err
	}
	const headerSize, pixelSize = 16, 8
	if _, err := imagelimit.Add(headerSize, pixels*pixelSize); err != nil {
		return err
	}

	var buf [4096]byte
	copy(buf[:], "farbfeld")
	binary.BigEndian.PutUint32(buf[8:12], uint32(width))
	binary.BigEndian.PutUint32(buf[12:16], uint32(height))
	used := headerSize
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			pixel := straightRGBA64(img.Image.At(x, y))
			dst := buf[used : used+pixelSize]
			binary.BigEndian.PutUint16(dst[0:2], pixel.R)
			binary.BigEndian.PutUint16(dst[2:4], pixel.G)
			binary.BigEndian.PutUint16(dst[4:6], pixel.B)
			binary.BigEndian.PutUint16(dst[6:8], pixel.A)
			used += pixelSize
			if used == len(buf) {
				if err := nativeexport.Write(w, buf[:]); err != nil {
					return err
				}
				used = 0
			}
		}
	}
	if used != 0 {
		return nativeexport.Write(w, buf[:used])
	}
	return nil
}

func straightRGBA64(c color.Color) color.NRGBA64 {
	switch value := c.(type) {
	case color.NRGBA:
		return expandChannels(value)
	case *color.NRGBA:
		return expandChannels(*value)
	case *color.NRGBA64:
		return *value
	default:
		return color.NRGBA64Model.Convert(c).(color.NRGBA64)
	}
}

func expandChannels(c color.NRGBA) color.NRGBA64 {
	return color.NRGBA64{R: uint16(c.R) * 257, G: uint16(c.G) * 257, B: uint16(c.B) * 257, A: uint16(c.A) * 257}
}
