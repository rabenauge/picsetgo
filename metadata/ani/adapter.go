// Package ani reads Windows animated cursor metadata and changes playback
// step rates without decoding or rewriting the embedded ICO or CUR images.
package ani

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"io"

	"github.com/rabenauge/picsetgo/internal/anifile"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/winicon"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/animation"
	"github.com/rabenauge/picsetgo/metadata/internal/streamio"
)

// Adapter addresses playback steps, including repeated uses of one icon.
type Adapter struct{}

func (Adapter) Capabilities() metadata.Capabilities {
	return metadata.Capabilities{Format: "ani", CanRead: true, CanRewriteLosslessly: true, SupportsFrameMetadata: true, SupportsRawMetadata: true,
		SupportedStandards: []string{"RIFF ACON"}, Fields: map[metadata.Field]metadata.FieldCapabilities{metadata.FrameDuration: {Read: true, Set: true}},
	}.Describe()
}

func open(ctx context.Context, r io.Reader) ([]byte, *anifile.File, error) {
	b, err := streamio.ReadAll(ctx, r)
	if err != nil {
		return nil, nil, err
	}
	f, err := anifile.Parse(b)
	return b, f, err
}

func (Adapter) Read(ctx context.Context, r io.Reader) (*metadata.Metadata, error) {
	b, f, err := open(ctx, r)
	if err != nil {
		return nil, err
	}
	m := &metadata.Metadata{Format: "ani", Variant: "ACON", Technical: &metadata.TechnicalMetadata{ByteOrder: "little", FileSize: int64(len(b))}}
	sources := make([]metadata.AnimationFrameMetadata, len(f.Icons))
	for i, icon := range f.Icons {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		cfg, spot, err := winicon.Inspect(icon)
		if err != nil {
			return nil, fmt.Errorf("ani: icon %d: %w", i, err)
		}
		sources[i] = metadata.AnimationFrameMetadata{Width: cfg.Width, Height: cfg.Height, TimeBase: 60, SourceIndex: new(i)}
		if spot != nil {
			sources[i].Hotspot = &metadata.FrameOffset{X: spot.X, Y: spot.Y}
		}
	}
	a := &metadata.AnimationMetadata{LoopMode: "infinite", FrameOffsets: make([]metadata.FrameOffset, len(f.Sequence))}
	for i, index := range f.Sequence {
		frame := sources[index]
		frame.Ticks = f.Rates[i]
		a.FrameMetadata = append(a.FrameMetadata, frame)
		m.Width, m.Height = max(m.Width, frame.Width), max(m.Height, frame.Height)
	}
	for _, block := range []struct {
		name string
		data []byte
	}{{"anih", f.Header}, {"rate", f.RateTable}, {"seq ", f.SequenceTable}} {
		if block.data != nil {
			m.Native = append(m.Native, metadata.NativeBlock{Standard: "RIFF ACON", Name: block.name, Data: bytes.Clone(block.data)})
		}
	}
	animation.Finish(m, a)
	return m.WithDetails(), ctx.Err()
}

func (a Adapter) Rewrite(ctx context.Context, r io.Reader, w io.Writer, p metadata.Patch) error {
	if err := a.Capabilities().Validate(p); err != nil {
		return err
	}
	data, f, err := open(ctx, r)
	if err != nil {
		return err
	}
	e, err := animation.Split(p, "ani", len(f.Sequence))
	if err != nil {
		return err
	}
	if len(e.Frames) == 0 {
		return streamio.Write(ctx, w, data)
	}
	for i, t := range e.Frames {
		f.Rates[i] = t.Ticks
	}
	le := binary.LittleEndian
	if f.RateTable != nil {
		for i, n := range f.Rates {
			le.PutUint32(f.RateTable[4*i:], n)
		}
		return streamio.Write(ctx, w, data)
	}
	// A uniform sequence needs only the default rate. Otherwise insert a
	// table immediately after anih, keeping all other chunks and trailing bytes.
	uniform := true
	for _, n := range f.Rates {
		if n != f.Rates[0] {
			uniform = false
			break
		}
	}
	if uniform {
		le.PutUint32(f.Header[28:], f.Rates[0])
		return streamio.Write(ctx, w, data)
	}
	table := le.AppendUint32([]byte("rate"), uint32(4*len(f.Rates)))
	for _, n := range f.Rates {
		table = le.AppendUint32(table, n)
	}
	if len(table) > imagelimit.MaxBytes-len(data) {
		return imagelimit.ErrInputTooLarge
	}
	le.PutUint32(data[4:], le.Uint32(data[4:])+uint32(len(table)))
	for _, part := range [][]byte{data[:f.HeaderEnd], table, data[f.HeaderEnd:]} {
		if err := streamio.Write(ctx, w, part); err != nil {
			return err
		}
	}
	return nil
}
