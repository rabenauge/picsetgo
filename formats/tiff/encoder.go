package tiff

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"io"
	"math"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/nativeexport"
	stdtiff "golang.org/x/image/tiff"
)

// EncodeOptions configures still TIFF export. The default uses lossless Deflate.
type EncodeOptions struct {
	// Uncompressed writes the raster without compression or strip buffering.
	Uncompressed bool
}

// Encoder writes the primary image as a classic TIFF.
type Encoder struct{}

func init() {
	if err := picsetgo.RegisterEncoder(Encoder{}); err != nil {
		panic(err)
	}
}

func (Encoder) FormatInfo() picsetgo.ExportFormatInfo {
	info := (Decoder{}).FormatInfo()
	info.Description = "Classic TIFF image"
	info.Extensions = []string{".tif", ".tiff"}
	return picsetgo.ExportFormatInfo{
		FormatInfo:           info,
		SupportsTransparency: true, SupportsPartialAlpha: true, MaxBitDepth: 16,
	}
}

// Encode writes a losslessly compressed TIFF image and leaves w open.
func Encode(w io.Writer, img image.Image) error {
	return picsetgo.Encode(w, &picsetgo.Image{Image: img}, "tiff", nil)
}

func (Encoder) Encode(w io.Writer, img *picsetgo.Image, options any) error {
	opts := stdtiff.Options{Compression: stdtiff.Deflate}
	if options != nil {
		value, ok := options.(*EncodeOptions)
		if !ok {
			return fmt.Errorf("%w: TIFF expects *tiff.EncodeOptions", picsetgo.ErrInvalidEncodeOptions)
		}
		if value != nil && value.Uncompressed {
			opts.Compression = stdtiff.Uncompressed
		}
	}
	if nativeexport.NilWriter(w) || img == nil || img.Image == nil {
		return fmt.Errorf("TIFF requires a writer and image")
	}
	bounds := img.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	if err := imagelimit.Dimensions(width, height); err != nil {
		return err
	}
	// x/image stores both dimensions and the strip height in 16-bit fields.
	if width > math.MaxUint16 || height > math.MaxUint16 {
		return fmt.Errorf("TIFF export dimensions exceed the %d-pixel per-axis limit", math.MaxUint16)
	}
	if _, err := imagelimit.Bytes(width, height, 8); err != nil {
		return err
	}
	return stdtiff.Encode(completeWriter{w}, tiffRaster(img.Image), &opts)
}

// completeWriter catches short writes in x/image's fixed-size writes.
type completeWriter struct{ io.Writer }

func (w completeWriter) Write(p []byte) (int, error) {
	n, err := w.Writer.Write(p)
	if err == nil && n != len(p) {
		err = io.ErrShortWrite
	}
	return n, err
}

func tiffRaster(src image.Image) image.Image {
	bounds := src.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	switch raster := src.(type) {
	case *image.Gray:
		packed := *raster
		packed.Pix, packed.Stride = packTIFFRows(raster.Pix, raster.Stride, width, height)
		return &packed
	case *image.RGBA:
		packed := *raster
		packed.Pix, packed.Stride = packTIFFRows(raster.Pix, raster.Stride, 4*width, height)
		return &packed
	case *image.NRGBA:
		packed := *raster
		packed.Pix, packed.Stride = packTIFFRows(raster.Pix, raster.Stride, 4*width, height)
		return &packed
	case *image.Gray16, *image.RGBA64, *image.NRGBA64:
		return src
	case *image.Paletted:
		if opaque, _ := paletteSamples(raster.Palette); opaque {
			packed := *raster
			packed.Pix, packed.Stride = packTIFFRows(raster.Pix, raster.Stride, width, height)
			return &packed
		}
	}

	// The generic x/image path always writes 8-bit associated color.
	// Materialize other models when it would lose alpha or precision.
	model := src.ColorModel()
	switch model {
	case color.GrayModel, color.RGBAModel, color.AlphaModel:
		return src
	case color.Gray16Model:
		raster := image.NewGray16(bounds)
		draw.Draw(raster, bounds, src, bounds.Min, draw.Src)
		return raster
	case color.RGBA64Model, color.Alpha16Model:
		raster := image.NewRGBA64(bounds)
		draw.Draw(raster, bounds, src, bounds.Min, draw.Src)
		return raster
	}
	useEightBits := model == color.NRGBAModel
	if palette, ok := model.(color.Palette); ok {
		_, useEightBits = paletteSamples(palette)
	}
	if useEightBits {
		raster := image.NewNRGBA(bounds)
		for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
			for x := bounds.Min.X; x < bounds.Max.X; x++ {
				raster.Set(x, y, src.At(x, y))
			}
		}
		return raster
	}
	raster := image.NewNRGBA64(bounds)
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			raster.SetNRGBA64(x, y, straightTIFFColor(src.At(x, y)))
		}
	}
	return raster
}

// x/image's 8-bit fast path advances a full stride even after the final row.
func packTIFFRows(pix []byte, stride, rowBytes, height int) ([]byte, int) {
	if len(pix)/height >= stride {
		return pix, stride
	}
	packed := make([]byte, rowBytes*height)
	for y := 0; y < height; y++ {
		copy(packed[y*rowBytes:(y+1)*rowBytes], pix[y*stride:y*stride+rowBytes])
	}
	return packed, rowBytes
}

// TIFF color maps store 16-bit opaque entries. Preserve indexed rasters when
// possible and choose the sample depth when expansion is needed for alpha.
func paletteSamples(palette color.Palette) (opaque, eightBit bool) {
	opaque, eightBit = true, true
	for _, c := range palette {
		_, _, _, a := c.RGBA()
		opaque = opaque && a == 0xffff
		switch c.(type) {
		case color.Alpha, color.Gray, color.NRGBA, color.RGBA:
		default:
			eightBit = false
		}
	}
	return opaque, eightBit
}

func straightTIFFColor(c color.Color) color.NRGBA64 {
	switch value := c.(type) {
	case color.NRGBA:
		return color.NRGBA64{R: uint16(value.R) * 257, G: uint16(value.G) * 257, B: uint16(value.B) * 257, A: uint16(value.A) * 257}
	case *color.NRGBA:
		return straightTIFFColor(*value)
	case *color.NRGBA64:
		return *value
	default:
		return color.NRGBA64Model.Convert(c).(color.NRGBA64)
	}
}
