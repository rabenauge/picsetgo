// Package sct reads Scitex CT image names and technical metadata.
package sct

import (
	"context"
	"io"

	"github.com/rabenauge/picsetgo/internal/sctfile"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/streamio"
)

type Header = sctfile.Header
type Adapter struct{}

func (Adapter) Capabilities() metadata.Capabilities {
	return metadata.Capabilities{
		Format: "sct", CanRead: true, SupportsRawMetadata: true, SupportedStandards: []string{"Scitex CT"},
		Fields: map[metadata.Field]metadata.FieldCapabilities{metadata.Title: {Read: true}},
	}.Describe()
}

func (Adapter) Read(ctx context.Context, r io.Reader) (*metadata.Metadata, error) {
	if r == nil {
		return nil, io.ErrUnexpectedEOF
	}
	b := make([]byte, sctfile.HeaderSize)
	if _, err := io.ReadFull(streamio.WithContext(ctx, r), b); err != nil {
		return nil, err
	}
	h, err := sctfile.Parse(b)
	if err != nil {
		return nil, err
	}
	m := &metadata.Metadata{Format: "sct", Native: []metadata.NativeBlock{{Standard: "Scitex CT", Name: "Header", Data: b}}}
	Apply(m, h)
	return m.WithDetails(), ctx.Err()
}

// Apply maps the source header to normalized metadata.
func Apply(m *metadata.Metadata, h Header) {
	m.Width, m.Height = h.Width, h.Height
	if h.Name != "" {
		m.Fields = metadata.Fields{metadata.Title: {h.Name}}
		m.FieldSources.Record("Scitex CT", "Name", m.Fields)
	}
	t := &metadata.TechnicalMetadata{
		Compression: "None", ByteOrder: "big", Lossless: new(true), HasAlpha: new(false),
		ColorModel: map[int]string{1: "Grayscale", 3: "RGB", 4: "CMYK"}[h.Channels],
	}
	t.SetChannels(h.Channels, 8)
	m.Technical = t
}
