package iff

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/streamio"
)

// Bound the index as well as the input bytes. An empty chunk occupies only
// eight bytes on disk; an unrestricted index could dwarf the original file.
const maxChunks = 1 << 17
const maxDepth = 64

type chunk struct {
	offset int    // Original payload offset relative to the FORM start.
	raw    []byte // Includes header and original padding.
	frame  *group // Only direct ILBM children of the top-level ANIM are editable.
	bitmap *group // Optional nested initial bitmap, retained for inspection only.
}

func (c chunk) id() string { return string(c.raw[:4]) }
func (c chunk) data() []byte {
	size := binary.BigEndian.Uint32(c.raw[4:8])
	return c.raw[8 : 8+size]
}

type group struct {
	header []byte // Original group ID, size and type.
	chunks []chunk
	adpro  bool // RGB8 FORM size counts the four-byte type twice.
}

type document struct {
	size   int
	root   group
	frames []*group
	count  int
}

func parse(ctx context.Context, src io.Reader) (*document, error) {
	return parseFORM(ctx, src, false)
}

// Additional FORM types are only accepted for inspection. Keep every
// rewriting path, including sanitization, on the editable subset.
func parseFORM(ctx context.Context, src io.Reader, inspect bool) (*document, error) {
	data, err := streamio.ReadAll(ctx, src)
	if err != nil {
		return nil, err
	}
	if len(data) < 12 || string(data[:4]) != "FORM" {
		return nil, errors.New("iff: expected FORM header")
	}
	switch string(data[8:12]) {
	case "ILBM", "ACBM", "PBM ", "ANIM", "RGB8", "RGBN", "DEEP":
	case "RGFX", "IMAG":
		if !inspect {
			return nil, fmt.Errorf("%w: read-only IFF FORM %q", metadata.ErrUnsupported, data[8:12])
		}
	default:
		return nil, fmt.Errorf("%w: IFF FORM %q", metadata.ErrUnsupported, data[8:12])
	}
	// Some ILBM writers exclude the last BODY pad from the FORM size.
	// Scan the complete padded stream and verify that exact layout below.
	declared := int64(binary.BigEndian.Uint32(data[4:8]))
	externalPad := declared%2 == 1 && declared+9 == int64(len(data)) && string(data[8:12]) == "ILBM"
	adpro := string(data[8:12]) == "RGB8" && declared+4 == int64(len(data))
	if declared != int64(len(data)-8) && !externalPad && !adpro {
		return nil, errors.New("iff: top-level FORM size does not match input")
	}
	d := &document{size: len(data)}
	if err := d.scan(ctx, data, &d.root, 0, 0); err != nil {
		return nil, err
	}
	if adpro {
		if len(d.root.chunks) == 0 || d.root.chunks[len(d.root.chunks)-1].id() != "BODY" {
			return nil, errors.New("iff: expected complete final RGB8 BODY")
		}
		d.root.adpro = true
	}
	if externalPad {
		if len(d.root.chunks) == 0 {
			return nil, errors.New("iff: missing BODY")
		}
		last := d.root.chunks[len(d.root.chunks)-1]
		if last.id() != "BODY" || len(last.data())%2 == 0 {
			return nil, errors.New("iff: unexpected external FORM padding")
		}
	}
	return d, nil
}

// Validate every group boundary. Only retain an index for an editable scope.
// Unrelated nested objects are copied as single original byte ranges.
func (d *document) scan(ctx context.Context, raw []byte, target *group, depth, start int) error {
	if depth > maxDepth || len(raw) < 12 {
		return errors.New("iff: invalid group header or nesting depth")
	}
	if target != nil {
		target.header = raw[:12]
	}
	isAnimation := depth == 0 && string(raw[8:12]) == "ANIM"
	for remaining := raw[12:]; len(remaining) != 0; {
		if err := ctx.Err(); err != nil {
			return err
		}
		d.count++
		if d.count > maxChunks || len(remaining) < 8 {
			return errors.New("iff: chunk count limit or incomplete header")
		}
		n := int64(binary.BigEndian.Uint32(remaining[4:8]))
		end := 8 + n + n%2
		if end > int64(len(remaining)) {
			return fmt.Errorf("iff: truncated %q chunk or padding", remaining[:4])
		}
		c := chunk{raw: remaining[:end:end], offset: start + len(raw) - len(remaining) + 8}
		switch c.id() {
		case "FORM", "LIST", "CAT ", "PROP":
			if isAnimation && c.id() == "FORM" && n >= 4 && string(remaining[8:12]) == "ILBM" {
				c.frame = new(group)
				d.frames = append(d.frames, c.frame)
			}
			child := c.frame
			if depth == 1 && target != nil && len(d.frames) == 1 && c.id() == "FORM" && n >= 4 && string(remaining[8:12]) == "ILBM" {
				c.bitmap = new(group)
				child = c.bitmap
			}
			if err := d.scan(ctx, remaining[:8+n], child, depth+1, c.offset-8); err != nil {
				return err
			}
		case "BMHD":
			if target != nil && n < 20 {
				return errors.New("iff: truncated BMHD")
			}
		case "CMAP":
			if target != nil && n%3 != 0 {
				return errors.New("iff: partial CMAP color")
			}
		}
		if target != nil {
			target.chunks = append(target.chunks, c)
		}
		remaining = remaining[end:]
	}
	return nil
}

// Only the root and its frame children can change size. All groups have a
// four-byte type followed by whole padded chunks, so their size is even.
func (g *group) size() int64 {
	size := int64(4)
	for _, c := range g.chunks {
		if c.frame == nil {
			size += int64(len(c.raw))
		} else {
			size += 8 + c.frame.size()
		}
	}
	return size
}

func (g *group) write(ctx context.Context, dst io.Writer) error {
	n := g.size()
	if n+8 > imagelimit.MaxBytes {
		return errors.New("iff: rewritten FORM exceeds byte limit")
	}
	var header [12]byte
	copy(header[:], g.header)
	// An odd original length is only accepted for a final padded BODY.
	// Descriptive changes leave that chunk in place.
	if g.header[7]&1 != 0 {
		n--
	}
	if g.adpro {
		n += 4
	}
	binary.BigEndian.PutUint32(header[4:8], uint32(n))
	if err := streamio.Write(ctx, dst, header[:]); err != nil {
		return err
	}
	for _, c := range g.chunks {
		var err error
		if c.frame != nil {
			err = c.frame.write(ctx, dst)
		} else {
			err = streamio.Write(ctx, dst, c.raw)
		}
		if err != nil {
			return err
		}
	}
	return nil
}
