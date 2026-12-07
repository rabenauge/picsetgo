package netpbm

import (
	"context"
	"image"
	"math"
	"strings"
)

func sampleSRGB(v float64) byte {
	if math.IsNaN(v) {
		return 0
	}
	encoded := 12.92 * v
	if v > 0.0031308 {
		encoded = 1.055*math.Pow(v, 1/2.4) - 0.055
	}
	return byte(math.Max(0, math.Min(255, math.Floor(encoded*255+0.5))))
}
func sample709(v float64) byte {
	linear := v / 4.5
	if v >= 0.081 {
		linear = math.Pow((v+0.099)/1.099, 1/0.45)
	}
	return sampleSRGB(linear)
}
func (r *SampledImage) previewContext(ctx context.Context, options PreviewOptions) (*image.NRGBA, error) {
	h := r.Header
	out := image.NewNRGBA(image.Rect(0, 0, h.Width, h.Height))
	alpha := strings.HasSuffix(h.ChannelModel, "-alpha")
	gray := h.Channels == 1 || strings.HasPrefix(h.ChannelModel, "grayscale")
	bilevel := strings.HasPrefix(h.ChannelModel, "black-and-white")
	multiplier := h.ScaleFactor * math.Exp2(options.Exposure)
	logMultiplier := math.Log2(h.ScaleFactor) + options.Exposure
	// Preserve the reference arithmetic for ordinary inputs. The stable path also
	// avoids losing precision when Exp2 itself becomes subnormal before scaling.
	extremeMultiplier := multiplier <= 0 || math.IsInf(multiplier, 0) || options.Exposure <= -1022
	for p := 0; p < h.Width*h.Height; p++ {
		if p&4095 == 0 {
			if e := ctx.Err(); e != nil {
				return nil, e
			}
		}
		dst := out.Pix[p*4 : p*4+4]
		dst[3] = 255
		src := p * h.Channels
		if h.SampleType == "float32" {
			if options.RowOrder != r.RowOrder {
				src = ((h.Height-1-p/h.Width)*h.Width + p%h.Width) * h.Channels
			}
			var linear, native [3]float64
			unstable := extremeMultiplier
			for c := range 3 {
				source := c
				if h.Channels == 1 {
					source = 0
				}
				native[c] = math.Max(0, float64(r.Floats[src+source]))
				linear[c] = native[c] * multiplier
				unstable = unstable || math.IsInf(linear[c], 0) || math.IsNaN(linear[c])
			}
			denominator := 1 + linear[0]
			if h.Channels == 3 {
				denominator = 1 + (0.2126*linear[0] + 0.7152*linear[1] + 0.0722*linear[2])
			}
			unstable = unstable || math.IsInf(denominator, 0) || math.IsNaN(denominator)
			if unstable {
				mapped := stablePFMPreview(native, logMultiplier, options.ToneMapping, h.Channels == 1)
				for c, v := range mapped {
					dst[c] = sampleSRGB(v)
				}
			} else {
				for c, v := range linear {
					if options.ToneMapping == "clip" {
						v = math.Min(1, v)
					} else {
						v = math.Min(1, v/denominator)
					}
					dst[c] = sampleSRGB(v)
				}
			}
		} else if bilevel {
			v := byte(0)
			if r.Unsigned[src] != 0 {
				v = 255
			}
			if h.FormatID == "netpbm.pbm" {
				v = 255 - v
			}
			dst[0], dst[1], dst[2] = v, v, v
		} else {
			for c := range 3 {
				source := c
				if gray {
					source = 0
				}
				dst[c] = sample709(float64(r.Unsigned[src+source]) / float64(h.MaxSampleValue))
			}
		}
		if alpha {
			dst[3] = byte(math.Floor(float64(r.Unsigned[src+h.Channels-1])*255/float64(h.MaxSampleValue) + 0.5))
		}
	}
	return out, nil
}

// Normalize by the largest positive native sample before tone mapping. Thus
// Reinhard evaluates n/(1/k+L(n)), never Inf/Inf, even when scale*2^exposure
// overflows or underflows. Native samples and RGB ratios remain unchanged.
func stablePFMPreview(native [3]float64, logMultiplier float64, tone string, gray bool) (mapped [3]float64) {
	peak := max(native[0], native[1], native[2])
	if peak == 0 {
		return mapped
	}
	if tone == "clip" {
		for c, v := range native {
			if v > 0 {
				mapped[c] = math.Min(1, math.Exp2(math.Log2(v)+logMultiplier))
			}
		}
		return mapped
	}
	normalized := [3]float64{native[0] / peak, native[1] / peak, native[2] / peak}
	luminance := normalized[0]
	if !gray {
		luminance = 0.2126*normalized[0] + 0.7152*normalized[1] + 0.0722*normalized[2]
	}
	denominator := math.Exp2(-(math.Log2(peak) + logMultiplier)) + luminance
	for c, v := range normalized {
		mapped[c] = math.Min(1, v/denominator)
	}
	return mapped
}
