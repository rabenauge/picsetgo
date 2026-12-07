package netpbm

import (
	"context"
	"image"
	"math"
)

// RenderSamplesContext creates a new preview from a decoded SampledImage. PFM row
// interpretation may change without reordering or copying the native Float32
// samples. The caller must keep samples immutable for the synchronous call.
func RenderSamplesContext(ctx context.Context, source *SampledImage, options PreviewOptions) (*image.NRGBA, error) {
	if ctx == nil {
		return nil, invalidSample("nil context")
	}
	if e := ctx.Err(); e != nil {
		return nil, e
	}
	if source == nil {
		return nil, invalidSample("missing sample source")
	}
	h := source.Header
	if e := sampleGeometry(h); e != nil {
		return nil, e
	}
	if options.RowOrder == "" {
		options.RowOrder = "bottom-up"
	}
	if options.ToneMapping == "" {
		options.ToneMapping = "reinhard"
	}
	if (options.RowOrder != "top-down" && options.RowOrder != "bottom-up") || (options.ToneMapping != "clip" && options.ToneMapping != "reinhard") || math.IsNaN(options.Exposure) || math.IsInf(options.Exposure, 0) {
		return nil, sampleError("INVALID_OPTION", "invalid preview options")
	}
	if h.Channels < 1 || h.Channels > 4 {
		return nil, invalidSample("invalid sample channel count")
	}
	count := h.Width * h.Height * h.Channels
	if h.SampleType == "float32" {
		validModel := (h.Channels == 1 && h.ChannelModel == "grayscale") || (h.Channels == 3 && h.ChannelModel == "rgb")
		if !validModel || len(source.Floats) != count || h.ScaleFactor <= 0 || math.IsNaN(h.ScaleFactor) || math.IsInf(h.ScaleFactor, 0) || (source.RowOrder != "bottom-up" && source.RowOrder != "top-down") {
			return nil, invalidSample("invalid Float32 source")
		}
		for i, v := range source.Floats {
			if i&4095 == 0 {
				if e := ctx.Err(); e != nil {
					return nil, e
				}
			}
			if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
				return nil, invalidSample("nonfinite sample")
			}
		}
	} else {
		channels := map[string]int{"black-and-white": 1, "black-and-white-alpha": 2, "grayscale": 1, "grayscale-alpha": 2, "rgb": 3, "rgb-alpha": 4}
		if h.SampleType != "uint" || h.MaxSampleValue < 1 || h.MaxSampleValue > 65535 || len(source.Unsigned) != count || channels[h.ChannelModel] != h.Channels {
			return nil, invalidSample("invalid integer source")
		}
		for i, v := range source.Unsigned {
			if i&4095 == 0 {
				if e := ctx.Err(); e != nil {
					return nil, e
				}
			}
			if int(v) > h.MaxSampleValue {
				return nil, invalidSample("sample exceeds maxval")
			}
		}
	}
	return source.previewContext(ctx, options)
}
