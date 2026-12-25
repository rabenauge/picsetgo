package gnf

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"
	"math/bits"
	"strings"

	"github.com/rabenauge/picsetgo"
	native "github.com/rabenauge/picsetgo/internal/gnf"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/nativeexport"
	"github.com/rabenauge/picsetgo/internal/texturebc"
	"github.com/rabenauge/picsetgo/internal/texturemip"
)

// Encoder writes one thin-tiled RGBA8 or BC texture.
type Encoder struct{}

// EncodeOptions controls compression, mipmap generation and the transfer function tag.
type EncodeOptions struct {
	// Compression accepts rgba8 (default), bc1, bc2, bc3, bc4, bc5,
	// bc6h, bc6h-sf16 or bc7. BC4 and BC5 store linear UNORM samples.
	Compression string
	Mipmaps     int   // Additional levels after the base image.
	SRGB        *bool // Nil preserves GNF/BNTX or linear KTX2 input, otherwise defaults to sRGB.
}

func init() {
	if err := picsetgo.RegisterEncoder(Encoder{}); err != nil {
		panic(err)
	}
}

func (Encoder) FormatInfo() picsetgo.ExportFormatInfo {
	info := (Decoder{}).FormatInfo()
	info.Description = "PlayStation 4 GNF RGBA8 or BC1–BC7 texture with optional mipmaps"
	return picsetgo.ExportFormatInfo{FormatInfo: info, SupportsTransparency: true, SupportsPartialAlpha: true, MaxBitDepth: 16}
}

// Encode writes the primary image as a single-level texture.
func Encode(w io.Writer, img image.Image) error {
	if v, ok := img.(*picsetgo.Image); ok {
		return picsetgo.Encode(w, v, "gnf", nil)
	}
	return picsetgo.Encode(w, &picsetgo.Image{Image: img}, "gnf", nil)
}

func (Encoder) Encode(w io.Writer, img *picsetgo.Image, options any) error {
	var opts EncodeOptions
	if options != nil {
		o, ok := options.(*EncodeOptions)
		if !ok {
			return fmt.Errorf("%w: expected *gnf.EncodeOptions", picsetgo.ErrInvalidEncodeOptions)
		}
		if o != nil {
			opts = *o
		}
	}
	if nativeexport.NilWriter(w) || img == nil || nativeexport.NilImage(img.Image) {
		return errors.New("GNF export requires a writer and image")
	}
	b := img.Image.Bounds()
	width, height := b.Dx(), b.Dy()
	if width > 16384 || height > 16384 || b.Empty() {
		return fmt.Errorf("invalid GNF bounds %v", b)
	}
	if err := imagelimit.Dimensions(width, height); err != nil {
		return err
	}
	if opts.Mipmaps < 0 || opts.Mipmaps >= bits.Len(uint(max(width, height))) {
		return fmt.Errorf("%w: invalid GNF mipmap count %d", picsetgo.ErrInvalidEncodeOptions, opts.Mipmaps)
	}
	t, selectors, srgb, err := opts.descriptor(img, width, height)
	if err != nil {
		return err
	}
	f := t.Format()
	levels, size, err := layout(t, f)
	if err != nil {
		return err
	}
	h, err := header(t, selectors, size)
	if err != nil {
		return err
	}
	if err := nativeexport.Write(w, h[:]); err != nil {
		return err
	}
	out := bufio.NewWriter(w)
	if f.HDR {
		at := linearRGB(img.Image, srgb)
		for i, s := range levels {
			if i > 0 {
				prev := levels[i-1]
				at = texturemip.ReduceRGB(prev.width, prev.height, at)
			}
			err := writeLevel(out, s, f, func(block []byte, x, y int) {
				var samples [16][3]float32
				for k := range samples {
					samples[k] = at(min(x+k%4, s.width-1), min(y+k/4, s.height-1))
				}
				texturebc.EncodeBC6H(block, &samples, f.Signed)
			})
			if err != nil {
				return err
			}
		}
		return out.Flush()
	}
	src := img.Image
	if t.ID == 38 || t.ID == 39 {
		src = opaqueData{src}
	}
	at := func(x, y int) color.NRGBA { return texturemip.StraightRGBA8(src.At(x, y)) }
	if n, ok := src.(*image.NRGBA); ok {
		at = n.NRGBAAt
	}
	if err := writeRGBA(out, levels[0], f, b.Min, at); err != nil {
		return err
	}
	for i, m := range texturemip.Generate(src, opts.Mipmaps, !srgb) {
		pixel := func(x, y int) color.NRGBA { return texturemip.Pixel(m.RGBA64At(x, y), !srgb) }
		if err := writeRGBA(out, levels[i+1], f, m.Bounds().Min, pixel); err != nil {
			return err
		}
	}
	return out.Flush()
}

func (opts EncodeOptions) descriptor(img *picsetgo.Image, width, height int) (native.Texture, uint32, bool, error) {
	srgb := true
	if img.Format == "gnf" || img.Format == "bntx" {
		if flag, ok := img.Meta["sRGB"].(bool); ok {
			srgb = flag
		}
	} else if img.Format == "ktx2" && img.Meta["linearBT709"] == true {
		srgb = false
	}
	if _, ok := img.Image.(*FloatImage); ok {
		srgb = true
	}
	if opts.SRGB != nil {
		srgb = *opts.SRGB
	}
	pad := opts.Mipmaps > 0
	t := native.Texture{Width: width, Height: height, Levels: opts.Mipmaps + 1, Faces: 1, TileMode: native.Thin1D, Pad: pad}
	selectors := uint32(0xfac) // RGBA
	compression := strings.ToLower(strings.TrimSpace(opts.Compression))
	switch compression {
	case "", "rgba8":
		t.ID = 10
	case "bc1":
		t.ID = 35
	case "bc2":
		t.ID = 36
	case "bc3":
		t.ID = 37
	case "bc4":
		t.ID, selectors = 38, 0x204 // R001
	case "bc5":
		t.ID, selectors = 39, 0x22c // RG01
	case "bc6h", "bc6h-uf16", "bc6h-sf16":
		t.ID, selectors = 40, 0x3ac // RGB1
		t.Channels[3] = 1
		if compression == "bc6h-sf16" {
			t.Number = 1
		}
	case "bc7":
		t.ID = 41
	default:
		return t, 0, false, fmt.Errorf("%w: unknown GNF compression %q", picsetgo.ErrInvalidEncodeOptions, opts.Compression)
	}
	if t.ID == 38 || t.ID == 39 {
		if opts.SRGB != nil && *opts.SRGB {
			return t, 0, false, fmt.Errorf("%w: BC4 and BC5 require linear data", picsetgo.ErrInvalidEncodeOptions)
		}
		srgb = false
	}
	if srgb && t.ID != 40 {
		t.Number = 9
	}
	tile := 8 * t.Format().Block
	t.Pitch = (padded(width, pad) + tile - 1) &^ (tile - 1)
	return t, selectors, srgb, nil
}

func header(t native.Texture, selectors uint32, size int64) ([256]byte, error) {
	var h [256]byte
	if size+int64(len(h)) > imagelimit.MaxBytes {
		return h, errors.New("GNF output exceeds size limit")
	}
	copy(h[:], "GNF ")
	put := binary.LittleEndian.PutUint32
	put(h[4:], uint32(len(h)-8))
	h[8], h[9], h[10] = 2, 1, 8
	put(h[12:], uint32(size)+uint32(len(h)))
	put(h[20:], 8|t.ID<<20|t.Number<<26)
	put(h[24:], uint32(t.Width-1)|uint32(t.Height-1)<<14|7<<28)
	// Channel selectors, memory type bit and 2D resource type.
	flags := uint32(0x94000000) | selectors | t.TileMode<<20 | uint32(t.Levels-1)<<16
	if t.Pad {
		flags |= 1 << 25
	}
	put(h[28:], flags)
	put(h[32:], uint32(t.Pitch-1)<<13)
	put(h[44:], uint32(size))
	return h, nil
}

// Data channels are independent of alpha, including when generating mips.
type opaqueData struct{ image.Image }

func (src opaqueData) At(x, y int) color.Color {
	c := texturemip.StraightRGBA8(src.Image.At(x, y))
	c.A = 255
	return c
}

func linearRGB(src image.Image, srgb bool) func(int, int) [3]float32 {
	o := src.Bounds().Min
	if hdr, ok := src.(interface {
		PremultipliedRGBAFloat32At(int, int) (float32, float32, float32, float32)
	}); ok {
		return func(x, y int) [3]float32 {
			r, g, b, a := hdr.PremultipliedRGBAFloat32At(x+o.X, y+o.Y)
			if !(a > 0) {
				return [3]float32{}
			}
			return [3]float32{r / a, g / a, b / a}
		}
	}
	channel := func(v uint16) float32 {
		if !srgb {
			return float32(v) / 65535
		}
		if v%257 == 0 {
			return float32(texturemip.Linear16(byte(v>>8))) / 65535
		}
		return float32(texturemip.Linear(float64(v) / 65535))
	}
	return func(x, y int) [3]float32 {
		pixel := src.At(x+o.X, y+o.Y)
		if c, ok := pixel.(color.NRGBA); ok {
			return [3]float32{channel(uint16(c.R) * 257), channel(uint16(c.G) * 257), channel(uint16(c.B) * 257)}
		}
		c := color.NRGBA64Model.Convert(pixel).(color.NRGBA64)
		return [3]float32{channel(c.R), channel(c.G), channel(c.B)}
	}
}

func writeRGBA(w io.Writer, s surface, f native.Format, o image.Point, at func(int, int) color.NRGBA) error {
	return writeLevel(w, s, f, func(dst []byte, x, y int) {
		if f.Block == 1 {
			p := at(o.X+x, o.Y+y)
			dst[0], dst[1], dst[2], dst[3] = p.R, p.G, p.B, p.A
			return
		}
		var samples [16][4]byte
		for i := range samples {
			p := at(o.X+min(x+i%4, s.width-1), o.Y+min(y+i/4, s.height-1))
			samples[i] = [4]byte{p.R, p.G, p.B, p.A}
		}
		texturebc.EncodeRGBA(dst, f.BC, &samples)
	})
}

// A tile contains 64 elements, each a pixel or a 4x4 compressed block.
// Edge blocks replicate their last valid texel. Unused elements stay zero.
func writeLevel(w io.Writer, s surface, f native.Format, encode func([]byte, int, int)) error {
	tile := make([]byte, 64*f.Bytes)
	for y := 0; y < s.rows; y += 8 {
		for x := 0; x < s.pitch; x += 8 {
			clear(tile)
			for j := 0; j < 8 && (y+j)*f.Block < s.height; j++ {
				for i := 0; i < 8 && (x+i)*f.Block < s.width; i++ {
					k := f.Bytes * morton(i, j)
					encode(tile[k:k+f.Bytes], (x+i)*f.Block, (y+j)*f.Block)
				}
			}
			if err := nativeexport.Write(w, tile); err != nil {
				return err
			}
		}
	}
	return nil
}
