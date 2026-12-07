package xbm

import (
	"bufio"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/nativeexport"
)

// Encoder writes monochrome X11 bitmaps.
type Encoder struct{}

func init() {
	if err := picsetgo.RegisterEncoder(Encoder{}); err != nil {
		panic(err)
	}
}

func (Encoder) FormatInfo() picsetgo.ExportFormatInfo {
	return picsetgo.ExportFormatInfo{FormatInfo: (Decoder{}).FormatInfo(), MaxBitDepth: 1}
}

// Encode writes an X11 bitmap, composites transparency onto white and maps
// grayscale values below 128 to black. It leaves w open.
func Encode(w io.Writer, img image.Image) error {
	if decoded, ok := img.(*picsetgo.Image); ok {
		return picsetgo.Encode(w, decoded, "xbm", nil)
	}
	return picsetgo.Encode(w, &picsetgo.Image{Image: img}, "xbm", nil)
}

func (Encoder) Encode(w io.Writer, img *picsetgo.Image, options any) error {
	if options != nil {
		return fmt.Errorf("%w: XBM does not use format options", picsetgo.ErrInvalidEncodeOptions)
	}
	if nativeexport.NilWriter(w) || img == nil || img.Image == nil {
		return errors.New("XBM requires a writer and image")
	}
	bounds := img.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	if err := imagelimit.Dimensions(width, height); err != nil {
		return err
	}
	header := fmt.Appendf(nil, "#define picsetgo_width %d\n#define picsetgo_height %d\n", width, height)
	for _, key := range []string{"x_hot", "y_hot"} {
		if coordinate, ok := img.Meta[key].(int); ok {
			header = fmt.Appendf(header, "#define picsetgo_%s %d\n", key, coordinate)
		}
	}
	header = append(header, "static unsigned char picsetgo_bits[] = {\n   "...)
	const (
		digits        = "0123456789abcdef"
		valuesPerLine = 12
		separator     = ", "
		lineSeparator = ",\n   "
		trailer       = "};\n"
	)
	values := ((width + 7) / 8) * height
	lineBreaks := (values - 1) / valuesPerLine
	if _, err := imagelimit.Add(len(header), values*len("0x00"), (values-1)*len(separator),
		lineBreaks*(len(lineSeparator)-len(separator)), len(trailer)); err != nil {
		return err
	}
	output := bufio.NewWriter(w)
	output.Write(header)
	var count int
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := 0; x < width; x += 8 {
			var value byte
			for bit := range min(8, width-x) {
				pixel := nativeexport.OverWhite(img.At(bounds.Min.X+x+bit, y))
				if color.GrayModel.Convert(pixel).(color.Gray).Y < 128 {
					value |= 1 << bit
				}
			}
			switch {
			case count == 0:
			case count%valuesPerLine == 0:
				output.WriteString(lineSeparator)
			default:
				output.WriteString(separator)
			}
			literal := [4]byte{'0', 'x', digits[value>>4], digits[value&15]}
			if _, err := output.Write(literal[:]); err != nil {
				return err
			}
			count++
		}
	}
	output.WriteString(trailer)
	return output.Flush()
}
