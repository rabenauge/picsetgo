package jpeg

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	stdjpeg "image/jpeg"
	"io"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/nativeexport"
)

// Encoder writes an 8-bit JPEG. It composites transparency over white.
type Encoder struct{}

func (Encoder) FormatInfo() picsetgo.ExportFormatInfo {
	return picsetgo.ExportFormatInfo{
		FormatInfo:  (Decoder{}).FormatInfo(),
		MaxBitDepth: 8,
	}
}

func (Encoder) Encode(w io.Writer, img *picsetgo.Image, options any) error {
	var opts *stdjpeg.Options
	if options != nil {
		var ok bool
		opts, ok = options.(*stdjpeg.Options)
		if !ok || (opts != nil && (opts.Quality < 1 || opts.Quality > 100)) {
			return fmt.Errorf("%w: expected *jpeg.Options with quality in 1–100", picsetgo.ErrInvalidEncodeOptions)
		}
	}
	if nativeexport.NilWriter(w) || img == nil || img.Image == nil {
		return errors.New("JPEG requires a writer and image")
	}
	size := img.Bounds().Size()
	if err := imagelimit.Dimensions(size.X, size.Y); err != nil {
		return err
	}
	if size.X >= 1<<16 || size.Y >= 1<<16 {
		return errors.New("JPEG width and height must be less than 65536")
	}
	src := img.Image
	if n, ok := src.(*image.NRGBA); ok {
		if n.Opaque() {
			// With full alpha the layouts coincide. Let image/jpeg use its
			// direct RGBA block reader without copying the source raster.
			src = (*image.RGBA)(n)
		} else {
			src = nrgbaMatte{n}
		}
	} else if p, ok := src.(*image.RGBA); ok {
		if !p.Opaque() {
			src = rgbaMatte{p}
		}
	} else if opaque, ok := src.(interface{ Opaque() bool }); !ok || !opaque.Opaque() {
		src = whiteMatte{src}
	}
	return stdjpeg.Encode(w, src, opts)
}

// Hand image/jpeg a view of the source pixel instead of allocating two
// interface values for the original color and its white composite.
type nrgbaMatte struct{ src *image.NRGBA }
type mattePixel [4]byte

func (m nrgbaMatte) ColorModel() color.Model { return color.RGBAModel }
func (m nrgbaMatte) Bounds() image.Rectangle { return m.src.Rect }

func (m nrgbaMatte) At(x, y int) color.Color {
	i := m.src.PixOffset(x, y)
	return (*mattePixel)(m.src.Pix[i : i+4])
}

func (p *mattePixel) RGBA() (r, g, b, a uint32) {
	r, g, b, a = (color.NRGBA{R: p[0], G: p[1], B: p[2], A: p[3]}).RGBA()
	white := 0xffff - a
	return r + white, g + white, b + white, 0xffff
}

// Premultiplied samples only need the white background added. A view
// into the original raster avoids boxing two color values per pixel.
type rgbaMatte struct{ src *image.RGBA }
type associatedPixel [4]byte

func (m rgbaMatte) ColorModel() color.Model { return color.RGBAModel }
func (m rgbaMatte) Bounds() image.Rectangle { return m.src.Rect }
func (m rgbaMatte) At(x, y int) color.Color {
	i := m.src.PixOffset(x, y)
	return (*associatedPixel)(m.src.Pix[i : i+4])
}
func (p *associatedPixel) RGBA() (r, g, b, a uint32) {
	white := 255 - p[3]
	return uint32(p[0]+white) * 257, uint32(p[1]+white) * 257, uint32(p[2]+white) * 257, 65535
}

type whiteMatte struct{ image.Image }

func (whiteMatte) ColorModel() color.Model { return color.RGBAModel }

func (m whiteMatte) At(x, y int) color.Color {
	return nativeexport.OverWhite(m.Image.At(x, y))
}
