// Package png reads and rewrites PNG descriptive text without decoding pixels.
// Register Adapter{} with a metadata.Registry under the format name "png".
//
// Each unlocalized text chunk supplies one value. Localized iTXt chunks (with
// a language tag or translated keyword) and custom keywords without a mapping
// are available as native blocks. Edits preserve those chunks byte for byte.
// Newly supplied text uses uncompressed UTF-8 iTXt with an unspecified language.
package png

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"io"
	"strings"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/streamio"
)

const (
	maxTextBytes  = 16 << 20 // applies separately to stored and inflated text payloads
	maxTextChunks = 16 << 10
)

var mappings = [...]struct {
	field   metadata.Field
	keyword string
}{
	{metadata.Title, "Title"},
	{metadata.Authors, "Author"},
	{metadata.Comments, "Comment"},
	{metadata.Copyright, "Copyright"},
	{metadata.Description, "Description"},
	{metadata.Software, "Software"},
	{metadata.Keywords, "Keywords"}, // Custom keyword. Every chunk is one literal value.
}

// Adapter implements the PNG text reader and lossless writer.
type Adapter struct{}

func (Adapter) Capabilities() metadata.Capabilities {
	fields := make(map[metadata.Field]metadata.FieldCapabilities, len(mappings))
	for _, m := range mappings {
		fields[m.field] = metadata.FieldCapabilities{Read: true, Set: true, Add: true, Remove: true, Multiple: true}
	}
	return metadata.Capabilities{Format: "png", CanRead: true, CanRewriteLosslessly: true, Fields: fields}
}

func (a Adapter) ValidatePatch(p metadata.Patch) error {
	if len(p) > maxTextChunks {
		return fmt.Errorf("%w: too many PNG edits", metadata.ErrInvalidPatch)
	}
	count, size := 0, 0
	for _, c := range p {
		if len(c.Values) > maxTextChunks-count {
			return fmt.Errorf("%w: too many PNG text values", metadata.ErrInvalidPatch)
		}
		count += len(c.Values)
		// Five bytes follow the keyword in an unlocalized iTXt header.
		overhead := 5
		for _, m := range mappings {
			if m.field == c.Field {
				overhead += len(m.keyword)
				break
			}
		}
		for _, v := range c.Values {
			if len(v) > maxTextBytes-size-overhead {
				return fmt.Errorf("%w: PNG text exceeds %d bytes", metadata.ErrInvalidPatch, maxTextBytes)
			}
			if strings.IndexByte(v, 0) >= 0 {
				return fmt.Errorf("%w: PNG text contains NUL", metadata.ErrInvalidPatch)
			}
			size += len(v) + overhead
		}
	}
	return a.Capabilities().Validate(p)
}

func (Adapter) Read(ctx context.Context, src io.Reader) (*metadata.Metadata, error) {
	data, err := streamio.ReadAll(ctx, src)
	if err != nil {
		return nil, err
	}
	doc, err := parse(ctx, data, true)
	if err != nil {
		return nil, err
	}
	result := &metadata.Metadata{Format: "png", Width: doc.width, Height: doc.height, Fields: make(metadata.Fields)}
	for _, t := range doc.text {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if t.field != "" {
			result.Fields[t.field] = append(result.Fields[t.field], t.value)
		}
		result.Native = append(result.Native, metadata.NativeBlock{
			Standard: "PNG",
			Name:     string(data[t.start+4 : t.start+8]),
			Data:     bytes.Clone(data[t.start+8 : t.end-4]),
		})
	}
	return result, nil
}

func (a Adapter) Rewrite(ctx context.Context, src io.Reader, dst io.Writer, p metadata.Patch) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := a.ValidatePatch(p); err != nil {
		return err
	}
	data, err := streamio.ReadAll(ctx, src)
	if err != nil {
		return err
	}
	doc, err := parse(ctx, data, false)
	if err != nil {
		return err
	}

	// Add keeps existing chunks in place, including their encoding. Only Set
	// and Remove discard old chunks. Later operations see earlier patch values.
	discard := map[metadata.Field]bool{}
	additions := metadata.Fields{}
	for _, c := range p {
		if c.Op != metadata.Add {
			discard[c.Field] = true
			delete(additions, c.Field)
		}
		additions[c.Field] = append(additions[c.Field], c.Values...)
	}
	totalSize := len(data)
	var stored, inflated, count int
	for _, t := range doc.text {
		if discard[t.field] {
			totalSize -= t.end - t.start
			continue
		}
		stored += t.end - t.start - 12
		inflated += t.inflated
		count++
	}
	for _, m := range mappings {
		for _, v := range additions[m.field] {
			size := len(m.keyword) + 5 + len(v)
			stored += size
			inflated += size
			totalSize += 12 + size
			count++
		}
	}
	if count > maxTextChunks || stored > maxTextBytes || inflated > maxTextBytes || totalSize > imagelimit.MaxBytes {
		return fmt.Errorf("%w: rewritten PNG exceeds size or text limits", metadata.ErrInvalidPatch)
	}

	// Validate the entire source and result size before touching dst.
	start := 0
	for _, t := range doc.text {
		if discard[t.field] {
			if err := streamio.Write(ctx, dst, data[start:t.start]); err != nil {
				return err
			}
			start = t.end
		}
	}
	end := len(data) - 12 // IEND has an empty payload.
	if err := streamio.Write(ctx, dst, data[start:end]); err != nil {
		return err
	}
	for _, m := range mappings {
		for _, v := range additions[m.field] {
			if err := ctx.Err(); err != nil {
				return err
			}
			size := len(m.keyword) + 5 + len(v)
			b := make([]byte, 0, 12+size)
			b = binary.BigEndian.AppendUint32(b, uint32(size))
			b = append(b, "iTXt"...)
			b = append(b, m.keyword...)
			b = append(b, 0, 0, 0, 0, 0)
			b = append(b, v...)
			b = binary.BigEndian.AppendUint32(b, crc32.ChecksumIEEE(b[4:]))
			if err := streamio.Write(ctx, dst, b); err != nil {
				return err
			}
		}
	}
	return streamio.Write(ctx, dst, data[end:])
}
