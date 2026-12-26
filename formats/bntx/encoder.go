package bntx

import (
	"bufio"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"
	"math/bits"
	"strings"
	"unicode/utf8"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/nativeexport"
	"github.com/rabenauge/picsetgo/internal/tegra"
	"github.com/rabenauge/picsetgo/internal/texturemip"
)

// Encoder writes a single block-linear RGBA8 texture with straight alpha.
type Encoder struct{}

// EncodeOptions controls the texture descriptor and additional mip levels.
type EncodeOptions struct {
	// Name defaults to the input BNTX texture's name or "texture".
	Name string
	// Mipmaps is the number of additional levels after the base image.
	Mipmaps int
	// SRGB declares the transfer function of the input bytes. Nil preserves
	// a BNTX declaration or linear KTX2 input. Other images and BC6H
	// tone-mapped previews default to sRGB.
	SRGB *bool
}

func init() {
	if err := picsetgo.RegisterEncoder(Encoder{}); err != nil {
		panic(err)
	}
}

func (Encoder) FormatInfo() picsetgo.ExportFormatInfo {
	info := (Decoder{}).FormatInfo()
	info.Description = "Nintendo Switch BNTX RGBA8 texture with optional mipmaps"
	return picsetgo.ExportFormatInfo{
		FormatInfo: info, SupportsTransparency: true,
		SupportsPartialAlpha: true, MaxBitDepth: 8,
	}
}

// Encode writes the primary image as a single-level texture, leaving w open.
func Encode(w io.Writer, img image.Image) error {
	if v, ok := img.(*picsetgo.Image); ok {
		return picsetgo.Encode(w, v, "bntx", nil)
	}
	return picsetgo.Encode(w, &picsetgo.Image{Image: img}, "bntx", nil)
}

func (Encoder) Encode(w io.Writer, img *picsetgo.Image, options any) error {
	var opts EncodeOptions
	switch o := options.(type) {
	case nil:
	case *EncodeOptions:
		if o != nil {
			opts = *o
		}
	default:
		return fmt.Errorf("%w: expected *bntx.EncodeOptions", picsetgo.ErrInvalidEncodeOptions)
	}
	if nativeexport.NilWriter(w) || img == nil || nativeexport.NilImage(img.Image) {
		return errors.New("BNTX export requires a writer and image")
	}
	bounds := img.Image.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	if bounds.Empty() || width > 16384 || height > 16384 {
		return fmt.Errorf("invalid BNTX texture bounds %v", bounds)
	}
	if err := imagelimit.Dimensions(width, height); err != nil {
		return err
	}
	if maxMips := bits.Len(uint(max(width, height))) - 1; opts.Mipmaps < 0 || opts.Mipmaps > maxMips {
		return fmt.Errorf("%w: BNTX mipmap count must be 0–%d for %d×%d pixels", picsetgo.ErrInvalidEncodeOptions, maxMips, width, height)
	}
	srgb := true
	if img.Format == "bntx" {
		if opts.Name == "" {
			opts.Name, _ = img.Meta["textureName"].(string)
		}
		if v, ok := img.Meta["sRGB"].(bool); ok {
			srgb = v
		}
	} else if img.Format == "ktx2" && img.Meta["linearBT709"] == true {
		srgb = false
	}
	// The image.Image view of a BC6H texture is already tone-mapped to sRGB.
	if _, ok := img.Image.(*FloatImage); ok {
		srgb = true
	}
	if opts.SRGB != nil {
		srgb = *opts.SRGB
	}
	if opts.Name == "" {
		opts.Name = "texture"
	}
	if len(opts.Name) > 4096 || !utf8.ValidString(opts.Name) || strings.ContainsRune(opts.Name, 0) {
		return fmt.Errorf("%w: BNTX name must be valid UTF-8 without NUL and at most 4096 bytes", picsetgo.ErrInvalidEncodeOptions)
	}
	file, err := planTexture(width, height, opts.Name, opts.Mipmaps+1, srgb)
	if err != nil {
		return err
	}
	if err = nativeexport.Write(w, file.header); err != nil {
		return err
	}
	out := bufio.NewWriter(w)
	at := func(x, y int) color.NRGBA { return texturemip.StraightRGBA8(img.Image.At(x, y)) }
	if src, ok := img.Image.(*image.NRGBA); ok {
		at = src.NRGBAAt
	}
	if err = writeSurface(out, bounds, file.levels[0], at); err != nil {
		return err
	}
	for i, level := range texturemip.Generate(img.Image, opts.Mipmaps, !srgb) {
		pixel := func(x, y int) color.NRGBA { return texturemip.Pixel(level.RGBA64At(x, y), !srgb) }
		if err = writeSurface(out, level.Bounds(), file.levels[i+1], pixel); err != nil {
			return err
		}
	}
	if _, err = out.Write(make([]byte, file.padding)); err != nil {
		return err
	}
	if _, err = out.Write(file.relocations); err != nil {
		return err
	}
	return out.Flush()
}

// Traverse GOBs in file order. Each 512-byte GOB holds 16 by 8 RGBA8
// texels. Only the current GOB and the output buffer need scratch space.
func writeSurface(w io.Writer, b image.Rectangle, s tegra.Layout, at func(int, int) color.NRGBA) error {
	var gob [512]byte
	stack := int(s.BlockHeight) * 8
	for top := 0; top < b.Dy(); top += stack {
		for left := 0; left < b.Dx(); left += 16 {
			for offset := 0; offset < stack; offset += 8 {
				clear(gob[:])
				for y := 0; y < min(8, b.Dy()-top-offset); y++ {
					for x := 0; x < min(16, b.Dx()-left); x++ {
						p := at(b.Min.X+left+x, b.Min.Y+top+offset+y)
						i := tegra.GOBOffset(int64(4*x), int64(y))
						gob[i], gob[i+1], gob[i+2], gob[i+3] = p.R, p.G, p.B, p.A
					}
				}
				if err := nativeexport.Write(w, gob[:]); err != nil {
					return err
				}
			}
		}
	}
	return nil
}
