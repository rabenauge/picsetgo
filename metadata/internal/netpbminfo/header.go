// Package netpbminfo maps NetPBM headers to normalized metadata.
package netpbminfo

import (
	"strings"

	"github.com/rabenauge/picsetgo/metadata"
)

// FloatMap describes the stored samples independently of the decoded preview.
func FloatMap(m *metadata.Metadata, order string, scale float64) {
	depth, sample := 32, metadata.SampleFloat
	if m.Variant == "Ph" || m.Variant == "PH" {
		depth, sample = 16, metadata.SampleHalfFloat
	}
	t := &metadata.TechnicalMetadata{ByteOrder: strings.TrimSuffix(order, "-endian"), Compression: "None", HasAlpha: new(false)}
	if m.Variant == "Ph" || m.Variant == "Pf" {
		t.ColorModel = "Grayscale"
		t.SetChannels(1, depth)
	} else {
		t.ColorModel = "RGB"
		t.SetChannels(3, depth)
	}
	m.Technical = t
	m.HDR = &metadata.HDRMetadata{IsHDR: new(true), SampleType: sample, ScaleFactor: &scale}
	m.Color = &metadata.ColorMetadata{TransferFunction: "Linear"}
}

// Comments removes one conventional space after the comment marker.
func Comments(m *metadata.Metadata, comments []string) {
	if len(comments) == 0 {
		return
	}
	values := make([]string, len(comments))
	for i, c := range comments {
		values[i] = strings.TrimPrefix(c, " ")
	}
	m.Fields = metadata.Fields{metadata.Comments: values}
}
