package avif

import (
	"fmt"
	"image"
	"image/color"
	"io"

	gavif "github.com/gen2brain/gav1d/avif"
	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/nativeexport"
	"github.com/rabenauge/picsetgo/internal/rasterconvert"
)

// EncodeOptions configures still AVIF export. Nil options use quality 60 and
// speed 6. Output is 8-bit grayscale or YCbCr 4:2:0 with an optional alpha plane.
type EncodeOptions struct {
	// Quality is 1–100; zero selects 60.
	Quality int
	// QualityAlpha is 1–100; zero follows Quality.
	QualityAlpha int
	// Speed is 0 (slowest) to 10 (fastest); -1 selects 6.
	// An explicit zero-valued options struct selects speed 0.
	Speed int
	// Lossless selects the lowest quantizer for color and alpha. RGB color
	// conversion and chroma subsampling still apply; RGB is not pixel-exact.
	Lossless bool
	// Threads limits parallel tile encoding; zero uses GOMAXPROCS.
	Threads int
}

// Encoder writes the primary image as AVIF using gav1d without CGO.
type Encoder struct{}

func init() {
	if err := picsetgo.RegisterEncoder(Encoder{}); err != nil {
		panic(err)
	}
}

func (Encoder) FormatInfo() picsetgo.ExportFormatInfo {
	return picsetgo.ExportFormatInfo{
		FormatInfo:           (Decoder{}).FormatInfo(),
		SupportsTransparency: true, SupportsPartialAlpha: true, MaxBitDepth: 8,
	}
}

// Encode leaves the writer, source image and options owned by the caller.
// Invalid options and dimensions are rejected before any bytes are written.
func (Encoder) Encode(w io.Writer, img *picsetgo.Image, options any) error {
	opts := gavif.EncodeOptions{Speed: gavif.DefaultSpeed}
	if options != nil {
		value, ok := options.(*EncodeOptions)
		if !ok {
			return fmt.Errorf("%w: AVIF expects *avif.EncodeOptions", picsetgo.ErrInvalidEncodeOptions)
		}
		if value != nil {
			opts = gavif.EncodeOptions(*value)
		}
	}
	if opts.Quality < 0 || opts.Quality > 100 || opts.QualityAlpha < 0 || opts.QualityAlpha > 100 || opts.Speed < -1 || opts.Speed > 10 || opts.Threads < 0 {
		return fmt.Errorf("%w: AVIF quality must be 0–100, speed -1–10 and threads nonnegative", picsetgo.ErrInvalidEncodeOptions)
	}
	if nativeexport.NilWriter(w) || img == nil || nativeexport.NilImage(img.Image) {
		return fmt.Errorf("AVIF requires a writer and image")
	}
	bounds := img.Bounds()
	if err := imagelimit.Dimensions(bounds.Dx(), bounds.Dy()); err != nil {
		return err
	}
	// AV1 sequence headers have at most 16 bits per dimension. gav1d does
	// not reject larger dimensions before allocating and converting pixels.
	if bounds.Dx() > 65536 || bounds.Dy() > 65536 {
		return fmt.Errorf("AVIF dimensions exceed the 65536-pixel per-axis limit")
	}
	// Match the decoder's conservative output allowance even for 16-bit input.
	if _, err := imagelimit.Bytes(bounds.Dx(), bounds.Dy(), 8); err != nil {
		return err
	}
	source := img.Image
	switch pixels := source.(type) {
	case *image.NRGBA64:
		source = straight8View{pixels}
	case *image.YCbCr, *image.NYCbCrA:
		// gav1d's direct 4:2:0 plane path assumes an even crop origin. Use
		// pixel conversion for odd origins so chroma is sampled correctly.
		if bounds.Min.X&1 != 0 || bounds.Min.Y&1 != 0 {
			source = struct{ image.Image }{source}
		}
	}
	return gavif.Encode(completeWriter{w}, source, opts)
}

// Expose straight samples without allocating another full image. gav1d's
// generic conversion goes through premultiplied RGBA and loses hidden RGB.
type straight8View struct{ src *image.NRGBA64 }

func (s straight8View) Bounds() image.Rectangle { return s.src.Bounds() }
func (s straight8View) ColorModel() color.Model { return color.NRGBAModel }
func (s straight8View) At(x, y int) color.Color {
	return rasterconvert.Narrow(s.src.NRGBA64At(x, y))
}

// gav1d writes the encoded buffer once but does not detect a short nil-error
// write. Preserve writer errors and enforce the io.Writer contract here.
type completeWriter struct{ io.Writer }

func (w completeWriter) Write(p []byte) (int, error) {
	n, err := w.Writer.Write(p)
	if err == nil && n != len(p) {
		err = io.ErrShortWrite
	}
	return n, err
}
