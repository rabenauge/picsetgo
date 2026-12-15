// Package gif reads GIF87a and GIF89a metadata under the registry key "gif".
// [Adapter] reports palette and transparency information and edits textual
// Comment Extensions, frame delays, loop count and the pixel aspect ratio.
// All comments belong to the document, including those between frames.
package gif

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"slices"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/dimensions"
	"github.com/rabenauge/picsetgo/metadata/internal/streamio"
)

// Adapter treats each textual Comment Extension as one document-level value.
// Comments with non-text bytes remain available in Native and survive edits.
type Adapter struct{}

func (Adapter) Capabilities() metadata.Capabilities {
	return metadata.Capabilities{Format: "gif", SupportsFrameMetadata: true, SupportedStandards: []string{"GIF"}, SupportsRawMetadata: true, SupportsUnicode: false, CanRead: true, CanRewriteLosslessly: true, CanSanitize: true,
		Fields: map[metadata.Field]metadata.FieldCapabilities{
			metadata.FrameDuration:    {Read: true, Set: true},
			metadata.LoopCount:        {Read: true, Set: true},
			metadata.PixelAspectRatio: {Read: true, Set: true, Remove: true},
			metadata.Comments:         {Read: true, Set: true, Add: true, Remove: true, Multiple: true},
		},
	}.Describe()
}

// GIF89a encodes physical width/height as (byte+15)/64. Zero is unknown.
func aspectByte(value string) (byte, bool) {
	x, y, ok := dimensions.Parse(value, 32)
	n := uint64(x) * 64
	if !ok || n%uint64(y) != 0 {
		return 0, false
	}
	n /= uint64(y)
	return byte(n - 15), n >= 16 && n <= 270
}

func commentText(b []byte) bool {
	for _, c := range b {
		if (c < 0x20 || c > 0x7e) && c != '\t' && c != '\r' && c != '\n' {
			return false
		}
	}
	return true
}

func (a Adapter) ValidatePatch(p metadata.Patch) error {
	if len(p) > maxComments {
		return fmt.Errorf("%w: too many GIF comment operations", metadata.ErrInvalidPatch)
	}
	count, size := 0, 0
	for _, c := range p {
		if len(c.Values) > maxComments-count {
			return fmt.Errorf("%w: too many GIF comment values", metadata.ErrInvalidPatch)
		}
		count += len(c.Values)
		for _, v := range c.Values {
			if len(v) > maxCommentBytes-size {
				return fmt.Errorf("%w: GIF patch exceeds comment byte limit", metadata.ErrInvalidPatch)
			}
			if c.Field == metadata.PixelAspectRatio {
				if _, ok := aspectByte(v); !ok {
					return fmt.Errorf("%w: GIF aspect ratio must be exactly representable in 1/64 steps", metadata.ErrInvalidPatch)
				}
				continue
			}
			if !commentText([]byte(v)) {
				return fmt.Errorf("%w: GIF comments require printable ASCII, tab, CR or LF", metadata.ErrInvalidPatch)
			}
			size += len(v)
		}
	}
	return a.Capabilities().Validate(p)
}

func open(ctx context.Context, src io.Reader) ([]byte, *document, error) {
	b, err := streamio.ReadAll(ctx, src)
	if err != nil {
		return nil, nil, err
	}
	d, err := parse(ctx, b)
	return b, d, err
}

func (Adapter) Read(ctx context.Context, src io.Reader) (*metadata.Metadata, error) {
	data, d, err := open(ctx, src)
	if err != nil {
		return nil, err
	}
	m := &metadata.Metadata{Format: "gif", Variant: d.version, Width: d.width, Height: d.height, Fields: metadata.Fields{}}
	m.Technical = &metadata.TechnicalMetadata{FileSize: int64(len(data)), FormatVersion: d.version, ColorModel: "Indexed", ByteOrder: "little", Compression: "LZW", Lossless: new(true), HasAlpha: new(d.transparent), Interlaced: new(d.interlaced)}
	if data[10]&0x80 != 0 {
		depth := 1 + int(data[10]&7)
		m.Technical.PaletteSize = 1 << depth
		m.Technical.SetChannels(1, depth)
	}
	if data[12] != 0 {
		x, y := int(data[12])+15, 64
		for x%2 == 0 && y > 1 {
			x /= 2
			y /= 2
		}
		m.Fields[metadata.PixelAspectRatio] = []string{fmt.Sprintf("%d:%d", x, y)}
	}
	opaque := 0
	for _, b := range d.comments {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		m.Native = append(m.Native, metadata.NativeBlock{Standard: "GIF", Name: "Comment", Data: bytes.Clone(b.data)})
		if commentText(b.data) {
			m.Fields[metadata.Comments] = append(m.Fields[metadata.Comments], string(b.data))
		} else {
			opaque++
		}
	}
	if opaque != 0 {
		m.Warnings = append(m.Warnings, fmt.Sprintf("GIF: %d non-text comment extension(s) available as native data", opaque))
	}
	m.FieldSources.Record("GIF", "Comment", metadata.Fields{metadata.Comments: m.Fields[metadata.Comments]})
	m.FieldSources.Record("GIF", "Logical Screen Descriptor", metadata.Fields{metadata.PixelAspectRatio: m.Fields[metadata.PixelAspectRatio]})
	d.playback(m, data)
	return m.WithDetails(), ctx.Err()
}

// One logical comment may occupy several 255-byte data sub-blocks.
// A zero-length terminator alone represents an explicitly empty comment.
func encodeComment(value string) []byte {
	b := make([]byte, 0, 3+len(value)+(len(value)+254)/255)
	b = append(b, 0x21, 0xfe)
	for len(value) > 0 {
		n := min(len(value), 255)
		b = append(b, byte(n))
		b = append(b, value[:n]...)
		value = value[n:]
	}
	return append(b, 0)
}

func (a Adapter) Rewrite(ctx context.Context, src io.Reader, dst io.Writer, p metadata.Patch) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := a.ValidatePatch(p); err != nil {
		return err
	}
	data, d, err := open(ctx, src)
	if err != nil {
		return err
	}
	if len(p) == 0 {
		return streamio.Write(ctx, dst, data)
	}
	data, p, moved, err := d.editPlayback(data, p)
	if err != nil {
		return err
	}
	if len(p) == 0 {
		return streamio.Write(ctx, dst, data)
	}
	if moved {
		d, err = parse(ctx, data)
		if err != nil {
			return err
		}
	}
	for _, c := range p {
		if c.Field == metadata.PixelAspectRatio {
			data[12] = 0
			if c.Op == metadata.Set {
				data[12], _ = aspectByte(c.Values[0])
			}
		}
	}
	var editable []commentBlock
	var old []string
	opaqueBytes := 0
	for _, c := range d.comments {
		if err := ctx.Err(); err != nil {
			return err
		}
		if commentText(c.data) {
			editable = append(editable, c)
			old = append(old, string(c.data))
		} else {
			opaqueBytes += len(c.data)
		}
	}
	fields, err := a.Capabilities().Apply(metadata.Fields{metadata.Comments: old}, p)
	if err != nil {
		return err
	}
	next := fields[metadata.Comments]
	if slices.Equal(old, next) {
		return streamio.Write(ctx, dst, data)
	}
	count := len(d.comments) - len(editable) + len(next)
	if count > maxComments {
		return fmt.Errorf("%w: rewritten GIF exceeds comment count limit", metadata.ErrUnsupported)
	}
	size := opaqueBytes
	for _, v := range next {
		if len(v) > maxCommentBytes-size {
			return fmt.Errorf("%w: rewritten GIF exceeds comment byte limit", metadata.ErrUnsupported)
		}
		size += len(v)
	}

	// Copy unchanged spans as-is. Replacements stay at the original positions,
	// even between a graphic control extension and its target rendering block.
	header := data[:6]
	if count != 0 && d.version == "GIF87a" {
		header = []byte("GIF89a")
	}
	parts := [][]byte{header}
	pos := 6
	for i, c := range editable {
		if i < len(next) && next[i] == old[i] {
			continue
		}
		parts = append(parts, data[pos:c.start])
		if i < len(next) {
			parts = append(parts, encodeComment(next[i]))
		}
		pos = c.end
	}
	if len(next) > len(editable) {
		// Readers commonly collect comments before decoding an image. With
		// existing comments, append beside the last one to preserve their order.
		insertAt := d.headerEnd
		if len(editable) > 0 {
			insertAt = editable[len(editable)-1].end
		}
		parts = append(parts, data[pos:insertAt])
		for _, value := range next[len(editable):] {
			parts = append(parts, encodeComment(value))
		}
		pos = insertAt
	}
	parts = append(parts, data[pos:]) // Includes any opaque bytes after the trailer.
	total := 0
	for _, part := range parts {
		if len(part) > imagelimit.MaxBytes-total {
			return fmt.Errorf("%w: rewritten GIF exceeds file size limit", metadata.ErrUnsupported)
		}
		total += len(part)
	}
	for _, part := range parts {
		if err := streamio.Write(ctx, dst, part); err != nil {
			return err
		}
	}
	return nil
}

// Sanitize handles all comment blocks, including non-text comments. Preserve
// rendering extensions and animation loop controls when stripping metadata.
func (Adapter) Sanitize(ctx context.Context, src io.Reader, dst io.Writer, p metadata.Privacy) error {
	if err := p.Validate(); err != nil {
		return err
	}
	data, err := streamio.ReadAll(ctx, src)
	if err != nil {
		return err
	}
	var out bytes.Buffer
	pos := 0
	d, err := scan(ctx, data, func(start, end int) error {
		raw := data[start:end]
		switch raw[1] {
		case 0xfe:
			if !p.Removes(metadata.RemoveComments) {
				return nil
			}
		case 0xf9, 1:
			return nil
		case 0xff:
			name := string(raw[3 : 3+int(raw[2])])
			if name == "NETSCAPE2.0" || name == "ANIMEXTS1.0" || name == "ICCRGBG1012" {
				return nil
			}
			if name == "XMP DataXMP" && (!p.Removes(metadata.StripMetadata) || p&metadata.KeepCopyright != 0) {
				return fmt.Errorf("%w: selective GIF XMP cleanup", metadata.ErrUnsupported)
			}
			if !p.Removes(metadata.StripMetadata) {
				return nil
			}
		default:
			if !p.Removes(metadata.StripMetadata) {
				return nil
			}
		}
		out.Write(data[pos:start])
		pos = end
		return nil
	})
	if err != nil {
		return err
	}
	if p.Removes(metadata.StripMetadata) {
		data = data[:d.end]
	}
	out.Write(data[pos:])
	return streamio.Write(ctx, dst, out.Bytes())
}
