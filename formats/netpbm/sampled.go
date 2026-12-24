package netpbm

import (
	"context"
	"encoding/binary"
	"fmt"
	"image"
	"math"

	"github.com/rabenauge/picsetgo/internal/texturebc"
)

// PreviewOptions interprets PFM/PHM samples without changing their native values.
// Zero options use bottom-up rows, zero exposure and luminance-preserving Reinhard.
type PreviewOptions struct {
	RowOrder    string  `json:"rowOrder"`
	Exposure    float64 `json:"exposure"`
	ToneMapping string  `json:"toneMapping"`
}
type SampleWarning struct {
	Code, Message   string
	NegativeSamples int
}

// SampledImage owns all returned arrays. Exactly one native sample slice is set.
// Floats holds PFM samples and exactly expanded PHM half floats.
// Preview is straight sRGB/alpha8; uint colors use BT709 transfer, alpha stays linear.
type SampledImage struct {
	// ConversionSteps records transformations only for converted RGBA input.
	ConversionSteps []SampleConversionStep
	Header          SampleHeader
	Unsigned        []uint16
	Floats          []float32
	Preview         *image.NRGBA
	Comments        []string
	Warnings        []SampleWarning
	RowOrder        string
}

// DecodeSamplesContext preserves integer precision/Float32 samples while creating
// an editable sRGB preview. Input is borrowed synchronously and never mutated.
func DecodeSamplesContext(ctx context.Context, data []byte, options PreviewOptions) (*SampledImage, error) {
	if ctx == nil {
		return nil, invalidSample("nil context")
	}
	if e := ctx.Err(); e != nil {
		return nil, e
	}
	h, e := inspectSamples(data, true)
	if e != nil {
		return nil, e
	}
	if e = ctx.Err(); e != nil {
		return nil, e
	}
	if options.RowOrder == "" {
		options.RowOrder = "bottom-up"
	}
	if options.ToneMapping == "" {
		options.ToneMapping = "reinhard"
	}
	if (options.RowOrder != "top-down" && options.RowOrder != "bottom-up") || (options.ToneMapping != "clip" && options.ToneMapping != "reinhard") || math.IsNaN(options.Exposure) || math.IsInf(options.Exposure, 0) {
		return nil, sampleError("INVALID_OPTION", "invalid float map preview options")
	}
	n := h.Width * h.Height * h.Channels
	r := &SampledImage{Header: h, Comments: h.comments}
	if h.floating() {
		r.RowOrder = options.RowOrder
		r.Floats = make([]float32, n)
		negative := 0
		rowSamples := h.Width * h.Channels
		size := h.sampleSize()
		var order binary.ByteOrder = binary.BigEndian
		if h.ByteOrder == "little-endian" {
			order = binary.LittleEndian
		}
		for row := 0; row < h.Height; row++ {
			if e = ctx.Err(); e != nil {
				return nil, e
			}
			target := row
			if options.RowOrder == "bottom-up" {
				target = h.Height - 1 - row
			}
			for i := 0; i < rowSamples; i++ {
				off := h.offset + (row*rowSamples+i)*size
				var v float32
				if size == 2 {
					v = texturebc.HalfToFloat32(order.Uint16(data[off:]))
				} else {
					v = math.Float32frombits(order.Uint32(data[off:]))
				}
				if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
					return nil, invalidSample(h.floatName() + " samples must be finite")
				}
				if v < 0 {
					negative++
				}
				r.Floats[target*rowSamples+i] = v
			}
		}
		if negative > 0 {
			word := "samples"
			if negative == 1 {
				word = "sample"
			}
			r.Warnings = []SampleWarning{{h.floatName() + "_NEGATIVE_PREVIEW_CLIPPED", fmt.Sprintf("Clipped %d negative %s %s for the RGBA preview.", negative, h.floatName(), word), negative}}
		}
	} else {
		r.Unsigned = make([]uint16, n)
		if h.ModeID == "plain" {
			s := sampleScanner{data: data, offset: h.offset, comments: h.comments, collect: true}
			for i := 0; i < n; i++ {
				if i&4095 == 0 {
					if e = ctx.Err(); e != nil {
						return nil, e
					}
				}
				t, e := s.token()
				if e != nil {
					return nil, e
				}
				v, e := unsignedSample(t, true)
				if e != nil || v > h.MaxSampleValue {
					return nil, invalidSample("invalid sample or exceeds maxval")
				}
				r.Unsigned[i] = uint16(v)
			}
			trailing, e := s.token()
			if e != nil {
				return nil, e
			}
			if trailing != "" {
				if len(trailing) == 2 && sampledMagic([]byte(trailing)) {
					return nil, sampleError("UNSUPPORTED_SEQUENCE", "image sequences are not supported")
				}
				return nil, invalidSample("unexpected data after raster")
			}
			r.Comments = s.comments
		} else if h.magic == "P4" {
			stride := h.bitmapRowBytes()
			for y := 0; y < h.Height; y++ {
				if e = ctx.Err(); e != nil {
					return nil, e
				}
				row := data[h.offset+y*stride : h.offset+(y+1)*stride]
				for x := 0; x < h.Width; x++ {
					r.Unsigned[y*h.Width+x] = bitmapSample(row, x)
				}
			}
		} else {
			off, size := h.offset, h.sampleSize()
			for i := 0; i < n; i++ {
				if i&4095 == 0 {
					if e = ctx.Err(); e != nil {
						return nil, e
					}
				}
				v, err := integerRasterSample(data[off:], size, h.MaxSampleValue)
				if err != nil {
					return nil, err
				}
				off += size
				r.Unsigned[i] = v
			}
		}
	}
	r.Preview, e = r.previewContext(ctx, options)
	if e != nil {
		return nil, e
	}
	return r, nil
}
