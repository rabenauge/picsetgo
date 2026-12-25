// Package textureexport shares mipmap filtering and BC compression between
// texture containers. Each container supplies its own element traversal.
package textureexport

import (
	"fmt"
	"image"
	"image/color"
	"io"
	"math/bits"
	"strings"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/nativeexport"
	"github.com/rabenauge/picsetgo/internal/texturebc"
	"github.com/rabenauge/picsetgo/internal/texturemip"
)

// Options configures single-texture export.
type Options struct {
	Compression string
	Mipmaps     int
	SRGB        *bool
}

type Source struct {
	Width, Height, Levels int
	Compression           string
	Block, Bytes          int
	SRGB                  bool // Output tag. BC6H always stores linear samples.
	img                   image.Image
	inputSRGB             bool
	kernel                string
}

// Prepare validates options and resolves the source transfer function before
// any header or pixel bytes are written.
func (opts Options) Prepare(name string, w io.Writer, img *picsetgo.Image) (Source, error) {
	if nativeexport.NilWriter(w) || img == nil || nativeexport.NilImage(img.Image) {
		return Source{}, fmt.Errorf("%s export requires a writer and image", name)
	}
	b := img.Image.Bounds()
	width, height := b.Dx(), b.Dy()
	if width > 16384 || height > 16384 || b.Empty() {
		return Source{}, fmt.Errorf("invalid %s bounds %v", name, b)
	}
	if err := imagelimit.Dimensions(width, height); err != nil {
		return Source{}, err
	}
	if opts.Mipmaps < 0 || opts.Mipmaps >= bits.Len(uint(max(width, height))) {
		return Source{}, fmt.Errorf("%w: invalid %s mipmap count %d", picsetgo.ErrInvalidEncodeOptions, name, opts.Mipmaps)
	}
	srgb := true
	if img.Format == "dds" || img.Format == "gnf" || img.Format == "bntx" {
		if flag, ok := img.Meta["sRGB"].(bool); ok {
			srgb = flag
		}
	} else if img.Format == "ktx2" && img.Meta["linearBT709"] == true {
		srgb = false
	}
	if _, ok := img.Image.(floatSource); ok {
		srgb = true
	}
	if opts.SRGB != nil {
		srgb = *opts.SRGB
	}

	src := Source{Width: width, Height: height, Levels: opts.Mipmaps + 1, img: img.Image,
		Compression: strings.ToLower(strings.TrimSpace(opts.Compression)), Block: 4, Bytes: 16, inputSRGB: srgb, SRGB: srgb}
	switch src.Compression {
	case "", "rgba8":
		src.Compression, src.Block, src.Bytes = "rgba8", 1, 4
	case "bc1":
		src.kernel, src.Bytes = "DXT1", 8
	case "bc2":
		src.kernel = "DXT3"
	case "bc3":
		src.kernel = "DXT5"
	case "bc4", "bc5":
		if opts.SRGB != nil && *opts.SRGB {
			return Source{}, fmt.Errorf("%w: BC4 and BC5 require linear data", picsetgo.ErrInvalidEncodeOptions)
		}
		src.SRGB, src.inputSRGB = false, false
		src.img = opaqueData{img.Image}
		src.kernel = "BC5_UNORM"
		if src.Compression == "bc4" {
			src.kernel, src.Bytes = "BC4_UNORM", 8
		}
	case "bc6h", "bc6h-uf16", "bc6h-sf16":
		if src.Compression == "bc6h-uf16" {
			src.Compression = "bc6h"
		}
		src.SRGB = false
	case "bc7":
		src.kernel = "BC7"
	default:
		return Source{}, fmt.Errorf("%w: unknown %s compression %q", picsetgo.ErrInvalidEncodeOptions, name, opts.Compression)
	}
	return src, nil
}

// Element fills a pixel or BC block at the supplied zero-based pixel origin.
type Element func(dst []byte, x, y int)

// WriteLevels calls write synchronously in descending size order. The
// callback can request elements in linear or tiled order.
func (src Source) WriteLevels(write func(level int, encode Element) error) error {
	if src.Compression == "bc6h" || src.Compression == "bc6h-sf16" {
		at := linearRGB(src.img, src.inputSRGB)
		w, h := src.Width, src.Height
		for i := range src.Levels {
			if i > 0 {
				at = texturemip.ReduceRGB(w, h, at)
				w, h = max(1, w/2), max(1, h/2)
			}
			err := write(i, func(block []byte, x, y int) {
				var samples [16][3]float32
				for k := range samples {
					samples[k] = at(min(x+k%4, w-1), min(y+k/4, h-1))
				}
				texturebc.EncodeBC6H(block, &samples, src.Compression == "bc6h-sf16")
			})
			if err != nil {
				return err
			}
		}
		return nil
	}
	at := func(x, y int) color.NRGBA { return texturemip.StraightRGBA8(src.img.At(x, y)) }
	if n, ok := src.img.(*image.NRGBA); ok {
		at = n.NRGBAAt
	}
	if err := write(0, src.rgba(src.img.Bounds(), at)); err != nil {
		return err
	}
	for i, m := range texturemip.Generate(src.img, src.Levels-1, !src.SRGB) {
		pixel := func(x, y int) color.NRGBA { return texturemip.Pixel(m.RGBA64At(x, y), !src.SRGB) }
		if err := write(i+1, src.rgba(m.Bounds(), pixel)); err != nil {
			return err
		}
	}
	return nil
}

type floatSource interface {
	PremultipliedRGBAFloat32At(int, int) (float32, float32, float32, float32)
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
	if hdr, ok := src.(floatSource); ok {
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

func (src Source) rgba(bounds image.Rectangle, at func(int, int) color.NRGBA) Element {
	o := bounds.Min
	return func(dst []byte, x, y int) {
		if src.Block == 1 {
			p := at(o.X+x, o.Y+y)
			dst[0], dst[1], dst[2], dst[3] = p.R, p.G, p.B, p.A
			return
		}
		var samples [16][4]byte
		for i := range samples {
			p := at(o.X+min(x+i%4, bounds.Dx()-1), o.Y+min(y+i/4, bounds.Dy()-1))
			samples[i] = [4]byte{p.R, p.G, p.B, p.A}
		}
		texturebc.EncodeRGBA(dst, src.kernel, &samples)
	}
}
