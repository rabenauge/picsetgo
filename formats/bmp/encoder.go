package bmp

import (
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"io"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/dib"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/nativeexport"
)

// Encoder writes opaque Windows bitmaps with 8 bits per color channel.
type Encoder struct{}

func init() {
	if err := picsetgo.RegisterEncoder(Encoder{}); err != nil {
		panic(err)
	}
}

func (Encoder) FormatInfo() picsetgo.ExportFormatInfo {
	return picsetgo.ExportFormatInfo{FormatInfo: (Decoder{}).FormatInfo(), MaxBitDepth: 8}
}

// Encode writes a BMP image, composites transparency onto white, and leaves w open.
func Encode(w io.Writer, img image.Image) error {
	return picsetgo.Encode(w, &picsetgo.Image{Image: img}, "bmp", nil)
}

func (Encoder) Encode(w io.Writer, img *picsetgo.Image, options any) error {
	if options != nil {
		return fmt.Errorf("%w: BMP does not use format options", picsetgo.ErrInvalidEncodeOptions)
	}
	if nativeexport.NilWriter(w) || img == nil || img.Image == nil {
		return errors.New("BMP requires a writer and image")
	}
	bounds := img.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	if err := imagelimit.Dimensions(width, height); err != nil {
		return err
	}

	var palette, indexedPixels []byte
	var indexedStride int
	switch src := img.Image.(type) {
	case *image.Gray:
		palette = make([]byte, 4*256)
		for i := range 256 {
			gray := byte(i)
			palette[4*i], palette[4*i+1], palette[4*i+2] = gray, gray, gray
		}
		indexedPixels, indexedStride = src.Pix, src.Stride
	case *image.Paletted:
		if len(src.Palette) == 0 || len(src.Palette) > 256 {
			return errors.New("BMP palette must contain 1 to 256 colors")
		}
		palette = make([]byte, 4*len(src.Palette))
		for i, c := range src.Palette {
			if c == nil {
				return fmt.Errorf("BMP palette color %d is missing", i)
			}
			rgb := nativeexport.OverWhite(c)
			palette[4*i], palette[4*i+1], palette[4*i+2] = rgb.B, rgb.G, rgb.R
		}
		indexedPixels, indexedStride = src.Pix, src.Stride
	}

	depth := 24
	if palette != nil {
		depth = 8
	}
	stride, err := dib.Stride(width, depth)
	if err != nil {
		return err
	}
	imageSize, err := imagelimit.Bytes(stride, height)
	if err != nil {
		return err
	}
	const fileHeaderSize, infoHeaderSize = 14, 40
	pixelOffset := fileHeaderSize + infoHeaderSize + len(palette)
	fileSize, err := imagelimit.Add(pixelOffset, imageSize)
	if err != nil {
		return err
	}

	numColors := len(palette) / 4
	var header [fileHeaderSize + infoHeaderSize]byte
	copy(header[:2], "BM")
	binary.LittleEndian.PutUint32(header[2:6], uint32(fileSize))
	binary.LittleEndian.PutUint32(header[10:14], uint32(pixelOffset))
	binary.LittleEndian.PutUint32(header[14:18], infoHeaderSize)
	binary.LittleEndian.PutUint32(header[18:22], uint32(width))
	binary.LittleEndian.PutUint32(header[22:26], uint32(height))
	binary.LittleEndian.PutUint16(header[26:28], 1)
	binary.LittleEndian.PutUint16(header[28:30], uint16(depth))
	binary.LittleEndian.PutUint32(header[34:38], uint32(imageSize))
	binary.LittleEndian.PutUint32(header[46:50], uint32(numColors))
	if err := nativeexport.Write(w, header[:]); err != nil {
		return err
	}
	if palette != nil {
		if err := nativeexport.Write(w, palette); err != nil {
			return err
		}
	}

	// Positive DIB heights store the bottom row first. The reused row buffer
	// keeps its zero padding while each row's pixels are replaced.
	row := make([]byte, stride)
	for y := height - 1; y >= 0; y-- {
		if palette != nil {
			start := y * indexedStride
			copy(row[:width], indexedPixels[start:start+width])
			if numColors < 256 {
				for _, index := range row[:width] {
					if int(index) >= numColors {
						return fmt.Errorf("BMP palette index %d out of range", index)
					}
				}
			}
		} else {
			for x := range width {
				rgb := nativeexport.OverWhite(img.Image.At(bounds.Min.X+x, bounds.Min.Y+y))
				row[3*x], row[3*x+1], row[3*x+2] = rgb.B, rgb.G, rgb.R
			}
		}
		if err := nativeexport.Write(w, row); err != nil {
			return err
		}
	}
	return nil
}
