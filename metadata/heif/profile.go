package heif

import (
	"context"
	"io"

	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/streamio"
)

func isProfile(b box) bool {
	if b.kind != "colr" || len(b.payload) < 4 {
		return false
	}
	kind := string(b.payload[:4])
	return kind == "prof" || kind == "rICC"
}

// Collect offsets while validating the property associations, so edits use
// exactly the same primary item and index widths as inspection.
type profileEdit struct {
	children, properties           []box
	refs                           []int
	ipma                           box
	countOffset, width, old, total int
	essential                      uint64
	keep                           []byte
}

func (a Adapter) RewriteICC(ctx context.Context, src io.Reader, dst io.Writer, profile []byte) error {
	data, err := streamio.ReadAll(ctx, src)
	if err != nil {
		return err
	}
	d, err := parseContainer(ctx, a.Capabilities().Format, data)
	if err != nil {
		return err
	}
	ps, err := d.readPackets(ctx)
	if err != nil {
		return err
	}
	var edit profileEdit
	var m metadata.Metadata
	if err := d.inspectProperties(ctx, &m, maxMetadata-ps.size, &edit); err != nil {
		return err
	}
	if profile == nil && edit.old == 0 {
		return streamio.Write(ctx, dst, data)
	}
	if profile != nil {
		model := "RGB"
		if m.Technical.ChannelCount == 1 {
			model = "Gray"
		}
		if err := metadata.ValidateICCProfile(profile, model); err != nil {
			return err
		}
		if len(profile) > maxMetadata-ps.size {
			return unsupported("metadata exceeds 16 MiB")
		}
	}
	iprp, err := edit.encode(profile)
	if err != nil {
		return err
	}
	for i, b := range d.children {
		if b.kind == "iprp" {
			d.children[i].raw = iprp
		}
	}
	return d.write(ctx, dst, nil)
}

func (e *profileEdit) encode(profile []byte) ([]byte, error) {
	if e.ipma.raw == nil || len(e.properties) == 0 {
		return nil, unsupported("no primary image properties")
	}
	// Reuse a private slot. Never change properties shared with other images.
	index := e.old
	if index == 0 || e.refs[index] > 1 {
		index = len(e.properties) + 1
	}
	if profile != nil {
		if index >= 1<<(8*e.width-1) || index > maxBoxes || len(e.keep)/e.width >= 255 || e.old == 0 && e.total >= maxExtents {
			return nil, unsupported("no space for ICC association")
		}
		e.keep = appendUint(e.keep, e.width, e.essential|uint64(index))
	}
	var out []byte
	for _, b := range e.children {
		switch {
		case b.kind == "ipco" && profile != nil:
			var props []byte
			colr := encodeBox("colr", append([]byte("prof"), profile...))
			for i, p := range e.properties {
				if i+1 == index {
					props = append(props, colr...)
				} else {
					props = appendBox(props, p)
				}
			}
			if index > len(e.properties) {
				props = append(props, colr...)
			}
			out = append(out, encodeBox("ipco", props)...)
		case b.start == e.ipma.start:
			old := b.payload
			end := e.countOffset + 1 + int(old[e.countOffset])*e.width
			next := append(old[:e.countOffset:e.countOffset], byte(len(e.keep)/e.width))
			next = append(next, e.keep...)
			next = append(next, old[end:]...)
			out = append(out, encodeBox("ipma", next)...)
		default:
			out = appendBox(out, b)
		}
	}
	return encodeBox("iprp", out), nil
}
