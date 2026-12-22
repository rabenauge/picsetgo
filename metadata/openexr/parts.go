package openexr

import (
	"bytes"
	"context"
	"fmt"

	"github.com/rabenauge/picsetgo/metadata"
)

// Part describes a flat or deep part of a multipart file. The encoded
// source remains borrowed until the last call to SinglePart.
type Part struct {
	Name          string
	Width, Height int
	data          []byte
	header        *header
	index         int
}

// Parts reads just the part headers and leaves the chunk tables untouched.
func Parts(data []byte) ([]Part, error) {
	h, err := readHeader(context.Background(), bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	out := make([]Part, len(h.parts))
	for i, p := range h.parts {
		out[i] = Part{Width: p.width, Height: p.height, data: data, header: h, index: i}
		for _, a := range p.attrs {
			if a.name == "name" {
				out[i].Name = string(a.value)
			}
		}
	}
	return out, nil
}

// SinglePart reconstructs a standalone flat OpenEXR stream. Only the
// selected part's chunks are copied, without decompression or re-encoding.
func (part Part) SinglePart() ([]byte, error) {
	h, data := part.header, part.data
	if h == nil || h.parts[part.index].deep {
		return nil, fmt.Errorf("%w: expected flat OpenEXR part", metadata.ErrUnsupported)
	}
	if h.flags&flagMulti == 0 {
		return data, nil
	}
	if _, err := validateChunks(context.Background(), data, h); err != nil {
		return nil, err
	}
	pos := h.end
	for _, prev := range h.parts[:part.index] {
		l, _ := prev.chunkLayout()
		pos += 8 * l.count
	}
	p := h.parts[part.index]
	flags := uint32(2) | h.flags&flagLongName
	if p.tiled {
		flags |= flagTiled
	}
	out := little.AppendUint32(little.AppendUint32(nil, magic), flags)
	out = append(out, data[p.start:p.end+1]...)
	table := len(out)
	layout, _ := p.chunkLayout()
	out = append(out, make([]byte, layout.count*8)...)
	for coords := range layout.coordinates(p) {
		offset := little.Uint64(data[pos:])
		chunk := data[int(offset)+4:]
		n, err := chunkSize(chunk, p, coords)
		if err != nil {
			return nil, err
		}
		little.PutUint64(out[table:], uint64(len(out)))
		out = append(out, chunk[:n]...)
		table += 8
		pos += 8
	}
	return out, nil
}
