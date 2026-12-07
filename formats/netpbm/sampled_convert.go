package netpbm

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"math"
	"reflect"
	"strings"
)

// SampleConvertOptions converts straight sRGB pixels into target sample values.
// Transparent input requires an explicit opaque Background for non-alpha targets.
// Only bilevel targets support Dither: none, bayer2, bayer4 or floyd-steinberg.
type SampleConvertOptions struct {
	FormatID       string
	ModeID         string
	MaxSampleValue *int
	Dither         string
	Background     *color.NRGBA
}
type SampleConversionStep struct{ Operation, Message string }

var sampleSRGBLinear = func() (table [256]float64) {
	for i := range table {
		v := float64(i) / 255
		if v <= 0.04045 {
			table[i] = v / 12.92
		} else {
			table[i] = math.Pow((v+0.055)/1.055, 2.4)
		}
	}
	return table
}()

func sampleLinear709(v float64) float64 {
	if v < 0.018 {
		return 4.5 * v
	}
	return 1.099*math.Pow(v, 0.45) - 0.099
}
func sampleLuminance(rgb [3]float64) float64 { return 0.2126*rgb[0] + 0.7152*rgb[1] + 0.0722*rgb[2] }

// ConvertSamplesContext borrows input synchronously and returns owned samples and
// a separate preview. It never mutates input. Temporary diffusion storage uses
// two rows rather than full-frame Float64 RGB/alpha/luminance buffers.
func ConvertSamplesContext(ctx context.Context, input image.Image, o SampleConvertOptions) (*SampledImage, error) {
	if ctx == nil {
		return nil, sampleValidation("nil context")
	}
	if e := ctx.Err(); e != nil {
		return nil, e
	}
	if input == nil {
		return nil, sampleValidation("missing input image")
	}
	v := reflect.ValueOf(input)
	switch v.Kind() {
	case reflect.Pointer, reflect.Map, reflect.Slice, reflect.Interface, reflect.Func, reflect.Chan:
		if v.IsNil() {
			return nil, sampleValidation("nil input image")
		}
	}
	if live, ok := input.(interface{ Valid() bool }); ok && !live.Valid() {
		return nil, sampleValidation("input snapshot is closed")
	}
	bounds := input.Bounds()
	h := SampleHeader{Width: bounds.Dx(), Height: bounds.Dy(), FormatID: o.FormatID, ModeID: o.ModeID}
	if e := sampleGeometry(h); e != nil {
		return nil, e
	}
	floating := o.FormatID == "netpbm.pfm"
	bilevel := o.FormatID == "netpbm.pbm" || (o.FormatID == "netpbm.pam" && strings.HasPrefix(o.ModeID, "black-and-white"))
	keepAlpha := o.FormatID == "netpbm.pam" && strings.HasSuffix(o.ModeID, "-alpha")
	dither := o.Dither
	if dither == "" {
		dither = "none"
	}
	if (!bilevel && dither != "none") || (dither != "none" && dither != "bayer2" && dither != "bayer4" && dither != "floyd-steinberg") {
		return nil, sampleError("INVALID_OPTION", "dithering is supported only for bilevel targets")
	}
	if floating && o.MaxSampleValue != nil {
		return nil, sampleError("INVALID_OPTION", "PFM conversion does not use maxSampleValue")
	}
	maxval := 255
	if bilevel {
		maxval = 1
	}
	if o.MaxSampleValue != nil {
		maxval = *o.MaxSampleValue
	}
	if maxval < 1 || maxval > 65535 || (bilevel && maxval != 1) {
		return nil, sampleError("INVALID_OPTION", "invalid maxSampleValue")
	}
	var bg [3]float64
	if o.Background != nil {
		if o.Background.A != 255 {
			return nil, sampleError("INVALID_OPTION", "conversion background must be opaque")
		}
		bg = [3]float64{sampleSRGBLinear[o.Background.R], sampleSRGBLinear[o.Background.G], sampleSRGBLinear[o.Background.B]}
	}
	switch o.FormatID {
	case "netpbm.pbm":
		h.ChannelModel, h.Channels = "black-and-white", 1
	case "netpbm.pgm":
		h.ChannelModel, h.Channels = "grayscale", 1
	case "netpbm.ppm":
		h.ChannelModel, h.Channels = "rgb", 3
	case "netpbm.pam":
		layout, ok := samplePAMLayouts[o.ModeID]
		if !ok {
			return nil, sampleError("UNSUPPORTED_MODE", "unknown PAM mode")
		}
		h.ChannelModel, h.Channels = o.ModeID, layout.channels
	case "netpbm.pfm":
		if o.ModeID != "grayscale" && o.ModeID != "rgb" {
			return nil, sampleError("UNSUPPORTED_MODE", "unknown PFM mode")
		}
		h.ChannelModel, h.Channels = o.ModeID, 1
		if o.ModeID == "rgb" {
			h.Channels = 3
		}
	default:
		return nil, sampleError("UNSUPPORTED_FORMAT", "unknown sampled target")
	}
	if o.FormatID != "netpbm.pam" && !floating && o.ModeID != "plain" && o.ModeID != "raw" {
		return nil, sampleError("UNSUPPORTED_MODE", "unknown PNM encoding mode")
	}
	rgbaAt := func(x, y int) (color.NRGBA, error) {
		if p, ok := input.(*image.Paletted); ok && int(p.ColorIndexAt(x, y)) >= len(p.Palette) {
			return color.NRGBA{}, sampleValidation("source pixel references a missing palette entry")
		}
		c := input.At(x, y)
		if c == nil {
			return color.NRGBA{}, sampleValidation("missing source color")
		}
		v := reflect.ValueOf(c)
		switch v.Kind() {
		case reflect.Pointer, reflect.Map, reflect.Slice, reflect.Interface, reflect.Func, reflect.Chan:
			if v.IsNil() {
				return color.NRGBA{}, sampleValidation("nil source color")
			}
		}
		return color.NRGBAModel.Convert(c).(color.NRGBA), nil
	}
	if direct, ok := input.(interface{ NRGBAAt(int, int) color.NRGBA }); ok {
		rgbaAt = func(x, y int) (color.NRGBA, error) { return direct.NRGBAAt(x, y), nil }
	}
	composed := false
	linearAt := func(x, y int) (rgb [3]float64, alpha float64, err error) {
		c, err := rgbaAt(bounds.Min.X+x, bounds.Min.Y+y)
		if err != nil {
			return rgb, alpha, err
		}
		alpha = float64(c.A) / 255
		if c.A != 255 && !keepAlpha {
			if o.Background == nil {
				return rgb, alpha, sampleValidation("a background color is required when converting transparency")
			}
			composed = true
		}
		rgb = [3]float64{sampleSRGBLinear[c.R], sampleSRGBLinear[c.G], sampleSRGBLinear[c.B]}
		if !keepAlpha {
			for i := range rgb {
				rgb[i] = rgb[i]*alpha + bg[i]*(1-alpha)
			}
		}
		return rgb, alpha, nil
	}
	r := &SampledImage{Header: h}
	if floating {
		r.Header.SampleType = "float32"
		r.Header.ScaleFactor = 1
		r.Header.ByteOrder = "little-endian"
		r.RowOrder = "bottom-up"
		r.Floats = make([]float32, h.Width*h.Height*h.Channels)
	} else {
		r.Header.SampleType = "uint"
		r.Header.MaxSampleValue = maxval
		r.Unsigned = make([]uint16, h.Width*h.Height*h.Channels)
	}
	var current, next []float64
	if bilevel && dither == "floyd-steinberg" {
		current, next = make([]float64, h.Width), make([]float64, h.Width)
		for row := 0; row < min(h.Height, 2); row++ {
			target := current
			if row == 1 {
				target = next
			}
			for x := range h.Width {
				if x&4095 == 0 {
					if e := ctx.Err(); e != nil {
						return nil, e
					}
				}
				rgb, _, e := linearAt(x, row)
				if e != nil {
					return nil, e
				}
				target[x] = sampleLuminance(rgb)
			}
		}
	}
	bayer2 := [2][2]float64{{0, 2}, {3, 1}}
	bayer4 := [4][4]float64{{0, 8, 2, 10}, {12, 4, 14, 6}, {3, 11, 1, 9}, {15, 7, 13, 5}}
	for y := 0; y < h.Height; y++ {
		if e := ctx.Err(); e != nil {
			return nil, e
		}
		for x := 0; x < h.Width; x++ {
			if x&4095 == 0 {
				if e := ctx.Err(); e != nil {
					return nil, e
				}
			}
			rgb, alpha, e := linearAt(x, y)
			if e != nil {
				return nil, e
			}
			offset := (y*h.Width + x) * h.Channels
			gray := sampleLuminance(rgb)
			if floating {
				if h.Channels == 1 {
					r.Floats[offset] = float32(gray)
				} else {
					for c, v := range rgb {
						r.Floats[offset+c] = float32(v)
					}
				}
			} else if bilevel {
				luminance, threshold := gray, 0.5
				switch dither {
				case "bayer2":
					threshold = (bayer2[y%2][x%2] + 0.5) / 4
				case "bayer4":
					threshold = (bayer4[y%4][x%4] + 0.5) / 16
				case "floyd-steinberg":
					luminance = current[x]
				}
				white := uint16(0)
				if luminance >= threshold {
					white = 1
				}
				if dither == "floyd-steinberg" {
					delta := luminance - float64(white)
					if x+1 < h.Width {
						current[x+1] += delta * (7.0 / 16)
					}
					if y+1 < h.Height {
						if x > 0 {
							next[x-1] += delta * (3.0 / 16)
						}
						next[x] += delta * (5.0 / 16)
						if x+1 < h.Width {
							next[x+1] += delta * (1.0 / 16)
						}
					}
				}
				if o.FormatID == "netpbm.pbm" {
					r.Unsigned[offset] = 1 - white
				} else {
					r.Unsigned[offset] = white
				}
				if h.Channels == 2 {
					r.Unsigned[offset+1] = uint16(math.Floor(alpha + 0.5))
				}
			} else if strings.HasPrefix(h.ChannelModel, "grayscale") {
				r.Unsigned[offset] = uint16(math.Floor(sampleLinear709(gray)*float64(maxval) + 0.5))
				if h.Channels == 2 {
					r.Unsigned[offset+1] = uint16(math.Floor(alpha*float64(maxval) + 0.5))
				}
			} else {
				for c, v := range rgb {
					r.Unsigned[offset+c] = uint16(math.Floor(sampleLinear709(v)*float64(maxval) + 0.5))
				}
				if h.Channels == 4 {
					r.Unsigned[offset+3] = uint16(math.Floor(alpha*float64(maxval) + 0.5))
				}
			}
		}
		if current != nil {
			current, next = next, current
			if y+2 < h.Height {
				for x := range h.Width {
					if x&4095 == 0 {
						if e := ctx.Err(); e != nil {
							return nil, e
						}
					}
					rgb, _, e := linearAt(x, y+2)
					if e != nil {
						return nil, e
					}
					next[x] = sampleLuminance(rgb)
				}
			}
		}
	}
	r.ConversionSteps = []SampleConversionStep{{"color-space", "Converted sRGB input to target sample space"}}
	if composed {
		r.ConversionSteps = append(r.ConversionSteps, SampleConversionStep{"alpha-composite", "Composited transparency over the explicit background"})
	}
	if !floating {
		if bilevel && dither != "none" {
			r.ConversionSteps = append(r.ConversionSteps, SampleConversionStep{"dither", "Applied " + dither + " bilevel dithering"})
		}
		depth := fmt.Sprintf("maxval %d", maxval)
		if maxval == 1 {
			depth = "bilevel"
		}
		r.ConversionSteps = append(r.ConversionSteps, SampleConversionStep{"sample-depth", "Generated " + depth + " samples"})
	}
	var e error
	r.Preview, e = r.previewContext(ctx, PreviewOptions{RowOrder: r.RowOrder, ToneMapping: "reinhard"})
	if e != nil {
		return nil, e
	}
	return r, nil
}
