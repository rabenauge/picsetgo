package openexr

import (
	"bytes"
	"math"

	"github.com/rabenauge/picsetgo/metadata"
)

func (p partHeader) technical(hdr *metadata.HDRMetadata) *metadata.TechnicalMetadata {
	t := &metadata.TechnicalMetadata{ByteOrder: "little", FormatVersion: "2"}
	var xDensity float64
	for _, a := range p.attrs {
		if a.kind != "float" || len(a.value) != 4 {
			continue
		}
		n := float64(math.Float32frombits(little.Uint32(a.value)))
		if !(n > 0) || math.IsInf(n, 0) {
			continue
		}
		switch a.name {
		case "pixelAspectRatio":
			t.PixelAspectRatio = &n
		case "whiteLuminance":
			hdr.WhiteLuminance = &n
		case "xDensity":
			xDensity = n
		}
	}
	if xDensity > 0 && t.PixelAspectRatio != nil {
		t.DPI = &metadata.Resolution{X: xDensity, Y: xDensity * *t.PixelAspectRatio}
	}
	names := [...]string{"None", "RLE", "ZIPS", "ZIP", "PIZ", "PXR24", "B44", "B44A", "DWAA", "DWAB", "HTJ2K256", "HTJ2K32"}
	if int(p.compression) < len(names) {
		t.Compression = names[p.compression]
	}
	if p.compression <= 4 {
		t.Lossless = new(true)
	}
	for _, a := range p.attrs {
		if a.name != "channels" {
			continue
		}
		// Each null-terminated channel name precedes a fixed 16-byte record.
		var depths []int
		var samples metadata.HDRMetadata
		var r, g, b, gray, alpha bool
		data := a.value
		for len(data) > 1 {
			name, raw, ok := bytes.Cut(data, []byte{0})
			if !ok || len(raw) < 16 || len(name) == 0 || len(depths) >= 65535 {
				return t
			}
			switch little.Uint32(raw) {
			case 1:
				samples.AddSample(metadata.SampleHalfFloat)
				depths = append(depths, 16)
			case 0:
				samples.AddSample(metadata.SampleInteger)
				depths = append(depths, 32)
			case 2:
				samples.AddSample(metadata.SampleFloat)
				depths = append(depths, 32)
			default:
				return t
			}
			if i := bytes.LastIndexByte(name, '.'); i >= 0 {
				name = name[i+1:]
			}
			switch string(name) {
			case "R":
				r = true
			case "G":
				g = true
			case "B":
				b = true
			case "A":
				alpha = true
			case "Y":
				gray = true
			}
			data = raw[16:]
		}
		if len(data) != 1 || data[0] != 0 || len(depths) == 0 {
			return t
		}
		hdr.SampleType = samples.SampleType
		if hdr.SampleType != metadata.SampleInteger {
			hdr.IsHDR = new(true)
		}
		t.SetChannelDepths(depths...)
		t.HasAlpha = new(alpha)
		if r && g && b {
			t.ColorModel = "RGB"
		} else if gray {
			t.ColorModel = "Gray"
		}
		if alpha && t.ColorModel != "" {
			t.ColorModel += "A"
		}
		if p.deep {
			t.BitsPerPixel = 0
		}
		break
	}
	return t
}
