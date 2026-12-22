// Package pcxinfo maps PCX page properties to normalized metadata.
package pcxinfo

import (
	"strconv"

	"github.com/rabenauge/picsetgo/metadata"
)

func Fill(m *metadata.Metadata, version, bits, planes, x, y int) {
	t := &metadata.TechnicalMetadata{
		FormatVersion: strconv.Itoa(version), ByteOrder: "little",
		Compression: "RLE", Lossless: new(true), HasAlpha: new(false),
	}
	if bits == 8 && planes == 3 {
		t.ColorModel = "RGB"
		t.SetChannels(3, 8)
	} else if bits > 0 && bits <= 8 && planes > 0 && planes <= 4 && bits*planes <= 8 {
		t.ColorModel = "Indexed"
		t.SetChannels(1, bits*planes)
		t.PaletteSize = 1 << (bits * planes)
	}
	m.Technical = t
	m.Fields = metadata.Fields{}
	for f, v := range map[metadata.Field]int{metadata.XResolution: x, metadata.YResolution: y} {
		if v > 0 && v <= 65535 {
			m.Fields[f] = []string{strconv.Itoa(v)}
		}
	}
	if len(m.Fields) > 0 {
		m.Fields[metadata.ResolutionUnit] = []string{"2"}
	}
}
