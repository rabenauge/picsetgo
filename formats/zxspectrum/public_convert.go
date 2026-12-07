package zxspectrum

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"

	"github.com/rabenauge/picsetgo/internal/rasterconvert"
)

type ConvertOptions struct {
	Resize     string       `json:"resize"`
	Dither     string       `json:"dither"`
	Background *color.NRGBA `json:"background,omitempty"`
}
type Step struct {
	Operation string `json:"operation"`
	Message   string `json:"message"`
}

// Conversion owns the canonical SCR document and conversion report; it borrows
// no source image, profile pointer or option background after return.
type Conversion struct {
	Document *Decoded
	Steps    []Step
}

// ConversionBytes bounds fixed target mapping/preview/native/result arrays,
// two diffusion rows and metadata. Source RGBA storage is never duplicated.
func ConversionBytes(w, h int) (int64, error) {
	if w < 1 || h < 1 || w > 16384 || h > 16384 || int64(w)*int64(h) > 16<<20 {
		return 0, errors.New("zxspectrum: invalid conversion source geometry")
	}
	return 16*width*height + (128 << 10), nil
}

// ConvertContext explicitly maps RGB to fixed colors with the requested dither,
// then optimizes shared BRIGHT/INK/PAPER and decodes the real native result.
// None is the default geometry operation; differing sizes require explicit
// nearest or top-left crop/pad, matching the original plugin conversion.
func ConvertContext(ctx context.Context, img image.Image, target Target, o ConvertOptions) (Conversion, error) {
	s, e := rasterconvert.New(ctx, img, 16<<20, 16384)
	if e != nil {
		return Conversion{}, e
	}
	if e = validateTarget(target); e != nil {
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
		return Conversion{}, errors.New("zxspectrum: unsupported conversion resize")
	}
	switch o.Dither {
	case "none", "bayer2", "bayer4", "floyd-steinberg":
	default:
		return Conversion{}, errors.New("zxspectrum: unsupported conversion dither")
	}
	result := Conversion{Steps: make([]Step, 0, 4)}
	if s.Width != width || s.Height != height {
		if o.Resize == "none" {
			return Conversion{}, errors.New("Image dimensions require an explicit resize option")
		}
		result.Steps = append(result.Steps, Step{"resize", fmt.Sprintf("%dx%d converted to 256x192", s.Width, s.Height)})
		s.Width, s.Height = width, height
		s.Nearest = o.Resize == "nearest"
		if o.Background != nil {
			s.Background = *o.Background
		}
	}
	palette := CanonicalPalette()
	indices, e := rasterconvert.Map(ctx, s, palette, o.Dither)
	if e != nil {
		return Conversion{}, e
	}
	mapped := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		if e = ctx.Err(); e != nil {
			return Conversion{}, e
		}
		for x := 0; x < width; x++ {
			at := y*width + x
			c := palette[indices[at]]
			p := mapped.Pix[at*4 : at*4+4]
			p[0], p[1], p[2], p[3] = c.R, c.G, c.B, 255
		}
	}
	nativeSource, e := rasterconvert.New(ctx, mapped, 16<<20, 16384)
	if e != nil {
		return Conversion{}, e
	}
	encoded, e := encodeScreen(ctx, nativeSource, EncodeOptions{})
	if e != nil {
		return Conversion{}, e
	}
	result.Document, e = DecodeContext(ctx, encoded, Options{Profile: target.Profile})
	if e != nil {
		return Conversion{}, e
	}
	result.Steps = append(result.Steps, Step{"palette", "Reduced to 16 colors"})
	if o.Dither != "none" {
		result.Steps = append(result.Steps, Step{"dither", "Applied " + o.Dither})
	}
	result.Steps = append(result.Steps, Step{"spectrum-attributes", "Optimized INK/PAPER and shared BRIGHT per 8x8 cell"})
	if e = ctx.Err(); e != nil {
		return Conversion{}, e
	}
	return result, nil
}
