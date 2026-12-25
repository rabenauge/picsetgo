// Package ser reads SER observation headers and frame timestamps.
package ser

import (
	"bytes"
	"context"
	"io"

	"github.com/rabenauge/picsetgo/internal/serfile"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/streamio"
)

type Adapter struct{ Frame int }

func (Adapter) ForEntry(i int) metadata.CapabilityProvider { return Adapter{Frame: i} }

func (Adapter) Capabilities() metadata.Capabilities {
	return metadata.Capabilities{
		Format: "ser", CanRead: true, SupportsRawMetadata: true, SupportedStandards: []string{"SER"},
		Fields: map[metadata.Field]metadata.FieldCapabilities{
			metadata.Authors:     {Read: true},
			metadata.CameraModel: {Read: true},
		},
	}.Describe()
}

func Apply(m *metadata.Metadata, s metadata.SERMetadata) {
	m.SER = &s
	m.Variant = s.Layout
	m.Fields = metadata.Fields{}
	if s.Observer != "" {
		m.Fields[metadata.Authors] = []string{s.Observer}
	}
	if s.Instrument != "" {
		m.Fields[metadata.CameraModel] = []string{s.Instrument}
	}
	m.Technical = &metadata.TechnicalMetadata{ByteOrder: s.ByteOrder, ColorModel: s.Layout, Compression: "None", Lossless: new(true), HasAlpha: new(false)}
	channels := 1
	if s.ColorID >= 100 {
		channels = 3
	}
	m.Technical.SetChannels(channels, s.Depth)
	m.Animation = &metadata.AnimationMetadata{FrameCount: s.Frames, CanvasWidth: m.Width, CanvasHeight: m.Height}
}

func (a Adapter) Read(ctx context.Context, src io.Reader) (*metadata.Metadata, error) {
	if src == nil {
		return nil, io.ErrUnexpectedEOF
	}
	r := streamio.WithContext(ctx, src)
	h, err := serfile.Parse(r)
	if err != nil {
		return nil, err
	}
	if a.Frame < 0 || a.Frame >= h.Frames {
		return nil, metadata.ErrUnsupported
	}
	if s, ok := src.(interface {
		io.Seeker
		io.ReaderAt
	}); ok {
		pos, err := s.Seek(0, io.SeekCurrent)
		if err != nil {
			return nil, err
		}
		end, err := s.Seek(0, io.SeekEnd)
		if err != nil {
			return nil, err
		}
		start := pos - serfile.HeaderSize
		if err = h.ReadTrailer(io.NewSectionReader(s, start, end-start), end-start); err != nil {
			return nil, err
		}
	} else {
		if _, err = io.CopyN(io.Discard, r, h.End()-serfile.HeaderSize); err != nil {
			return nil, err
		}
		tail, err := io.ReadAll(io.LimitReader(r, int64(8*h.Frames+1)))
		if err != nil {
			return nil, err
		}
		if len(tail) != 0 && len(tail) != 8*h.Frames {
			return nil, io.ErrUnexpectedEOF
		}
		h.Trailer = tail
	}
	m := &metadata.Metadata{Format: "ser", Width: h.Width, Height: h.Height}
	Apply(m, metadata.SERMetadata(h.At(a.Frame)))
	m.Native = []metadata.NativeBlock{{Standard: "SER", Name: "Header", Data: bytes.Clone(h.Raw[:])}}
	if len(h.Trailer) > 0 {
		m.Native = append(m.Native, metadata.NativeBlock{Standard: "SER", Name: "Timestamps", Data: h.Trailer})
	}
	for i := range h.Frames {
		ticks := h.Ticks(i)
		f := metadata.AnimationFrameMetadata{Width: h.Width, Height: h.Height, Ticks: ticks, TimeBase: serfile.TimeBase}
		ms := float64(ticks) / 10000
		m.Animation.FrameMetadata = append(m.Animation.FrameMetadata, f)
		m.Animation.FrameDurations = append(m.Animation.FrameDurations, ms)
		m.Animation.Duration += ms
	}
	return m.WithDetails(), ctx.Err()
}
