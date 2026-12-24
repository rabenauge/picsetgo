package metadata

import "strings"

// SampleType describes stored samples independently of their precision.
type SampleType string

const (
	SampleInteger        SampleType = "Integer"
	SampleHalfFloat      SampleType = "Half Float"
	SampleFloat          SampleType = "Float"
	SampleSharedExponent SampleType = "Shared Exponent"
	SampleMixed          SampleType = "Mixed"
)

// MasteringDisplay describes the display used to master the content.
// Its primaries may differ from the image encoding in ColorMetadata.
type MasteringDisplay struct {
	Chromaticities Chromaticities `json:"chromaticities"`
	WhitePoint     Chromaticity   `json:"whitePoint"`
	MaxLuminance   float64        `json:"maxLuminance"`
	MinLuminance   float64        `json:"minLuminance"`
}

// ToneMappingParameters holds JPEG XL rendering guidance. The image
// header does not specify which algorithm a viewer should use.
type ToneMappingParameters struct {
	IntensityTarget      float64 `json:"intensityTarget"`
	MinNits              float64 `json:"minNits"`
	RelativeToMaxDisplay bool    `json:"relativeToMaxDisplay"`
	LinearBelow          float64 `json:"linearBelow"`
}

// HDRMetadata describes declared dynamic range and sample representation.
// IsHDR is nil when unknown. Luminance and light levels use cd/m².
// ScaleFactor is the positive PFM or PHM sample multiplier.
// Exposure and ColorCorrection are cumulative Radiance multipliers.
type HDRMetadata struct {
	GainMap               *GainMapMetadata       `json:"gainMap,omitempty"`
	IsHDR                 *bool                  `json:"isHDR,omitempty"`
	SampleType            SampleType             `json:"sampleType,omitempty"`
	ScaleFactor           *float64               `json:"scaleFactor,omitempty"`
	Exposure              *float64               `json:"exposure,omitempty"`
	ColorCorrection       *[3]float64            `json:"colorCorrection,omitempty"`
	WhiteLuminance        *float64               `json:"whiteLuminance,omitempty"`
	MaxCLL                *float64               `json:"maxCLL,omitempty"`
	MaxFALL               *float64               `json:"maxFALL,omitempty"`
	MasteringDisplay      *MasteringDisplay      `json:"masteringDisplay,omitempty"`
	ToneMapping           string                 `json:"toneMapping,omitempty"`
	ToneMappingParameters *ToneMappingParameters `json:"toneMappingParameters,omitempty"`
}

// AddSample combines channel types without losing mixed layouts.
func (h *HDRMetadata) AddSample(s SampleType) {
	if h.SampleType == "" {
		h.SampleType = s
	} else if h.SampleType != s {
		h.SampleType = SampleMixed
	}
}

func (m *Metadata) hdrDetails() {
	h := m.HDR
	if h == nil {
		h = &HDRMetadata{}
	}
	if h.SampleType == "" {
		switch m.Format {
		case "png", "jpeg", "mpo", "webp", "gif", "avif", "heic", "heif", "jp2", "j2k":
			h.SampleType = SampleInteger
		case "psd", "psb":
			if m.Technical != nil {
				switch m.Technical.BitDepth {
				case 32:
					h.SampleType = SampleFloat
					h.IsHDR = new(true)
				case 1, 8, 16:
					h.SampleType = SampleInteger
				}
			}
		}
		if t := m.Texture; t != nil {
			h.texture(t)
		}
	}
	if c := m.Color; c != nil {
		switch c.TransferFunction {
		case "PQ", "HLG":
			h.IsHDR = new(true)
		case "sRGB":
			if h.IsHDR == nil {
				h.IsHDR = new(false)
			}
		}
	}
	if h.SampleType != "" || h.IsHDR != nil {
		m.HDR = h
	}
}

func (h *HDRMetadata) texture(t *TextureMetadata) {
	name := strings.ToUpper(t.TextureFormat)
	switch {
	case strings.HasPrefix(name, "BC6H") || strings.HasPrefix(t.GPUCompression, "BC6H"):
		h.SampleType = SampleHalfFloat
		h.IsHDR = new(true)
	case strings.Contains(name, "_HDR"):
		h.IsHDR = new(true)
	case strings.Contains(name, "FLOAT"):
		h.SampleType = SampleFloat
		if strings.HasPrefix(name, "R16") {
			h.SampleType = SampleHalfFloat
		}
		if strings.Contains(name, "_S8_") {
			h.SampleType = SampleMixed
		}
	case strings.Contains(name, "UNORM") || strings.Contains(name, "SNORM") || strings.Contains(name, "_UINT") || strings.Contains(name, "_SINT") || t.SRGB:
		h.SampleType = SampleInteger
	}
}

// GainMapMetadata describes the auxiliary JPEG in an Ultra HDR image.
// Offset is relative to the file start. Gains and capacities are in stops.
// Per-channel values are in RGB order, with scalar values repeated.
type GainMapMetadata struct {
	Standard           string     `json:"standard"`
	Version            string     `json:"version"`
	Offset             int        `json:"offset"`
	Size               int        `json:"size"`
	Width              int        `json:"width"`
	Height             int        `json:"height"`
	Channels           int        `json:"channels"`
	BaseRenditionIsHDR bool       `json:"baseRenditionIsHDR"`
	UseBaseColorSpace  bool       `json:"useBaseColorSpace"`
	GainMapMin         [3]float64 `json:"gainMapMin"`
	GainMapMax         [3]float64 `json:"gainMapMax"`
	Gamma              [3]float64 `json:"gamma"`
	OffsetSDR          [3]float64 `json:"offsetSDR"`
	OffsetHDR          [3]float64 `json:"offsetHDR"`
	HDRCapacityMin     float64    `json:"hdrCapacityMin"`
	HDRCapacityMax     float64    `json:"hdrCapacityMax"`
}
