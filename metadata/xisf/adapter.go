// Package xisf reads XISF XML properties and FITS keyword values.
package xisf

import (
	"context"
	"io"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/rabenauge/picsetgo/internal/xisffile"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/streamio"
)

type Adapter struct{ Index int }

func (Adapter) ForEntry(i int) metadata.CapabilityProvider { return Adapter{Index: i} }

func (Adapter) Capabilities() metadata.Capabilities {
	return metadata.Capabilities{
		Format: "xisf", CanRead: true, SupportsRawMetadata: true, SupportsUnicode: true, SupportedStandards: []string{"XISF", "FITS"},
		Fields: map[metadata.Field]metadata.FieldCapabilities{
			metadata.Title:        {Read: true},
			metadata.Authors:      {Read: true, Multiple: true},
			metadata.CameraModel:  {Read: true},
			metadata.Comments:     {Read: true, Multiple: true},
			metadata.ExposureTime: {Read: true},
		},
	}.Describe()
}

func Apply(m *metadata.Metadata, s metadata.XISFMetadata) {
	s.Properties = maps.Clone(s.Properties)
	s.FileProperties = maps.Clone(s.FileProperties)
	s.Keywords = maps.Clone(s.Keywords)
	for k, v := range s.Keywords {
		s.Keywords[k] = slices.Clone(v)
	}
	m.XISF = &s
	m.Variant = s.SampleFormat
	m.Fields = metadata.Fields{}
	for _, p := range []struct {
		field     metadata.Field
		prop, key string
	}{
		{metadata.Title, "Observation:Object:Name", "OBJECT"}, {metadata.Authors, "Observer:Name", "AUTHOR"},
		{metadata.CameraModel, "Instrument:Camera:Name", "INSTRUME"}, {metadata.ExposureTime, "Instrument:ExposureTime", "EXPTIME"}, {metadata.Comments, "", "COMMENT"},
	} {
		v := s.Keywords[p.key]
		standard, key := "FITS", p.key
		if val := s.Properties[p.prop]; val != "" {
			v = []string{val}
			standard, key = "XISF", p.prop
		}
		if len(v) == 0 {
			continue
		}
		if p.field == metadata.ExposureTime {
			seconds, ok := metadata.Number(strings.ReplaceAll(v[0], "D", "E"))
			if !ok || seconds < 0 {
				continue
			}
			v = []string{strconv.FormatFloat(seconds, 'g', -1, 64)}
		} else if p.field == metadata.Title || p.field == metadata.CameraModel {
			v = v[:1]
		}
		m.Fields[p.field] = slices.Clone(v)
		m.FieldSources.Record(standard, key, metadata.Fields{p.field: v})
	}
	compression, _, _ := strings.Cut(s.Compression, ":")
	if compression == "" {
		compression = "None"
	}
	m.Technical = &metadata.TechnicalMetadata{ByteOrder: s.ByteOrder, ColorModel: s.ColorSpace, HasAlpha: new(s.Channels == 2 || s.Channels == 4), Lossless: new(true), Compression: compression}
	m.HDR = &metadata.HDRMetadata{SampleType: metadata.SampleInteger}
	if strings.HasPrefix(s.SampleFormat, "Float") {
		m.HDR.SampleType = metadata.SampleFloat
	}
	depth, _ := strconv.Atoi(strings.TrimPrefix(strings.TrimPrefix(s.SampleFormat, "UInt"), "Float"))
	m.Technical.SetChannels(s.Channels, depth)
}

func (a Adapter) Read(ctx context.Context, r io.Reader) (*metadata.Metadata, error) {
	if r == nil {
		return nil, io.ErrUnexpectedEOF
	}
	d, err := xisffile.Parse(streamio.WithContext(ctx, r))
	if err != nil {
		return nil, err
	}
	if a.Index < 0 || a.Index >= len(d.Images) {
		return nil, metadata.ErrUnsupported
	}
	im := &d.Images[a.Index]
	m := &metadata.Metadata{Format: "xisf", Width: im.Width, Height: im.Height}
	Apply(m, metadata.XISFMetadata(d.Info(a.Index)))
	m.Native = []metadata.NativeBlock{{Standard: "XISF", Name: "XML", Data: d.Raw}}
	return m.WithDetails(), ctx.Err()
}
