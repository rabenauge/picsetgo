// Package dibinfo maps Windows DIB headers to common metadata.
package dibinfo

import (
	"encoding/binary"
	"fmt"
	"image/color"
	"math/bits"
	"strconv"

	"github.com/rabenauge/picsetgo/internal/dib"
	"github.com/rabenauge/picsetgo/metadata"
)

var le = binary.LittleEndian

// Fill consumes a validated header from dib.Inspect.
func Fill(m *metadata.Metadata, h dib.Info) {
	m.Width, m.Height = h.Width, h.Height
	size := int(le.Uint32(h.Raw))
	m.Variant = map[int]string{12: "BITMAPCOREHEADER", 40: "BITMAPINFOHEADER", 52: "BITMAPV2INFOHEADER", 56: "BITMAPV3INFOHEADER", 108: "BITMAPV4HEADER", 124: "BITMAPV5HEADER"}[size]
	t := &metadata.TechnicalMetadata{ByteOrder: "little", FormatVersion: strconv.Itoa(size), Lossless: new(true), HasAlpha: new(false), Compression: "None"}
	m.Technical = t
	switch h.Depth {
	case 1, 4, 8:
		t.ColorModel = "Indexed"
		t.PaletteSize = len(h.ColorModel.(color.Palette))
		t.SetChannels(1, h.Depth)
	case 24:
		t.ColorModel = "RGB"
		t.SetChannels(3, 8)
	default:
		var depths []int
		for _, mask := range h.Masks {
			if mask != 0 {
				depths = append(depths, bits.OnesCount32(mask))
			}
		}
		t.SetChannelDepths(depths...)
		t.ColorModel = "RGB"
		if h.Masks[3] != 0 {
			t.ColorModel, t.HasAlpha, t.AlphaMode = "RGBA", new(true), "Straight"
		}
	}
	// Include unused padding bits in RGB555 and BGRX.
	t.BitsPerPixel = h.Depth
	idx := len(m.Native)
	m.Native = append(m.Native, metadata.NativeBlock{Standard: "DIB", Name: m.Variant, Data: h.Raw[:size]})
	if size == 12 {
		return
	}
	b := h.Raw
	switch le.Uint32(b[16:]) {
	case 1:
		t.Compression = "RLE8"
	case 2:
		t.Compression = "RLE4"
	case 3, 6:
		if size == 40 {
			m.Native = append(m.Native, metadata.NativeBlock{Standard: "DIB", Name: "Bitfields", Data: b[40:]})
		}
	}
	if x, y := int32(le.Uint32(b[24:])), int32(le.Uint32(b[28:])); x > 0 && y > 0 {
		m.Fields = metadata.Fields{metadata.PixelsPerMeter: {fmt.Sprintf("%d:%d", x, y)}}
		m.FieldSources.RecordBlock(idx, m.Native[idx], m.Fields)
	}
	if size >= 108 {
		switch le.Uint32(b[56:]) {
		case 0x73524742, 0x57696e20: // LCS_sRGB, LCS_WINDOWS_COLOR_SPACE
			t.ColorSpace = 1
		case 0:
			gamma := le.Uint32(b[96:])
			if gamma > 0 && gamma == le.Uint32(b[100:]) && gamma == le.Uint32(b[104:]) {
				t.Gamma = new(float64(gamma) / 65536)
			}
			if c := calibrated(b[60:96]); c != nil {
				m.Color = c
			}
		}
	}
	if size == 124 {
		if intent, ok := map[uint32]uint32{1: 2, 2: 1, 4: 0, 8: 3}[le.Uint32(b[108:])]; ok {
			if m.Color == nil {
				m.Color = &metadata.ColorMetadata{}
			}
			m.Color.RenderingIntent = &intent
		}
	}
}

// The endpoints are signed 2.30 XYZ columns. The scale cancels in xy.
func calibrated(data []byte) *metadata.ColorMetadata {
	var xyz [4][3]int64
	for i := range 3 {
		for j := range 3 {
			xyz[i][j] = int64(int32(le.Uint32(data[12*i+4*j:])))
			xyz[3][j] += xyz[i][j]
		}
	}
	var xy [8]float64
	for i, v := range xyz {
		total := v[0] + v[1] + v[2]
		if total <= 0 {
			return nil
		}
		xy[2*i] = float64(v[0]) / float64(total)
		xy[2*i+1] = float64(v[1]) / float64(total)
	}
	c := &metadata.ColorMetadata{}
	c.SetChromaticities(xy)
	return c
}
