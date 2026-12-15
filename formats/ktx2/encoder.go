package ktx2

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"
	"math"
	"math/bits"
	"reflect"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/nativeexport"
	"github.com/rabenauge/picsetgo/internal/pvrtc"
)

// Encoder writes a 2D RGBA8 or PVRTC2 sRGB texture with straight alpha.
type Encoder struct{}

// EncodeOptions controls the number of additional mip levels generated for
// the texture. Zero writes only the base level.
type EncodeOptions struct {
	Mipmaps int
	// PVRTC2BPP selects lossy PVRTC2 at 2 or 4 bits per pixel. Zero writes RGBA8.
	PVRTC2BPP int
}

func init() {
	if err := picsetgo.RegisterEncoder(Encoder{}); err != nil {
		panic(err)
	}
}

func (Encoder) FormatInfo() picsetgo.ExportFormatInfo {
	info := (Decoder{}).FormatInfo()
	info.Description = "Khronos KTX 2.0 RGBA8 or PVRTC2 textures with optional mipmaps"
	return picsetgo.ExportFormatInfo{
		FormatInfo:           info,
		SupportsTransparency: true,
		SupportsPartialAlpha: true,
		MaxBitDepth:          8,
	}
}

// Encode writes a single-level KTX2 texture and leaves w open.
func Encode(w io.Writer, img image.Image) error {
	if decoded, ok := img.(*picsetgo.Image); ok {
		return picsetgo.Encode(w, decoded, "ktx2", nil)
	}
	return picsetgo.Encode(w, &picsetgo.Image{Image: img}, "ktx2", nil)
}

func (Encoder) Encode(w io.Writer, img *picsetgo.Image, options any) error {
	var mipmaps, bitrate int
	switch opts := options.(type) {
	case nil:
	case *EncodeOptions:
		if opts != nil {
			mipmaps, bitrate = opts.Mipmaps, opts.PVRTC2BPP
		}
	default:
		return fmt.Errorf("%w: expected *ktx2.EncodeOptions", picsetgo.ErrInvalidEncodeOptions)
	}
	if nativeexport.NilWriter(w) || img == nil || nilTextureImage(img.Image) {
		return errors.New("KTX2 export requires a writer and image")
	}
	bounds := img.Image.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	if bounds.Empty() {
		return fmt.Errorf("invalid image bounds %v", bounds)
	}
	if err := imagelimit.Dimensions(width, height); err != nil {
		return err
	}
	maxMipmaps := bits.Len(uint(max(width, height))) - 1
	if mipmaps < 0 || mipmaps > maxMipmaps {
		return fmt.Errorf("%w: KTX2 mipmap count must be 0–%d for %d×%d pixels", picsetgo.ErrInvalidEncodeOptions, maxMipmaps, width, height)
	}

	vk := uint32(43) // R8G8B8A8_SRGB
	switch bitrate {
	case 0:
	case 2:
		vk = 1000054006
	case 4:
		vk = 1000054007
	default:
		return fmt.Errorf("%w: PVRTC2 bitrate must be 2 or 4 (0 selects RGBA8)", picsetgo.ErrInvalidEncodeOptions)
	}
	f, _ := vulkanFormat(vk)
	header, err := makeEncodeHeader(width, height, mipmaps+1, vk)
	if err != nil {
		return err
	}
	if err := nativeexport.Write(w, header); err != nil {
		return err
	}
	linear := img.Format == "ktx2" && img.Meta["linearBT709"] == true
	if mipmaps > 0 {
		levels := generateMipmaps(img.Image, bounds, mipmaps, linear)
		// The level index starts with the base level, and the image data
		// starts with the smallest mip level.
		for i := len(levels) - 1; i >= 0; i-- {
			level := levels[i]
			err := writeLevel(w, f.pvFormat, level.Bounds(), func(x, y int) color.NRGBA {
				return srgbMipPixel(level.RGBA64At(x, y))
			})
			if err != nil {
				return err
			}
		}
	}
	return writeBaseLevel(w, f.pvFormat, img.Image, bounds, linear)
}

func nilTextureImage(img image.Image) bool {
	if img == nil {
		return true
	}
	value := reflect.ValueOf(img)
	switch value.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		return value.IsNil()
	}
	return false
}

func makeEncodeHeader(width, height, levelCount int, vk uint32) ([]byte, error) {
	const (
		orientation     = "KTXorientation\x00rd\x00"
		orientationSize = (4 + len(orientation) + 3) &^ 3
		writer          = "KTXwriter\x00picsetgo\x00"
		writerSize      = (4 + len(writer) + 3) &^ 3
	)
	f, _ := vulkanFormat(vk)
	kvdSize := orientationSize
	dfdSize := uint32(92)
	if f.pvFormat != 0 {
		dfdSize = 44
		kvdSize += writerSize
	}
	dfdOffset := ktxHeaderSize + levelIndexSize*levelCount
	kvdOffset := dfdOffset + int(dfdSize)
	firstLevelOffset := (kvdOffset + kvdSize + f.bytes - 1) &^ (f.bytes - 1)
	header := make([]byte, firstLevelOffset)
	copy(header, Magic)
	put32, put64 := binary.LittleEndian.PutUint32, binary.LittleEndian.PutUint64
	put32(header[12:], vk)
	put32(header[16:], 1) // typeSize
	put32(header[20:], uint32(width))
	put32(header[24:], uint32(height))
	put32(header[36:], 1) // faceCount
	put32(header[40:], uint32(levelCount))
	put32(header[48:], uint32(dfdOffset))
	put32(header[52:], dfdSize)
	put32(header[56:], uint32(kvdOffset))
	put32(header[60:], uint32(kvdSize))

	offset := firstLevelOffset
	for i := levelCount - 1; i >= 0; i-- {
		cols, rows := max(1, width>>i), max(1, height>>i)
		if f.pvFormat != 0 {
			cols, rows = f.pvFormat.WordGrid(cols, rows)
		}
		length := cols * rows * f.bytes
		index := header[ktxHeaderSize+i*levelIndexSize:]
		put64(index, uint64(offset))
		put64(index[8:], uint64(length))
		put64(index[16:], uint64(length))
		var err error
		offset, err = imagelimit.Add(offset, length)
		if err != nil {
			return nil, err
		}
	}

	dfd := header[dfdOffset:kvdOffset]
	put32(dfd, dfdSize)
	put32(dfd[8:], (dfdSize-4)<<16|2)   // Basic Format Descriptor block size and version.
	dfd[12], dfd[13], dfd[14] = 1, 1, 2 // RGBSDA, BT.709 primaries, sRGB transfer.
	dfd[20] = byte(f.bytes)
	if f.pvFormat != 0 {
		dfd[12] = 165 // KHR_DF_MODEL_PVRTC2, one 64-bit color sample.
		dfd[16], dfd[17] = byte(f.pvFormat.WordWidth()-1), 3
		dfd[30] = 63
		put32(dfd[40:], 0xffffffff)
	} else {
		for i, channel := range [...]byte{0, 1, 2, 0x1f} { // Alpha includes the linear qualifier.
			sample := dfd[28+i*16:]
			sample[0], sample[2], sample[3] = byte(i*8), 7, channel // Bit offset, length minus one, and channel.
			put32(sample[12:], 255)
		}
	}
	put32(header[kvdOffset:], uint32(len(orientation)))
	copy(header[kvdOffset+4:], orientation)
	if f.pvFormat != 0 {
		entry := header[kvdOffset+orientationSize:]
		put32(entry, uint32(len(writer)))
		copy(entry[4:], writer)
	}
	return header, nil
}

func writeBaseLevel(w io.Writer, format pvrtc.Format, img image.Image, bounds image.Rectangle, linear bool) error {
	if linear {
		return writeLevel(w, format, bounds, func(x, y int) color.NRGBA {
			p := straightRGBA8(img.At(x, y))
			p.R = linear16ToSRGB[uint16(p.R)*257]
			p.G = linear16ToSRGB[uint16(p.G)*257]
			p.B = linear16ToSRGB[uint16(p.B)*257]
			return p
		})
	}
	if src, ok := img.(*image.NRGBA); ok {
		if format != 0 {
			return writeLevel(w, format, bounds, src.NRGBAAt)
		}
		rowBytes := bounds.Dx() * 4
		if src.Stride == rowBytes {
			return nativeexport.Write(w, src.Pix[:rowBytes*bounds.Dy()])
		}
		for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
			i := src.PixOffset(bounds.Min.X, y)
			if err := nativeexport.Write(w, src.Pix[i:i+rowBytes]); err != nil {
				return err
			}
		}
		return nil
	}
	return writeLevel(w, format, bounds, func(x, y int) color.NRGBA {
		return straightRGBA8(img.At(x, y))
	})
}

func writeLevel(w io.Writer, format pvrtc.Format, bounds image.Rectangle, at func(x, y int) color.NRGBA) error {
	if format != 0 {
		width := format.WordWidth()
		output := bufio.NewWriter(w)
		var pixels [32][4]byte
		for y := 0; y < bounds.Dy(); y += 4 {
			for x := 0; x < bounds.Dx(); x += width {
				for dy := range 4 {
					for dx := range width {
						p := at(bounds.Min.X+min(x+dx, bounds.Dx()-1), bounds.Min.Y+min(y+dy, bounds.Dy()-1))
						pixels[dy*width+dx] = [4]byte{p.R, p.G, p.B, p.A}
					}
				}
				word := pvrtc.EncodeV2Word(pixels[:4*width])
				if _, err := output.Write(word[:]); err != nil {
					return err
				}
			}
		}
		return output.Flush()
	}
	var buf [4096]byte
	used := 0
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			pixel := at(x, y)
			buf[used], buf[used+1], buf[used+2], buf[used+3] = pixel.R, pixel.G, pixel.B, pixel.A
			used += 4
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

func straightRGBA8(c color.Color) color.NRGBA {
	switch pixel := c.(type) {
	case *color.NRGBA:
		return *pixel
	case *color.NRGBA64:
		return straightRGBA8(*pixel)
	case color.NRGBA64:
		return color.NRGBA{R: uint8(pixel.R >> 8), G: uint8(pixel.G >> 8), B: uint8(pixel.B >> 8), A: uint8(pixel.A >> 8)}
	default:
		return color.NRGBAModel.Convert(c).(color.NRGBA)
	}
}

func generateMipmaps(img image.Image, bounds image.Rectangle, count int, linear bool) []*image.RGBA64 {
	levels := make([]*image.RGBA64, count)
	var src image.RGBA64Image = linearMipSource{img, linear}
	width, height := bounds.Dx(), bounds.Dy()
	for i := range levels {
		width, height = max(1, width/2), max(1, height/2)
		level := image.NewRGBA64(image.Rect(0, 0, width, height))
		averageMip(level, src)
		levels[i] = level
		src = level
	}
	return levels
}

// Each destination texel covers a rectangle of equal area in the source.
// For an odd dimension 2n+1, pixel i covers [2i+i/n, 2i+2+(i+1)/n).
// Multiply the three overlap lengths by n to use exact integer weights.
func mipWeights(size, i int) []uint64 {
	if size == 1 {
		return []uint64{1}
	}
	if size%2 == 0 {
		return []uint64{1, 1}
	}
	n := size / 2
	return []uint64{uint64(n - i), uint64(n), uint64(i + 1)}
}

func averageMip(dst *image.RGBA64, src image.RGBA64Image) {
	bounds := src.Bounds()
	for y := range dst.Rect.Dy() {
		vertical := mipWeights(bounds.Dy(), y)
		for x := range dst.Rect.Dx() {
			var r, g, b, a, area uint64
			for dx, wx := range mipWeights(bounds.Dx(), x) {
				for dy, wy := range vertical {
					weight := wx * wy
					p := src.RGBA64At(bounds.Min.X+2*x+dx, bounds.Min.Y+2*y+dy)
					r += uint64(p.R) * weight
					g += uint64(p.G) * weight
					b += uint64(p.B) * weight
					a += uint64(p.A) * weight
					area += weight
				}
			}
			mean := func(sum uint64) uint16 { return uint16((sum + area/2) / area) }
			dst.SetRGBA64(x, y, color.RGBA64{R: mean(r), G: mean(g), B: mean(b), A: mean(a)})
		}
	}
}

// Filter in linear light with premultiplied alpha to avoid color bleeding
// from transparent pixels. The file itself stores straight sRGB.
type linearMipSource struct {
	image.Image
	linear bool
}

func (src linearMipSource) ColorModel() color.Model { return color.RGBA64Model }
func (src linearMipSource) At(x, y int) color.Color { return src.RGBA64At(x, y) }

func (src linearMipSource) RGBA64At(x, y int) color.RGBA64 {
	pixel := straightRGBA8(src.Image.At(x, y))
	alpha := uint32(pixel.A)
	premultiply := func(channel uint8) uint16 {
		value := srgbToLinear16[channel]
		if src.linear {
			value = uint16(channel) * 257
		}
		return uint16((uint32(value)*alpha + 127) / 255)
	}
	return color.RGBA64{
		R: premultiply(pixel.R), G: premultiply(pixel.G), B: premultiply(pixel.B),
		A: uint16(alpha * 257),
	}
}

func srgbMipPixel(pixel color.RGBA64) color.NRGBA {
	alpha := uint32(pixel.A)
	if alpha == 0 {
		return color.NRGBA{}
	}
	unpremultiply := func(channel uint16) uint8 {
		return linear16ToSRGB[(uint32(channel)*65535+alpha/2)/alpha]
	}
	return color.NRGBA{
		R: unpremultiply(pixel.R), G: unpremultiply(pixel.G), B: unpremultiply(pixel.B),
		A: uint8((alpha + 128) / 257),
	}
}

var srgbToLinear16, linear16ToSRGB = func() ([256]uint16, [65536]uint8) {
	linear := func(srgb float64) float64 {
		if srgb <= 0.04045 {
			return srgb / 12.92
		}
		return math.Pow((srgb+0.055)/1.055, 2.4)
	}
	var forward [256]uint16
	var backward [65536]uint8
	var lower int
	for i := range forward {
		forward[i] = uint16(math.Round(linear(float64(i)/255) * 65535))
		upper := len(backward)
		if i < 255 {
			// The encoded midpoint is where rounding selects the next byte.
			upper = int(math.Ceil(linear((float64(i)+0.5)/255) * 65535))
		}
		for j := lower; j < upper; j++ {
			backward[j] = uint8(i)
		}
		lower = upper
	}
	return forward, backward
}()
