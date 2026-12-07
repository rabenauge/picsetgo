package openexr

import (
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"io"
	"math"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/nativeexport"
	"github.com/mrjoshuak/go-openexr/compression"
)

const zipScanlines = 16

type encoder struct{}

func init() {
	if err := picsetgo.RegisterEncoder(encoder{}); err != nil {
		panic(err)
	}
}

func (encoder) FormatInfo() picsetgo.ExportFormatInfo {
	return picsetgo.ExportFormatInfo{
		FormatInfo:           (Decoder{}).FormatInfo(),
		SupportsTransparency: true,
		SupportsPartialAlpha: true,
		MaxBitDepth:          32,
	}
}

// Encode writes single-part FLOAT scanlines with lossless ZIP compression.
// OpenEXR planes and native linear HDR samples retain their range. Other images are
// interpreted as sRGB and written as premultiplied linear RGBA.
func (encoder) Encode(w io.Writer, img *picsetgo.Image, options any) error {
	if options != nil {
		return fmt.Errorf("%w: OpenEXR uses FLOAT scanlines with ZIP compression", picsetgo.ErrInvalidEncodeOptions)
	}
	bounds := img.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	if bounds.Empty() || width > 65536 || height > 65536 {
		return fmt.Errorf("invalid OpenEXR dimensions %dx%d", width, height)
	}
	pixels, err := imagelimit.PixelCount(width, height)
	if err != nil {
		return err
	}

	names := []string{"A", "B", "G", "R"}
	var planes [][]float32
	dataWindow := box2i{Max: point{int32(width - 1), int32(height - 1)}}
	displayWindow := dataWindow
	if native, ok := img.Image.(*FloatImage); ok {
		planes = [][]float32{native.A, native.B, native.G, native.R}
		if native.A == nil {
			names, planes = names[1:], planes[1:]
		}
		for i, plane := range planes {
			if len(plane) < pixels {
				return fmt.Errorf("OpenEXR %s plane has %d samples, need at least %d", names[i], len(plane), pixels)
			}
		}
		// The decoder represents a selected luminance channel by aliasing R/G/B.
		if &native.R[0] == &native.G[0] && &native.R[0] == &native.B[0] {
			names, planes = []string{"A", "Y"}, [][]float32{native.A, native.R}
			if native.A == nil {
				names, planes = names[1:], planes[1:]
			}
		}
		// The decoder normalizes Bounds and records the original windows in Meta.
		if window, ok := exportWindow(img.Meta["dataWindow"]); ok {
			if w, h, _ := windowSize(window); w == width && h == height {
				dataWindow, displayWindow = window, window
				if window, ok := exportWindow(img.Meta["displayWindow"]); ok {
					displayWindow = window
				}
			}
		}
	}
	// Match the decoder's budget for FLOAT planes plus unpacked source channels.
	if _, err := imagelimit.Bytes(pixels, 16+4*len(names)); err != nil {
		return err
	}

	var out scanlineBuffer
	file, err := newScanlineWriter(&out, names, dataWindow, displayWindow)
	if err != nil {
		return err
	}
	rowBytes := width * len(names) * 4
	block := make([]byte, rowBytes*min(zipScanlines, height))
	scratch := make([]byte, len(block))
	sampleABGR := func(x, y int) [4]float32 { return linearABGR(img.Image.At(x, y)) }
	if hdr, ok := img.Image.(interface {
		PremultipliedRGBAFloat32At(x, y int) (r, g, b, a float32)
	}); ok {
		sampleABGR = func(x, y int) [4]float32 {
			r, g, b, a := hdr.PremultipliedRGBAFloat32At(x, y)
			return [4]float32{a, b, g, r}
		}
	}
	for start := 0; start < height; start += zipScanlines {
		rows := min(zipScanlines, height-start)
		raw := block[:rowBytes*rows]
		if planes != nil {
			packNativeRows(raw, planes, width, start, rows)
		} else {
			packImageRows(raw, sampleABGR, bounds, start, rows)
		}
		compressed, err := compressScanlines(raw, scratch[:len(raw)])
		if err != nil {
			return err
		}
		if err := file.WriteChunk(dataWindow.Min.Y+int32(start), compressed); err != nil {
			return err
		}
	}
	if err := file.Close(); err != nil {
		return err
	}
	return nativeexport.Write(w, out.data)
}

func exportWindow(value any) (box2i, bool) {
	b, ok := value.([]int32)
	if !ok || len(b) != 4 {
		return box2i{}, false
	}
	w := box2i{Min: point{b[0], b[1]}, Max: point{b[2], b[3]}}
	_, _, err := windowSize(w)
	return w, err == nil
}

func packNativeRows(dst []byte, planes [][]float32, width, start, rows int) {
	for row := start; row < start+rows; row++ {
		for _, plane := range planes {
			for _, sample := range plane[row*width : (row+1)*width] {
				binary.LittleEndian.PutUint32(dst, math.Float32bits(sample))
				dst = dst[4:]
			}
		}
	}
}

func packImageRows(dst []byte, sampleABGR func(x, y int) [4]float32, bounds image.Rectangle, start, rows int) {
	width := bounds.Dx()
	for row := 0; row < rows; row++ {
		for col := 0; col < width; col++ {
			samples := sampleABGR(bounds.Min.X+col, bounds.Min.Y+start+row)
			for ch, sample := range samples {
				binary.LittleEndian.PutUint32(dst[(ch*width+col)*4:], math.Float32bits(sample))
			}
		}
		dst = dst[width*16:]
	}
}

func linearABGR(c color.Color) [4]float32 {
	var r, g, b, a float64
	switch c := c.(type) {
	case color.NRGBA:
		r, g, b, a = float64(c.R)/255, float64(c.G)/255, float64(c.B)/255, float64(c.A)/255
	case color.NRGBA64:
		r, g, b, a = float64(c.R)/65535, float64(c.G)/65535, float64(c.B)/65535, float64(c.A)/65535
	case *color.NRGBA:
		return linearABGR(*c)
	case *color.NRGBA64:
		return linearABGR(*c)
	default:
		pr, pg, pb, pa := c.RGBA()
		if pa == 0 {
			return [4]float32{}
		}
		// Recover straight sRGB before applying the transfer curve.
		alpha := float64(pa)
		r, g, b, a = float64(pr)/alpha, float64(pg)/alpha, float64(pb)/alpha, alpha/65535
	}
	if a == 0 {
		return [4]float32{}
	}
	return [4]float32{float32(a), float32(a * linearSRGB(b)), float32(a * linearSRGB(g)), float32(a * linearSRGB(r))}
}

func linearSRGB(v float64) float64 {
	if v <= 0.04045 {
		return v / 12.92
	}
	return math.Pow((min(v, 1)+0.055)/1.055, 2.4)
}

func compressScanlines(raw, scratch []byte) ([]byte, error) {
	// ZIP separates even from odd bytes and applies a byte predictor before zlib.
	half := len(raw) / 2
	for i := range half {
		scratch[i], scratch[half+i] = raw[2*i], raw[2*i+1]
	}
	prev := scratch[0]
	for i := 1; i < len(scratch); i++ {
		v := scratch[i]
		scratch[i] = v - prev + 128
		prev = v
	}
	packed, err := compression.ZIPCompress(scratch)
	if len(packed) >= len(raw) {
		packed = raw // OpenEXR stores uncompressed bytes when ZIP saves no space.
	}
	return packed, err
}

type scanlineWriter interface {
	WriteChunk(y int32, data []byte) error
	Close() error
}

// scanlineBuffer lets the writer backfill offsets even when the caller's
// io.Writer cannot seek. The encoder needs only seeks within written data.
type scanlineBuffer struct {
	data []byte
	pos  int
}

func (b *scanlineBuffer) Write(p []byte) (int, error) {
	end, err := imagelimit.Add(b.pos, len(p))
	if err != nil {
		return 0, err
	}
	n := copy(b.data[b.pos:], p)
	b.data = append(b.data, p[n:]...)
	b.pos = end
	return len(p), nil
}

func (b *scanlineBuffer) Seek(offset int64, whence int) (int64, error) {
	var base int64
	switch whence {
	case io.SeekStart:
	case io.SeekCurrent:
		base = int64(b.pos)
	case io.SeekEnd:
		base = int64(len(b.data))
	default:
		return 0, fmt.Errorf("invalid OpenEXR buffer seek origin %d", whence)
	}
	if offset < -base || offset > int64(len(b.data))-base {
		return 0, fmt.Errorf("OpenEXR buffer seek out of bounds")
	}
	b.pos = int(base + offset)
	return int64(b.pos), nil
}
