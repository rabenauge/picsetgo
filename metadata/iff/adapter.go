// Package iff reads and losslessly rewrites metadata in EA IFF bitmap and
// ANIM files. Register [Adapter] under "iff". Global fields refer to the
// outer FORM, except for the global pixel aspect ratio in the first bitmap
// header. Zero-based frame indices count direct ILBM FORM children of an
// ANIM. Frame timing uses ANHD ticks. Edits also update absolute start times.
//
// NAME, AUTH and (c) are single properties. ANNO may repeat. Normalized
// values use printable ASCII and LF. TEXT has no descriptive-field mapping
// in these FORM types and is exposed as native data. See the EA IFF 85
// specification, “Strings, String Chunks, and String Properties”.
package iff

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/dimensions"
)

// Adapter operates on IFF chunk envelopes and does not decode pixel data.
type Adapter struct{}

var chunkIDs = map[metadata.Field]string{
	metadata.Title: "NAME", metadata.Authors: "AUTH",
	metadata.Copyright: "(c) ", metadata.Comments: "ANNO",
}

func (Adapter) Capabilities() metadata.Capabilities {
	fields := make(map[metadata.Field]metadata.FieldCapabilities, len(chunkIDs))
	for field := range chunkIDs {
		multiple := field == metadata.Comments
		fields[field] = metadata.FieldCapabilities{Read: true, Set: true, Add: multiple, Multiple: multiple, Remove: true}
	}
	fields[metadata.FrameDuration] = metadata.FieldCapabilities{Read: true, Set: true}
	fields[metadata.PixelAspectRatio] = metadata.FieldCapabilities{Read: true, Set: true}
	return metadata.Capabilities{Format: "iff", SupportedStandards: []string{"IFF"}, SupportsRawMetadata: true, SupportsUnicode: false, CanRead: true, CanRewriteLosslessly: true, CanSanitize: true, SupportsFrameMetadata: true, Fields: fields}.Describe()
}

func validText[T ~string | ~[]byte](text T) bool {
	for i := 0; i < len(text); i++ {
		b := text[i]
		if b != '\n' && (b < ' ' || b > '~') {
			return false
		}
	}
	return true
}

func (a Adapter) ValidatePatch(p metadata.Patch) error {
	if err := a.Capabilities().Validate(p); err != nil {
		return err
	}
	var total int64
	var count int
	for _, change := range p {
		if change.Field == metadata.PixelAspectRatio {
			if change.Frame != nil {
				return fmt.Errorf("%w: IFF pixelAspectRatio is global", metadata.ErrUnsupported)
			}
			if _, _, ok := dimensions.Parse(change.Values[0], 8); !ok {
				return fmt.Errorf("%w: IFF pixelAspectRatio requires width:height in 1..255", metadata.ErrInvalidPatch)
			}
			continue
		}
		for _, value := range change.Values {
			if change.Field != metadata.Comments && len(value) > 255 {
				return fmt.Errorf("%w: IFF %s property exceeds 255 bytes", metadata.ErrInvalidPatch, change.Field)
			}
			count++
			total += 8 + int64(len(value)) + int64(len(value)%2)
			if count > maxChunks || total > imagelimit.MaxBytes {
				return fmt.Errorf("%w: IFF text patch exceeds resource limit", metadata.ErrInvalidPatch)
			}
			if !validText(value) {
				return fmt.Errorf("%w: IFF %s requires printable ASCII or LF", metadata.ErrInvalidPatch, change.Field)
			}
		}
	}
	return nil
}

func (Adapter) Read(ctx context.Context, src io.Reader) (*metadata.Metadata, error) {
	d, err := parse(ctx, src)
	if err != nil {
		return nil, err
	}
	m := &metadata.Metadata{Technical: &metadata.TechnicalMetadata{ByteOrder: "big", FileSize: int64(d.size)}, Format: "iff", Variant: strings.TrimRight(string(d.root.header[8:12]), " "), Fields: metadata.Fields{}}
	if err := readFields(ctx, m, &d.root, m.Fields, nil); err != nil {
		return nil, err
	}
	if err := d.playback(m); err != nil {
		return nil, err
	}
	return m.WithDetails(), ctx.Err()
}

func readFields(ctx context.Context, m *metadata.Metadata, g *group, fields metadata.Fields, frame *int) error {
	var sources metadata.FieldSources
	primary := (frame == nil && m.Variant != "ANIM") || (frame != nil && *frame == 0)
	var mode uint32
	for _, c := range g.chunks {
		if err := ctx.Err(); err != nil {
			return err
		}
		if c.frame != nil {
			index := len(m.FrameFields)
			local := metadata.Fields{}
			m.FrameFields = append(m.FrameFields, local)
			if err := readFields(ctx, m, c.frame, local, &index); err != nil {
				return err
			}
			continue
		}
		id, data := c.id(), c.data()
		var field metadata.Field
		switch id {
		case "NAME":
			field = metadata.Title
		case "AUTH":
			field = metadata.Authors
		case "(c) ":
			field = metadata.Copyright
		case "ANNO":
			field = metadata.Comments
		case "BMHD":
			if primary {
				m.Width, m.Height = int(binary.BigEndian.Uint16(data)), int(binary.BigEndian.Uint16(data[2:]))
				t := m.Technical
				t.BitsPerPixel = int(data[8])
				t.Compression = map[byte]string{0: "None", 1: "ByteRun1", 2: "Vertical RLE"}[data[10]]
				if t.Compression != "" {
					t.Lossless = new(true)
				}
				if data[9] <= 2 {
					t.HasAlpha = new(data[9] != 0)
				}
				if data[8] == 24 {
					t.SetChannels(3, 8)
					t.ColorModel = "RGB"
				}
				if data[14] != 0 && data[15] != 0 {
					m.Fields[metadata.PixelAspectRatio] = []string{fmt.Sprintf("%d:%d", data[14], data[15])}
				}
			}
		case "CMAP":
			if (frame == nil || *frame == 0) && len(data)%3 == 0 {
				m.Technical.PaletteSize = len(data) / 3
			}
		case "CAMG":
			if primary && len(data) == 4 {
				mode = binary.BigEndian.Uint32(data)
				m.Technical.Interlaced = new(mode&4 != 0)
			}
		case "TEXT", "GRAB", "CRNG", "CCRT", "DRNG", "PCHG", "SHAM", "CTBL", "ANHD", "DPAN":
			// Retain the native technical or unmapped text chunk.
		default:
			continue
		}
		m.Native = append(m.Native, metadata.NativeBlock{Standard: "IFF", Name: id, Data: bytes.Clone(data), Frame: frame})
		if field == "" {
			continue
		}
		if field != metadata.Comments {
			// Later property assignments override earlier values in this scope.
			delete(fields, field)
		}
		if !validText(data) {
			m.Warnings = append(m.Warnings, fmt.Sprintf("IFF %s contains text outside printable ASCII and LF", id))
			continue
		}
		value := string(data)
		fields[field] = append(fields[field], value)
		if field != metadata.Comments {
			i := len(m.Native) - 1
			sources.RecordBlock(i, m.Native[i], metadata.Fields{field: {value}})
		}
	}
	for _, list := range sources {
		slices.Reverse(list) // The last property wins.
	}
	sources.Record("IFF", "ANNO", metadata.Fields{metadata.Comments: fields[metadata.Comments]})
	if frame == nil {
		sources.Record("IFF", "BMHD", metadata.Fields{metadata.PixelAspectRatio: m.Fields[metadata.PixelAspectRatio]})
		m.FieldSources = sources
	} else if len(sources) > 0 {
		if m.FrameSources == nil {
			m.FrameSources = make(map[int]metadata.FieldSources)
		}
		m.FrameSources[*frame] = sources
	}
	if t := m.Technical; primary && t.BitsPerPixel >= 1 && t.BitsPerPixel <= 8 {
		t.SetChannels(1, t.BitsPerPixel)
		t.ColorModel = "Indexed"
		if m.Variant != "PBM" {
			switch {
			case mode&0x800 != 0 && (t.BitDepth == 6 || t.BitDepth == 8):
				t.ColorModel = fmt.Sprintf("HAM%d", t.BitDepth)
			case mode&0x80 != 0 && t.BitDepth == 6:
				t.ColorModel = "EHB"
			}
		}
	}
	return nil
}

func (a Adapter) Rewrite(ctx context.Context, src io.Reader, dst io.Writer, p metadata.Patch) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := a.ValidatePatch(p); err != nil {
		return err
	}
	d, err := parse(ctx, src)
	if err != nil {
		return err
	}
	p, err = d.editPlayback(p)
	if err != nil {
		return err
	}
	for _, change := range p {
		if err := ctx.Err(); err != nil {
			return err
		}
		g := &d.root
		if change.Frame != nil {
			index := *change.Frame
			if index >= len(d.frames) {
				return fmt.Errorf("%w: IFF frame index %d out of range", metadata.ErrInvalidPatch, index)
			}
			g = d.frames[index]
		}
		if change.Field == metadata.PixelAspectRatio {
			if len(d.frames) > 0 {
				g = d.frames[0]
			}
			x, y, _ := dimensions.Parse(change.Values[0], 8)
			found := false
			for _, chunk := range g.chunks {
				if chunk.id() == "BMHD" {
					chunk.data()[14], chunk.data()[15] = byte(x), byte(y)
					found = true
				}
			}
			if !found {
				return fmt.Errorf("%w: IFF scope has no bitmap header", metadata.ErrUnsupported)
			}
			continue
		}
		before := len(g.chunks)
		g.apply(change)
		d.count += len(g.chunks) - before
		if d.count > maxChunks {
			return fmt.Errorf("%w: rewritten IFF exceeds chunk limit", metadata.ErrInvalidPatch)
		}
	}
	return d.root.write(ctx, dst)
}

func (g *group) apply(change metadata.Change) {
	id := chunkIDs[change.Field]
	matches := func(c chunk) bool { return c.id() == id }
	if change.Op == metadata.Remove {
		g.chunks = slices.DeleteFunc(g.chunks, matches)
		return
	}
	// New values follow the last matching chunk. For a new field insert
	// before the raster or first frame, so sequential IFF readers see it.
	firstPayload, lastMatch := len(g.chunks), -1
	for i, c := range g.chunks {
		if matches(c) {
			lastMatch = i
		}
		if firstPayload == len(g.chunks) && (c.frame != nil || c.id() == "BODY" || c.id() == "ABIT" || c.id() == "DLTA") {
			firstPayload = i
		}
	}
	insertAt := firstPayload
	if lastMatch >= 0 {
		insertAt = lastMatch + 1
	}
	values := change.Values
	out := make([]chunk, 0, len(g.chunks)+len(values))
	for i := 0; i <= len(g.chunks); i++ {
		if i == insertAt {
			for _, value := range values {
				out = append(out, textChunk(id, value, chunk{}))
			}
			values = nil
		}
		if i == len(g.chunks) {
			break
		}
		c := g.chunks[i]
		if change.Op == metadata.Set && matches(c) {
			if len(values) == 0 {
				continue
			}
			c = textChunk(id, values[0], c)
			values = values[1:]
		}
		out = append(out, c)
	}
	g.chunks = out
}

func textChunk(id, value string, previous chunk) chunk {
	if previous.raw != nil && string(previous.data()) == value {
		return previous
	}
	raw := make([]byte, 8+len(value)+len(value)%2)
	copy(raw, id)
	binary.BigEndian.PutUint32(raw[4:8], uint32(len(value)))
	copy(raw[8:], value)
	if len(value)%2 != 0 && previous.raw != nil && len(previous.data())%2 != 0 {
		raw[len(raw)-1] = previous.raw[len(previous.raw)-1]
	}
	return chunk{raw: raw}
}

// Sanitize removes text from the outer FORM and all direct ANIM frames.
func (Adapter) Sanitize(ctx context.Context, src io.Reader, dst io.Writer, p metadata.Privacy) error {
	if err := p.Validate(); err != nil {
		return err
	}
	d, err := parse(ctx, src)
	if err != nil {
		return err
	}
	for _, g := range append([]*group{&d.root}, d.frames...) {
		g.chunks = slices.DeleteFunc(g.chunks, func(c chunk) bool {
			switch c.id() {
			case "AUTH":
				return p.Removes(metadata.RemovePersonalData)
			case "(c) ":
				return p.Removes(metadata.RemovePersonalData) && p&metadata.KeepCopyright == 0
			case "ANNO", "TEXT":
				return p.Removes(metadata.RemoveComments)
			case "NAME":
				return p.Removes(metadata.StripMetadata)
			case "HIST":
				return p.Removes(metadata.RemoveHistory)
			case "TINY":
				return p.Removes(metadata.RemoveThumbnails)
			case "DPI ":
				return p.Removes(metadata.StripMetadata)
			}
			return false
		})
	}
	return d.root.write(ctx, dst)
}
