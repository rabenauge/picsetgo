package jpegxl

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"

	"github.com/rabenauge/picsetgo/internal/bmff"
	"github.com/rabenauge/picsetgo/internal/gojxl/jxl"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/streamio"
)

const (
	signature       = "\x00\x00\x00\x0cJXL \x0d\x0a\x87\x0a"
	fileType        = "\x00\x00\x00\x14ftypjxl \x00\x00\x00\x00jxl "
	maxBoxes        = 1 << 16
	maxHeaderPrefix = 32 << 20
)

type box struct {
	kind         string
	raw, payload []byte
}

type document struct {
	data           []byte
	boxes          []box
	stream         [][]byte
	firstImage     int
	reconstruction bool
}

func parseDocument(ctx context.Context, data []byte) (*document, error) {
	d := &document{data: data, firstImage: -1}
	if bytes.HasPrefix(data, []byte{0xff, 0x0a}) {
		d.stream = [][]byte{data}
		return d, nil
	}
	if !bytes.HasPrefix(data, []byte(signature)) {
		return nil, fmt.Errorf("%w: JPEG XL signature", metadata.ErrUnsupported)
	}
	if len(data) < len(signature)+len(fileType) {
		return nil, io.ErrUnexpectedEOF
	}
	if !bytes.HasPrefix(data[len(signature):], []byte(fileType)) {
		return nil, fmt.Errorf("%w: unsupported JPEG XL file type box", metadata.ErrUnsupported)
	}
	var complete, last, sawLevel bool
	streamBytes := 0
	for remaining := data[len(signature)+len(fileType):]; len(remaining) != 0; {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		// The decoder's limit includes ftyp but excludes the signature.
		if len(d.boxes) >= maxBoxes-1 {
			return nil, jxl.ErrLimit
		}
		header, size, err := bmff.Header(remaining, uint64(len(remaining)))
		if err != nil {
			if errors.Is(err, bmff.ErrBoxSize) {
				// Separate truncated data from an impossible box header size.
				if declaredBoxSize(remaining) > uint64(len(remaining)) {
					return nil, io.ErrUnexpectedEOF
				}
			}
			return nil, fmt.Errorf("JPEG XL box: %w", err)
		}
		b := box{kind: string(remaining[4:8]), raw: remaining[:size], payload: remaining[header:size]}
		switch b.kind {
		case "JXL ", "ftyp":
			return nil, fmt.Errorf("%w: repeated JPEG XL %s box", jxl.ErrInvalid, b.kind)
		case "jxll":
			if sawLevel || len(b.payload) != 1 {
				return nil, fmt.Errorf("%w: JPEG XL level box", jxl.ErrInvalid)
			}
			// Earlier versions permit the level box anywhere after ftyp.
			sawLevel = true
			if b.payload[0] != 5 && b.payload[0] != 10 {
				return nil, fmt.Errorf("%w: JPEG XL codestream level %d", metadata.ErrUnsupported, b.payload[0])
			}
		case "jbrd":
			d.reconstruction = true
		case "jxlc", "jxlp":
			part := b.payload
			if b.kind == "jxlc" {
				if d.firstImage >= 0 {
					return nil, fmt.Errorf("%w: multiple JPEG XL codestream boxes", jxl.ErrInvalid)
				}
				complete = true
			} else {
				if complete || last || len(part) < 4 {
					return nil, fmt.Errorf("%w: JPEG XL partial codestream", jxl.ErrInvalid)
				}
				index := binary.BigEndian.Uint32(part)
				if index&0x7fffffff != uint32(len(d.stream)) {
					return nil, fmt.Errorf("%w: out-of-order JPEG XL fragment", jxl.ErrInvalid)
				}
				last = index>>31 != 0
				part = part[4:]
			}
			if d.firstImage < 0 {
				d.firstImage = len(d.boxes)
			}
			d.stream = append(d.stream, part)
			streamBytes += len(part)
		}
		d.boxes = append(d.boxes, b)
		remaining = remaining[size:]
	}
	if !complete && len(d.stream) > 0 && !last {
		return nil, io.ErrUnexpectedEOF
	}
	if streamBytes < 2 {
		return nil, fmt.Errorf("%w: missing JPEG XL codestream", jxl.ErrInvalid)
	}
	return d, nil
}

func declaredBoxSize(data []byte) uint64 {
	size := uint64(binary.BigEndian.Uint32(data))
	if size == 1 {
		return binary.BigEndian.Uint64(data[8:])
	}
	return size
}

func (d *document) readHeader(ctx context.Context) (*jxl.ImageHeader, []byte, error) {
	first := d.stream[0][:min(len(d.stream[0]), maxHeaderPrefix)]
	h, profile, err := jxl.ReadImageMetadata(first, maxMetadata)
	if !errors.Is(err, io.ErrUnexpectedEOF) {
		return h, profile, err
	}
	if len(first) == maxHeaderPrefix {
		return nil, nil, fmt.Errorf("%w: JPEG XL metadata header exceeds 32 MiB", jxl.ErrLimit)
	}
	if len(d.stream) == 1 {
		return nil, nil, err
	}
	// A header can straddle boxes. Copy at most a bounded prefix and leave
	// the original fragments available to the writer in their original form.
	var prefix []byte
	for _, part := range d.stream {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		prefix = append(prefix, part[:min(len(part), maxHeaderPrefix-len(prefix))]...)
		if len(prefix) == maxHeaderPrefix {
			break
		}
	}
	h, profile, err = jxl.ReadImageMetadata(prefix, maxMetadata)
	if errors.Is(err, io.ErrUnexpectedEOF) && len(prefix) == maxHeaderPrefix {
		err = fmt.Errorf("%w: JPEG XL metadata header exceeds 32 MiB", jxl.ErrLimit)
	}
	return h, profile, err
}

func boxHeader(kind string, length int) []byte {
	return append(binary.BigEndian.AppendUint32(nil, uint32(8+length)), kind...)
}

func (d *document) write(ctx context.Context, dst io.Writer, edits map[int][]byte, added []box) error {
	if d.reconstruction {
		return fmt.Errorf("%w: JPEG XL metadata is required for JPEG reconstruction", metadata.ErrUnsupported)
	}
	size := len(d.data)
	if d.boxes == nil {
		size += len(signature) + len(fileType) + 8
	}
	if len(d.boxes)+len(added) >= maxBoxes {
		return jxl.ErrLimit
	}
	for i, data := range edits {
		size += len(data) - len(d.boxes[i].raw)
	}
	for _, b := range added {
		size += 8 + len(b.payload)
	}
	if size > imagelimit.MaxBytes {
		return imagelimit.ErrInputTooLarge
	}

	parts := [][]byte{[]byte(signature + fileType)}
	if d.boxes == nil {
		for _, b := range added {
			parts = append(parts, boxHeader(b.kind, len(b.payload)), b.payload)
		}
		parts = append(parts, boxHeader("jxlc", len(d.data)), d.data)
	} else {
		for i, b := range d.boxes {
			if i == d.firstImage {
				for _, created := range added {
					parts = append(parts, boxHeader(created.kind, len(created.payload)), created.payload)
				}
			}
			if changed, ok := edits[i]; ok {
				parts = append(parts, changed)
			} else {
				parts = append(parts, b.raw)
			}
		}
	}
	for _, part := range parts {
		if err := streamio.Write(ctx, dst, part); err != nil {
			return err
		}
	}
	return nil
}
