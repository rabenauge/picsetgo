package heif

import (
	"context"
	"io"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/packet"
	"github.com/rabenauge/picsetgo/metadata/internal/streamio"
	"github.com/rabenauge/picsetgo/metadata/tiff"
)

// Sanitize rebuilds the still-image container from live items. Copying the
// original mdat and appending replacements would leave old packets readable.
func (a Adapter) Sanitize(ctx context.Context, src io.Reader, dst io.Writer, p metadata.Privacy) error {
	if err := p.Validate(); err != nil {
		return err
	}
	data, err := streamio.ReadAll(ctx, src)
	if err != nil {
		return err
	}
	d, err := parseContainer(ctx, a.Capabilities().Format, data)
	if err != nil {
		return err
	}
	if d.sequence {
		return unsupported("sanitizing indexed media or sequences")
	}
	if err := d.readProperties(ctx, &metadata.Metadata{}, maxMetadata); err != nil {
		return err
	}
	for _, b := range d.top {
		switch b.kind {
		case "ftyp", "meta", "mdat", "free", "skip":
		default:
			return unsupported("unrecognized top-level box during cleanup")
		}
	}
	refs := d.tables["iref"]
	var links []box
	var width int
	remove := map[uint32]bool{}
	if refs.raw != nil {
		width = 2 + 2*int(refs.payload[0])
		links, err = boxes(ctx, refs.payload[4:])
		if err != nil {
			return err
		}
		for _, link := range links {
			if link.kind == "thmb" && p.Removes(metadata.RemoveThumbnails) {
				c := cursor{data: link.payload}
				remove[uint32(c.uint(width))] = true
			}
		}
	}
	if remove[d.primary] {
		return unsupported("primary item listed as a thumbnail")
	}
	kinds := make(map[uint32]string)
	for _, info := range d.infos {
		if info.opaque {
			return unsupported("protected or encoded item")
		}
		if info.id == d.primary && info.kind != "" {
			return unsupported("metadata as primary image")
		}
		if _, ok := d.locByID[info.id]; !ok {
			return unsupported("missing item location")
		}
		kinds[info.id] = info.kind
	}
	ftyp := d.top[0].raw
	size := len(ftyp) + 8
	budget := maxMetadata
	var payload [][]byte
	var locations []location
	for _, l := range d.locations {
		if err := ctx.Err(); err != nil {
			return err
		}
		kind, ok := kinds[l.id]
		if !ok {
			return unsupported("unlisted item")
		}
		if remove[l.id] {
			continue
		}
		if l.ref != 0 || l.method > 1 || len(l.extents) == 0 {
			return unsupported("external or indirect item")
		}
		if kind != "" {
			raw, err := d.itemData(l, budget)
			if err != nil {
				return err
			}
			budget -= len(raw)
			var clean []byte
			if kind == exifKind {
				if len(raw) < 4 || uint64(be.Uint32(raw)) >= uint64(len(raw)-4) {
					return errMalformed
				}
				clean, err = tiff.SanitizeEXIF(ctx, raw[4+int(be.Uint32(raw)):], p)
				if len(clean) > 0 {
					clean = append(make([]byte, 4), clean...)
				}
			} else {
				clean, err = packet.SanitizeXMP(raw, p, maxMetadata)
			}
			if err != nil {
				return err
			}
			if len(clean) == 0 {
				remove[l.id] = true
				continue
			}
			if len(clean) > imagelimit.MaxBytes-size {
				return imagelimit.ErrInputTooLarge
			}
			l.extents = []extent{{offset: uint64(size), length: uint64(len(clean))}}
			size += len(clean)
			payload = append(payload, clean)
		} else {
			for i, e := range l.extents {
				if e.length == 0 {
					return unsupported("extent without explicit length")
				}
				part, err := d.extentData(l, e)
				if err != nil {
					return err
				}
				if len(part) > imagelimit.MaxBytes-size {
					return imagelimit.ErrInputTooLarge
				}
				l.extents[i].offset = uint64(size)
				size += len(part)
				payload = append(payload, part)
			}
		}
		l.method, l.base = 0, 0
		locations = append(locations, l)
	}
	d.locations = locations
	meta := append([]byte(nil), d.meta.payload[:4]...)
	for _, b := range d.children {
		switch b.kind {
		case "idat", "free", "skip":
			continue
		case "hdlr", "pitm":
			meta = appendBox(meta, b)
		case "iloc":
			meta = append(meta, d.encodeLocations()...)
		case "iprp":
			props, err := filteredProperties(ctx, b, remove)
			if err != nil {
				return err
			}
			meta = append(meta, props...)
		case "iinf":
			w := 2 + 2*int(b.payload[0])
			info := appendUint(append([]byte{}, b.payload[:4]...), w, uint64(len(locations)))
			entries, err := boxes(ctx, b.payload[4+w:])
			if err != nil {
				return err
			}
			i := 0
			for _, entry := range entries {
				if entry.kind != "infe" {
					continue
				}
				if !remove[d.infos[i].id] {
					info = appendBox(info, entry)
				}
				i++
			}
			meta = append(meta, encodeBox("iinf", info)...)
		case "iref":
			kept := append([]byte{}, b.payload[:4]...)
			for _, link := range links {
				if link.kind == "free" || link.kind == "skip" {
					continue
				}
				c := cursor{data: link.payload}
				if remove[uint32(c.uint(width))] {
					continue
				}
				for range c.uint(2) {
					if remove[uint32(c.uint(width))] {
						return unsupported("surviving item depends on removed metadata or thumbnail")
					}
				}
				kept = appendBox(kept, link)
			}
			if len(kept) > 4 {
				meta = append(meta, encodeBox("iref", kept)...)
			}
		default:
			return unsupported("unrecognized meta box during cleanup")
		}
	}
	if len(meta)+8 > imagelimit.MaxBytes-size {
		return imagelimit.ErrInputTooLarge
	}
	for _, b := range append([][]byte{ftyp, boxHeader("mdat", size-len(ftyp))}, payload...) {
		if err := streamio.Write(ctx, dst, b); err != nil {
			return err
		}
	}
	return streamio.Write(ctx, dst, encodeBox("meta", meta))
}

// Property indices remain stable. Only associations for removed items go.
func filteredProperties(ctx context.Context, b box, remove map[uint32]bool) ([]byte, error) {
	children, err := boxes(ctx, b.payload)
	if err != nil {
		return nil, err
	}
	var out []byte
	for _, child := range children {
		if child.kind != "ipma" {
			out = appendBox(out, child)
			continue
		}
		// readProperties has already validated every association and count.
		raw := child.payload
		idWidth, assocWidth := 2+2*int(raw[0]), 1+int(raw[3]&1)
		c := cursor{data: raw[8:]}
		kept := append([]byte{}, raw[:8]...)
		count := uint32(0)
		for range be.Uint32(raw[4:]) {
			start := c.data
			id := uint32(c.uint(idWidth))
			c.take(assocWidth * int(c.uint(1)))
			if !remove[id] {
				kept = append(kept, start[:len(start)-len(c.data)]...)
				count++
			}
		}
		be.PutUint32(kept[4:], count)
		out = append(out, encodeBox("ipma", kept)...)
	}
	return encodeBox("iprp", out), nil
}
