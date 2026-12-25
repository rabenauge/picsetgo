// Package jpegls reads JPEG-LS frame information and comments before the first scan.
package jpegls

import (
	"context"
	"fmt"
	"io"
	"slices"

	"github.com/rabenauge/picsetgo/internal/jlsfile"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/streamio"
)

type Header = jlsfile.Header
type Adapter struct{}

func (Adapter) Capabilities() metadata.Capabilities {
	return metadata.Capabilities{
		Format: "jpegls", CanRead: true, SupportedStandards: []string{"JPEG-LS"},
		Fields: map[metadata.Field]metadata.FieldCapabilities{metadata.Comments: {Read: true}},
	}.Describe()
}

func (Adapter) Read(ctx context.Context, r io.Reader) (*metadata.Metadata, error) {
	if r == nil {
		return nil, io.ErrUnexpectedEOF
	}
	s, err := jlsfile.Read(streamio.WithContext(ctx, r))
	if err != nil {
		return nil, err
	}
	m := &metadata.Metadata{Format: "jpegls"}
	Apply(m, s.Header)
	return m.WithDetails(), ctx.Err()
}

// Apply maps the source header to normalized metadata.
func Apply(m *metadata.Metadata, h Header) {
	m.Width, m.Height = h.Width, h.Height
	if len(h.Comments) > 0 {
		m.Fields = metadata.Fields{metadata.Comments: slices.Clone(h.Comments)}
		m.FieldSources.Record("JPEG-LS", "COM", m.Fields)
	}
	t := &metadata.TechnicalMetadata{
		Compression: fmt.Sprintf("JPEG-LS (NEAR=%d)", h.Near), ByteOrder: "big", Lossless: new(h.Near == 0), HasAlpha: new(false),
		ColorModel: "RGB",
	}
	if h.Channels == 1 {
		t.ColorModel = "Grayscale"
	}
	t.SetChannels(h.Channels, h.Precision)
	m.Technical = t
}
