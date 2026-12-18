package qoi

import (
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"
	"reflect"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/nativeexport"
)

// Encoder writes QOI still images with eight bits per channel.
type Encoder struct{}

func init() {
	if err := picsetgo.RegisterEncoder(Encoder{}); err != nil {
		panic(err)
	}
}

func (Encoder) FormatInfo() picsetgo.ExportFormatInfo {
	return picsetgo.ExportFormatInfo{
		FormatInfo: (Decoder{}).FormatInfo(), SupportsTransparency: true,
		SupportsPartialAlpha: true, MaxBitDepth: 8,
	}
}

// Encode writes a QOI image to w. Samples with higher precision are reduced
// to eight bits per channel. The caller retains ownership of w.
func Encode(w io.Writer, img image.Image) error {
	if src, ok := img.(*picsetgo.Image); ok {
		return picsetgo.Encode(w, src, "qoi", nil)
	}
	return picsetgo.Encode(w, &picsetgo.Image{Image: img}, "qoi", nil)
}

func (Encoder) Encode(w io.Writer, img *picsetgo.Image, options any) error {
	if options != nil {
		return fmt.Errorf("%w: QOI does not use format options", picsetgo.ErrInvalidEncodeOptions)
	}
	if nativeexport.NilWriter(w) || img == nil || img.Image == nil {
		return errors.New("QOI requires a writer and image")
	}
	src := img.Image
	if v := reflect.ValueOf(src); v.Kind() == reflect.Pointer && v.IsNil() {
		return errors.New("QOI requires a non-nil image")
	}
	bounds := src.Bounds()
	if err := imagelimit.Dimensions(bounds.Dx(), bounds.Dy()); err != nil {
		return err
	}

	buf := make([]byte, 14, 4096)
	copy(buf, "qoif")
	binary.BigEndian.PutUint32(buf[4:], uint32(bounds.Dx()))
	binary.BigEndian.PutUint32(buf[8:], uint32(bounds.Dy()))
	buf[12] = 4
	if o, ok := src.(interface{ Opaque() bool }); ok && o.Opaque() {
		buf[12] = 3
	}
	if img.Format == "qoi" && img.Meta["colorSpace"] == byte(1) {
		buf[13] = 1
	}

	var index [64]color.NRGBA
	prev := color.NRGBA{A: 255}
	var run byte
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			// Reserve room for a pending run, an RGBA chunk and the end marker.
			if cap(buf)-len(buf) < 1+5+8 {
				if err := nativeexport.Write(w, buf); err != nil {
					return err
				}
				buf = buf[:0]
			}
			px := pixelAt(src, x, y)
			if px == prev {
				run++
				if run == 62 {
					buf = append(buf, 0xfd)
					run = 0
				}
				continue
			}
			if run != 0 {
				buf = append(buf, 0xc0|(run-1))
				run = 0
			}
			slot := qoiIndexPos(px)
			if index[slot] == px {
				buf = append(buf, byte(slot))
			} else {
				index[slot] = px
				buf = appendColor(buf, prev, px)
			}
			prev = px
		}
	}
	if run != 0 {
		buf = append(buf, 0xc0|(run-1))
	}
	return nativeexport.Write(w, append(buf, 0, 0, 0, 0, 0, 0, 0, 1))
}

func appendColor(buf []byte, prev, px color.NRGBA) []byte {
	if px.A != prev.A {
		return append(buf, 0xff, px.R, px.G, px.B, px.A)
	}
	// Byte arithmetic wraps at 256. Bias the deltas into their unsigned
	// bit fields before checking whether DIFF or LUMA can represent them.
	dr, dg, db := px.R-prev.R, px.G-prev.G, px.B-prev.B
	if dr+2 < 4 && dg+2 < 4 && db+2 < 4 {
		return append(buf, 0x40|(dr+2)<<4|(dg+2)<<2|(db+2))
	}
	red, green, blue := dr-dg+8, dg+32, db-dg+8
	if red < 16 && green < 64 && blue < 16 {
		return append(buf, 0x80|green, red<<4|blue)
	}
	return append(buf, 0xfe, px.R, px.G, px.B)
}

// Preserve straight colors even when alpha is zero.
func pixelAt(src image.Image, x, y int) color.NRGBA {
	switch img := src.(type) {
	case *image.NRGBA:
		return img.NRGBAAt(x, y)
	case *image.NRGBA64:
		return highBytes(img.NRGBA64At(x, y))
	case *image.RGBA:
		v := img.RGBAAt(x, y)
		if v.A == 255 {
			return color.NRGBA(v)
		}
		return color.NRGBAModel.Convert(v).(color.NRGBA)
	}
	c := src.At(x, y)
	switch v := c.(type) {
	case color.NRGBA:
		return v
	case *color.NRGBA:
		return *v
	case color.NRGBA64:
		return highBytes(v)
	case *color.NRGBA64:
		return highBytes(*v)
	default:
		return color.NRGBAModel.Convert(c).(color.NRGBA)
	}
}

func highBytes(v color.NRGBA64) color.NRGBA {
	return color.NRGBA{byte(v.R >> 8), byte(v.G >> 8), byte(v.B >> 8), byte(v.A >> 8)}
}
