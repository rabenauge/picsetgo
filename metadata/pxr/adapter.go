// Package pxr reads Pixar Raster descriptions and technical image headers.
package pxr

import (
	"context"
	"io"
	"strconv"

	"github.com/rabenauge/picsetgo/internal/pxrfile"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/streamio"
)

type Adapter struct{}

func (Adapter) Capabilities() metadata.Capabilities {
	return metadata.Capabilities{
		Format: "pxr", CanRead: true, SupportsRawMetadata: true, SupportedStandards: []string{"PXR"},
		Fields: map[metadata.Field]metadata.FieldCapabilities{metadata.Description: {Read: true}},
	}.Describe()
}

func (Adapter) Read(ctx context.Context, r io.Reader) (*metadata.Metadata, error) {
	if r == nil {
		return nil, io.ErrUnexpectedEOF
	}
	b := make([]byte, pxrfile.HeaderSize)
	if _, err := io.ReadFull(streamio.WithContext(ctx, r), b); err != nil {
		return nil, err
	}
	h, err := pxrfile.Parse(b)
	if err != nil {
		return nil, err
	}
	m := &metadata.Metadata{Format: "pxr", Native: []metadata.NativeBlock{{Standard: "PXR", Name: "Header", Data: b}}}
	Apply(m, h)
	return m.WithDetails(), ctx.Err()
}

// Apply maps the fixed header to the same fields for file and decoded reads.
func Apply(m *metadata.Metadata, h metadata.PXRMetadata) {
	m.Width, m.Height = h.Width, h.Height
	m.PXR = &h
	if h.Label != "" {
		m.Fields = metadata.Fields{metadata.Description: {h.Label}}
		m.FieldSources.Record("PXR", "Label", m.Fields)
	}
	t := &metadata.TechnicalMetadata{ByteOrder: "little", FormatVersion: strconv.Itoa(h.Version), Compression: h.Compression(), HasAlpha: new(h.HasAlpha()), Lossless: new(true)}
	t.SetChannels(h.Channels(), h.Depth())
	if h.Channels() == 1 {
		t.ColorModel = "Grayscale"
	} else {
		for i, c := range "RGBA" {
			if h.Mask&(8>>i) != 0 {
				t.ColorModel += string(c)
			}
		}
	}
	if h.HasAlpha() {
		t.AlphaMode = "Straight"
		if h.AlphaMode == 0 {
			t.AlphaMode = "Premultiplied"
		}
	}
	m.Technical = t
}
