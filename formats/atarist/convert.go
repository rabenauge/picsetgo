package atarist

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"slices"

	"github.com/rabenauge/picsetgo/internal/rasterconvert"
)

type Step struct {
	Operation string `json:"operation"`
	Message   string `json:"message"`
}
type ConvertOptions struct {
	Resize     string       `json:"resize"`
	Dither     string       `json:"dither"`
	Background *color.NRGBA `json:"background,omitempty"`
}

// Conversion owns its raster arrays, profile pointer and canonical native preview.
// Scratch, source image storage and a later caller-owned encoded output are separate.
type Conversion struct {
	Raster  Raster
	Preview *image.NRGBA
	Steps   []Step
}

// ConversionBytes bounds median-cut keys/bitset, two diffusion rows, fixed native
// arrays, canonical headered encode/decode and preview, independent of source area.
// A borrowed source up to16Mi pixels is scanned without copying its RGBA image.
func ConversionBytes(width, height int) (int64, error) {
	if width < 1 || height < 1 || width > 16384 || height > 16384 || int64(width)*int64(height) > 16<<20 {
		return 0, errors.New("atarist: invalid conversion source geometry")
	}
	return 16*int64(640*400) + 48*640 + (5 << 20), nil
}
func rasterPreview(ctx context.Context, r Raster) (*image.NRGBA, error) {
	out := image.NewNRGBA(image.Rect(0, 0, r.Width, r.Height))
	for y := 0; y < r.Height; y++ {
		if e := ctx.Err(); e != nil {
			return nil, e
		}
		for x := 0; x < r.Width; x++ {
			n := int(r.Indices[y*r.Width+x])
			c := color.NRGBA{A: 255}
			if n < len(r.Palette) {
				c = r.Palette[n]
			}
			at := (y*r.Width + x) * 4
			out.Pix[at], out.Pix[at+1], out.Pix[at+2], out.Pix[at+3] = c.R, c.G, c.B, 255
		}
	}
	return out, ctx.Err()
}

// ConvertContext is explicitly lossy: actual median-cut, native RGB grid and
// weighted mapping, including hidden RGB and requested dithering. Input remains
// borrowed. Headered formats return their actual canonical decoded palette shape.
func ConvertContext(ctx context.Context, img image.Image, target Target, o ConvertOptions) (Conversion, error) {
	s, e := rasterconvert.New(ctx, img, 16<<20, 16384)
	if e != nil {
		return Conversion{}, e
	}
	m, e := ResolveTarget(target)
	if e != nil {
		return Conversion{}, e
	}
	if o.Resize == "" {
		o.Resize = "none"
	}
	if o.Dither == "" {
		o.Dither = "none"
	}
	switch o.Resize {
	case "none", "nearest", "crop", "pad":
	default:
		return Conversion{}, errors.New("atarist: unsupported conversion resize")
	}
	switch o.Dither {
	case "none", "bayer2", "bayer4", "floyd-steinberg":
	default:
		return Conversion{}, errors.New("atarist: unsupported conversion dither")
	}
	result := Conversion{Steps: make([]Step, 0, 5)}
	if s.Width != m.Width || s.Height != m.Height {
		if o.Resize == "none" {
			return Conversion{}, errors.New("atarist: Image dimensions require an explicit resize option")
		}
		result.Steps = append(result.Steps, Step{"resize", fmt.Sprintf("%dx%d converted to %dx%d", s.Width, s.Height, m.Width, m.Height)})
		s.Width, s.Height = m.Width, m.Height
		s.Nearest = o.Resize == "nearest"
		if o.Background != nil {
			s.Background = *o.Background
		}
	}
	var palette []color.NRGBA
	if m.ModeID == "st-high" {
		palette = []color.NRGBA{{R: 255, G: 255, B: 255, A: 255}, {A: 255}}
	} else {
		palette, _, e = rasterconvert.MedianCut(ctx, s, m.MaxColors, false)
		if e != nil {
			return Conversion{}, e
		}
		changed := false
		quantized := make([]color.NRGBA, 0, len(palette))
		for _, c := range palette {
			q := quantizeNative(c, m.ComponentBits)
			changed = changed || c != q
			if !slices.Contains(quantized, q) {
				quantized = append(quantized, q)
			}
		}
		palette = quantized
		if changed {
			result.Steps = append(result.Steps, Step{"hardware-quantize", "Quantized colors to the target RGB component grid without dithering"})
		}
	}
	indices, e := rasterconvert.Map(ctx, s, palette, o.Dither)
	if e != nil {
		return Conversion{}, e
	}
	r := Raster{ModeID: m.ModeID, Width: m.Width, Height: m.Height, Palette: palette, Indices: indices, Profile: m.Profile}
	result.Steps = append(result.Steps, Step{"palette", fmt.Sprintf("Reduced to %d colors", len(palette))})
	if o.Dither != "none" {
		result.Steps = append(result.Steps, Step{"dither", "Applied " + o.Dither})
	}
	if m.FormatID == "atari-st.raw-planar" {
		result.Preview, e = rasterPreview(ctx, r)
		if e != nil {
			return Conversion{}, e
		}
	} else {
		var encoded bytes.Buffer
		if _, e = EncodeContext(ctx, &encoded, r, m.FormatID, EncodeOptions{}); e != nil {
			return Conversion{}, e
		}
		decoded, e := DecodeContext(ctx, encoded.Bytes(), Options{FormatID: m.FormatID, Profile: &m.Profile})
		if e != nil {
			return Conversion{}, e
		}
		r.Palette, r.Indices, r.Profile = decoded.Palette, decoded.Indices, decoded.Profile
		result.Preview = decoded.Pixels
	}
	switch m.FormatID {
	case "atari-st.degas-compressed":
		result.Steps = append(result.Steps, Step{"st-packbits", "Packed Atari ST bitplanes with DEGAS PackBits"})
	case "atari-st.neochrome":
		result.Steps = append(result.Steps, Step{"neochrome", "Packed NEOchrome low-resolution bitplanes"})
	case "atari-st.raw-planar":
		result.Steps = append(result.Steps, Step{"st-bitplanes", "Packed raw Atari ST interleaved bitplanes"})
	default:
		result.Steps = append(result.Steps, Step{"st-bitplanes", "Packed Atari ST interleaved bitplanes"})
	}
	result.Raster = r
	return result, ctx.Err()
}
