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

func init() {
	if err := picsetgo.RegisterEncoder(Encoder{}); err != nil {
		panic(err)
	}
}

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
	if opaque, ok := src.(interface{ Opaque() bool }); !ok || !opaque.Opaque() {
		src = whiteMatte{src}
	}
	return stdjpeg.Encode(w, src, opts)
}

type whiteMatte struct{ image.Image }

func (whiteMatte) ColorModel() color.Model { return color.RGBAModel }

func (m whiteMatte) At(x, y int) color.Color {
	return nativeexport.OverWhite(m.Image.At(x, y))
}
