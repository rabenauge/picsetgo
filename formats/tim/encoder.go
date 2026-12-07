package tim

import (
	"context"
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
	"github.com/rabenauge/picsetgo/internal/rasterconvert"
)

// Encoder writes an uncompressed PlayStation TIM from the rendered image.
type Encoder struct{}

// EncodeOptions selects indexed (4 or 8) or direct (16 or 24) bits per
// pixel. The zero value writes 16-bit RGB555 with binary transparency.
type EncodeOptions struct {
	BitDepth int
}

func init() {
	if err := picsetgo.RegisterEncoder(Encoder{}); err != nil {
		panic(err)
	}
}

func (Encoder) FormatInfo() picsetgo.ExportFormatInfo {
	return picsetgo.ExportFormatInfo{
		FormatInfo: (Decoder{}).FormatInfo(), SupportsTransparency: true, MaxBitDepth: 8,
	}
}

// Encode writes img as a TIM file and leaves w open.
func Encode(w io.Writer, img image.Image, opts *EncodeOptions) error {
	return picsetgo.Encode(w, &picsetgo.Image{Image: img}, "tim", &picsetgo.EncodeOptions{FormatOptions: opts})
}

func (Encoder) Encode(w io.Writer, img *picsetgo.Image, options any) error {
	opts, ok := options.(*EncodeOptions)
	if options != nil && !ok {
		return fmt.Errorf("%w: expected *tim.EncodeOptions", picsetgo.ErrInvalidEncodeOptions)
	}
	depth := 16
	if opts != nil && opts.BitDepth != 0 {
		depth = opts.BitDepth
	}
	if nativeexport.NilWriter(w) || img == nil || img.Image == nil {
		return errors.New("TIM export requires a writer and image")
	}
	if v := reflect.ValueOf(img.Image); v.Kind() == reflect.Pointer && v.IsNil() {
		return errors.New("TIM export requires an image")
	}
	b := img.Bounds()
	width, height := b.Dx(), b.Dy()
	if err := imagelimit.Dimensions(width, height); err != nil {
		return err
	}
	var flags uint32
	switch depth {
	case 4:
		flags = 8
	case 8:
		flags = 9
	case 16:
		flags = 2
	case 24:
		flags = 3
	default:
		return fmt.Errorf("%w: TIM bit depth must be 4, 8, 16 or 24", picsetgo.ErrInvalidEncodeOptions)
	}
	if depth < 16 && width%(16/depth) != 0 {
		return fmt.Errorf("%d-bit TIM width must be a multiple of %d", depth, 16/depth)
	}
	wordWidth := (int64(width)*int64(depth) + 15) / 16
	const vramWidth, vramHeight = 1024, 512
	if wordWidth > vramWidth || height > vramHeight {
		return errors.New("TIM image exceeds PlayStation VRAM (1024 words by 512 rows)")
	}
	clut := image.Pt(0, height)
	if depth < 16 && height == vramHeight {
		// CLUT addresses start on a 16-word boundary.
		clut = image.Pt((int(wordWidth)+15)/16*16, 0)
		if clut.X+(1<<depth) > vramWidth {
			return errors.New("TIM image leaves no room for its palette in PlayStation VRAM")
		}
	}
	rowBytes := int(wordWidth) * 2
	payloadSize := rowBytes * height
	var header [8]byte
	header[0] = 0x10
	binary.LittleEndian.PutUint32(header[4:], flags)
	if err := nativeexport.Write(w, header[:]); err != nil {
		return err
	}
	var indices map[uint16]byte
	if depth < 16 {
		palette, lookup, err := encodePalette(img.Image, 1<<depth)
		if err != nil {
			return err
		}
		indices = lookup
		if err := writeBlockHeader(w, clut, 1<<depth, 1, len(palette)); err != nil {
			return err
		}
		if err := nativeexport.Write(w, palette); err != nil {
			return err
		}
	}
	// Pad the complete block to a 32-bit boundary, independently of its rows.
	padding := payloadSize % 4
	if err := writeBlockHeader(w, image.Point{}, int(wordWidth), height, payloadSize+padding); err != nil {
		return err
	}
	row := make([]byte, rowBytes)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := 0; x < width; x++ {
			c := img.At(b.Min.X+x, y)
			switch depth {
			case 4:
				index := indices[colorWord(c)]
				if x%2 == 0 {
					row[x/2] = index
				} else {
					row[x/2] |= index << 4
				}
			case 8:
				row[x] = indices[colorWord(c)]
			case 16:
				binary.LittleEndian.PutUint16(row[2*x:], colorWord(c))
			case 24:
				rgb := nativeexport.OverWhite(c)
				row[3*x], row[3*x+1], row[3*x+2] = rgb.R, rgb.G, rgb.B
			}
		}
		if err := nativeexport.Write(w, row); err != nil {
			return err
		}
	}
	if padding != 0 {
		return nativeexport.Write(w, []byte{0, 0})
	}
	return nil
}

func writeBlockHeader(w io.Writer, origin image.Point, width, height, size int) error {
	var header [12]byte
	binary.LittleEndian.PutUint32(header[:], uint32(12+size))
	binary.LittleEndian.PutUint16(header[4:], uint16(origin.X))
	binary.LittleEndian.PutUint16(header[6:], uint16(origin.Y))
	binary.LittleEndian.PutUint16(header[8:], uint16(width))
	binary.LittleEndian.PutUint16(header[10:], uint16(height))
	return nativeexport.Write(w, header[:])
}

func colorWord(c color.Color) uint16 {
	v := color.NRGBAModel.Convert(c).(color.NRGBA)
	if v.A < 128 {
		return 0
	}
	word := uint16(v.R>>3) | uint16(v.G>>3)<<5 | uint16(v.B>>3)<<10
	if word == 0 {
		return 0x8000 // Visible black.
	}
	return word
}

// Work in the native RGB555 space so colors with the same on-disk
// representation share an index. Keep transparency out of color reduction.
func encodePalette(img image.Image, limit int) ([]byte, map[uint16]byte, error) {
	indices := make(map[uint16]byte)
	var words []uint16
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			word := colorWord(img.At(x, y))
			if _, seen := indices[word]; !seen {
				indices[word] = 0
				words = append(words, word)
			}
		}
	}
	palette := make([]byte, 2*limit)
	if len(words) <= limit {
		for i, word := range words {
			binary.LittleEndian.PutUint16(palette[2*i:], word)
			indices[word] = byte(i)
		}
		return palette, indices, nil
	}

	start := 0
	if _, transparent := indices[0]; transparent {
		start = 1
	}
	keys := make([]uint32, 0, len(words)-start)
	for _, word := range words {
		if word != 0 {
			keys = append(keys, rasterconvert.Key(timColor(word)))
		}
	}
	colors, err := rasterconvert.MedianCutColors(context.Background(), keys, limit-start)
	if err != nil {
		return nil, nil, err
	}
	opaque := make(color.Palette, len(colors))
	for i, c := range colors {
		word := colorWord(c)
		binary.LittleEndian.PutUint16(palette[2*(i+start):], word)
		opaque[i] = timColor(word)
	}
	for _, word := range words {
		if word != 0 {
			indices[word] = byte(start + opaque.Index(timColor(word)))
		}
	}
	return palette, indices, nil
}
