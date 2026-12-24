// Package netpbm reads NetPBM header metadata without decoding samples.
package netpbm

import (
	"context"
	"io"
	"math/bits"
	"strings"

	"github.com/rabenauge/picsetgo/formats/netpbm"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/netpbminfo"
	"github.com/rabenauge/picsetgo/metadata/internal/streamio"
)

// Adapter reads the stored sample layout and ordered header comments.
type Adapter struct{}

func (Adapter) Capabilities() metadata.Capabilities {
	return metadata.Capabilities{
		Format: "netpbm", CanRead: true, SupportsUnicode: true, SupportedStandards: []string{"NetPBM"},
		Fields: map[metadata.Field]metadata.FieldCapabilities{metadata.Comments: {Read: true, Multiple: true}},
	}.Describe()
}

func (Adapter) Read(ctx context.Context, src io.Reader) (*metadata.Metadata, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if src == nil {
		return nil, io.ErrUnexpectedEOF
	}
	h, comments, err := netpbm.ReadHeader(streamio.WithContext(ctx, src))
	if err != nil {
		return nil, err
	}
	m := &metadata.Metadata{Format: "netpbm", Variant: h.Magic(), Width: h.Width, Height: h.Height, Fields: metadata.Fields{}}
	if h.SampleType == "uint" {
		t := &metadata.TechnicalMetadata{Compression: "None", HasAlpha: new(strings.HasSuffix(h.ChannelModel, "-alpha"))}
		t.SetChannels(h.Channels, bits.Len(uint(h.MaxSampleValue)))
		switch h.ChannelModel {
		case "rgb", "rgb-alpha":
			t.ColorModel = "RGB"
		case "grayscale", "grayscale-alpha", "black-and-white", "black-and-white-alpha":
			t.ColorModel = "Grayscale"
		}
		if h.ModeID != "plain" && h.MaxSampleValue > 255 {
			t.ByteOrder = "big"
		}
		m.Technical = t
		m.HDR = &metadata.HDRMetadata{SampleType: metadata.SampleInteger}
	} else {
		netpbminfo.FloatMap(m, h.ByteOrder, h.ScaleFactor)
	}
	netpbminfo.Comments(m, comments)
	m.FieldSources.Record("NetPBM", "Comment", m.Fields)
	return m.WithDetails(), ctx.Err()
}
