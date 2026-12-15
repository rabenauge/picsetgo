package decoded

import "github.com/rabenauge/picsetgo/metadata"

// Use only information retained by the decoder. A preview's tone mapping
// describes the decoded image.Image view, not an edit to the source file.
func readSampleInfo(m *metadata.Metadata, f map[string]any) {
	var h metadata.HDRMetadata
	switch m.Format {
	case "radiance":
		h.SampleType = metadata.SampleSharedExponent
		h.IsHDR = new(true)
		m.Color = &metadata.ColorMetadata{TransferFunction: "Linear"}
		if v, ok := f["exposure"].(float64); ok {
			h.Exposure = &v
		}
		if v, ok := f["colorCorrection"].([3]float64); ok {
			h.ColorCorrection = &v
		}
	case "openexr":
		m.Color = &metadata.ColorMetadata{TransferFunction: "Linear"}
		channels, _ := f["channels"].(map[string]string)
		for _, kind := range channels {
			switch kind {
			case "uint":
				h.AddSample(metadata.SampleInteger)
			case "half":
				h.AddSample(metadata.SampleHalfFloat)
			case "float":
				h.AddSample(metadata.SampleFloat)
			}
		}
		if h.SampleType != "" && h.SampleType != metadata.SampleInteger {
			h.IsHDR = new(true)
		}
	case "jpegxr":
		switch f["sample_type"] {
		case "unsigned_integer":
			h.SampleType = metadata.SampleInteger
		case "float":
			h.SampleType = metadata.SampleFloat
			if f["bit_depth"] == 16 {
				h.SampleType = metadata.SampleHalfFloat
			}
			h.IsHDR = new(true)
			m.Color = &metadata.ColorMetadata{TransferFunction: "Linear"}
		}
	case "jpegxl":
		if floating, ok := f["float_samples"].(bool); ok {
			h.SampleType = metadata.SampleInteger
			if floating {
				h.SampleType = metadata.SampleFloat
			}
		}
	}
	if f["preview"] == "reinhard-srgb" {
		h.ToneMapping = "Reinhard"
	}
	if h.SampleType != "" || h.ToneMapping != "" {
		m.HDR = &h
	}
}
