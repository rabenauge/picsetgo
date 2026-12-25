// Package fitsinfo projects FITS headers into the normalized metadata model.
package fitsinfo

import (
	"slices"
	"strconv"
	"strings"

	"github.com/rabenauge/picsetgo/internal/fits"
	"github.com/rabenauge/picsetgo/metadata"
)

func Apply(m *metadata.Metadata, info fits.Info) {
	f := metadata.FITSMetadata(info)
	m.FITS = &f
	m.Variant = "Primary"
	if f.HDU > 0 {
		m.Variant = "IMAGE"
	}
	m.Width, m.Height = f.Axes[0], f.Axes[1]
	t := &metadata.TechnicalMetadata{ByteOrder: "big", ColorModel: "Grayscale", Compression: "None", HasAlpha: new(false), Lossless: new(true)}
	if f.Compression != "" {
		m.Variant = "Tiled"
		t.Compression = f.Compression
		if len(f.Keywords["ZQUANTIZ"]) != 0 {
			t.Lossless = nil
		}
	}
	if f.Channels == 3 {
		t.ColorModel = "RGB"
	}
	t.SetChannels(f.Channels, max(f.Bitpix, -f.Bitpix))
	m.Technical = t
	m.HDR = &metadata.HDRMetadata{SampleType: metadata.SampleInteger}
	if f.Bitpix < 0 {
		m.HDR.SampleType = metadata.SampleFloat
	}
	m.Fields = metadata.Fields{}
	for _, pair := range []struct {
		key   string
		field metadata.Field
	}{
		{"OBJECT", metadata.Title}, {"AUTHOR", metadata.Authors}, {"COMMENT", metadata.Comments}, {"INSTRUME", metadata.CameraModel}, {"EXPTIME", metadata.ExposureTime},
	} {
		v := f.Keywords[pair.key]
		if len(v) == 0 {
			continue
		}
		if pair.field == metadata.ExposureTime {
			seconds, ok := metadata.Number(strings.ReplaceAll(v[0], "D", "E"))
			if !ok || seconds < 0 {
				continue
			}
			v = []string{strconv.FormatFloat(seconds, 'g', -1, 64)}
		} else if pair.field == metadata.Title || pair.field == metadata.CameraModel {
			v = v[:1]
		}
		m.Fields[pair.field] = slices.Clone(v)
		m.FieldSources.Record("FITS", pair.key, metadata.Fields{pair.field: v})
	}
}
