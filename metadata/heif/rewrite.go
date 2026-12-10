package heif

import (
	"context"
	"io"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/metadata/internal/streamio"
)

func appendUint(b []byte, n int, value uint64) []byte {
	var raw [8]byte
	be.PutUint64(raw[:], value)
	return append(b, raw[8-n:]...)
}

func boxHeader(kind string, size int) []byte {
	return append(be.AppendUint32(nil, uint32(size)), kind...)
}

func encodeBox(kind string, data []byte) []byte {
	return append(boxHeader(kind, 8+len(data)), data...)
}

// Keep the original boxes, but make an EOF-sized child explicit if we append
// another child behind it.
func appendBox(b []byte, original box) []byte {
	if be.Uint32(original.raw) == 0 {
		b = be.AppendUint32(b, uint32(len(original.raw)))
		return append(b, original.raw[4:]...)
	}
	return append(b, original.raw...)
}

func (d *container) write(ctx context.Context, dst io.Writer, edits []itemEdit) error {
	if d.sequence {
		return unsupported("rewriting image sequences or indexed media")
	}
	if len(d.top) > maxBoxes-2 {
		return unsupported("too many top-level boxes after rewrite")
	}
	for _, l := range d.locations {
		if err := ctx.Err(); err != nil {
			return err
		}
		if l.ref != 0 || l.method > 1 {
			return unsupported("rewriting external or item-relative locations")
		}
		for _, e := range l.extents {
			if e.length == 0 {
				return unsupported("rewriting an extent without explicit length")
			}
			if _, err := d.extentData(l, e); err != nil {
				return err
			}
		}
	}
	for _, e := range edits {
		if e.id == 0 {
			if err := d.reserveGroupIDs(ctx); err != nil {
				return err
			}
			break
		}
	}
	var added []itemEdit
	payloadLen := 0
	for _, e := range edits {
		if e.id == 0 {
			id := uint32(1)
			for id <= maxItems && d.reserved[id] {
				id++
			}
			if id > maxItems || len(d.locations) == maxItems {
				return unsupported("no available item ID")
			}
			e.id = id
			d.reserved[id] = true
			added = append(added, e)
			d.locByID[id] = len(d.locations)
			d.locations = append(d.locations, location{id: id})
		}
		l := &d.locations[d.locByID[e.id]]
		*l = location{id: e.id, extents: []extent{{
			offset: uint64(len(d.data) + 8 + payloadLen), length: uint64(len(e.data)),
		}}}
		payloadLen += len(e.data)
	}
	info, refs, err := d.addItemEntries(ctx, added)
	if err != nil {
		return err
	}
	totalExtents := 0
	for _, l := range d.locations {
		totalExtents += len(l.extents)
		if totalExtents > maxExtents {
			return unsupported("too many iloc extents after rewrite")
		}
	}
	addReferences := refs != nil && d.tables["iref"].raw == nil
	if addReferences && len(d.children) == maxBoxes {
		return unsupported("too many meta children after rewrite")
	}
	replacement := map[string][]byte{"iloc": d.encodeLocations(), "iinf": info, "iref": refs}
	metaSize := 12
	metaParts := [][]byte{d.meta.payload[:4]}
	appendPart := func(part []byte) {
		metaParts = append(metaParts, part)
		metaSize += len(part)
	}
	for _, b := range d.children {
		if part := replacement[b.kind]; part != nil {
			appendPart(part)
		} else if be.Uint32(b.raw) == 0 && addReferences {
			appendPart(be.AppendUint32(nil, uint32(len(b.raw))))
			appendPart(b.raw[4:])
		} else {
			appendPart(b.raw)
		}
	}
	if addReferences {
		appendPart(refs)
	}

	if metaSize+8+payloadLen > imagelimit.MaxBytes-len(d.data) {
		return imagelimit.ErrInputTooLarge
	}
	// Keep all existing file-relative addresses stable. The old meta becomes
	// padding and the replacement points at the original image locations.
	var parts [][]byte
	for _, b := range d.top {
		if b.kind == "meta" {
			size := b.raw[:4]
			if be.Uint32(size) == 0 {
				size = be.AppendUint32(nil, uint32(len(b.raw)))
			}
			parts = append(parts, size, []byte("free"), b.raw[8:])
		} else if be.Uint32(b.raw) == 0 {
			parts = append(parts, be.AppendUint32(nil, uint32(len(b.raw))), b.raw[4:])
		} else {
			parts = append(parts, b.raw)
		}
	}
	parts = append(parts, boxHeader("mdat", 8+payloadLen))
	for _, e := range edits {
		parts = append(parts, e.data)
	}
	parts = append(parts, boxHeader("meta", metaSize))
	parts = append(parts, metaParts...)
	for _, part := range parts {
		if err := streamio.Write(ctx, dst, part); err != nil {
			return err
		}
	}
	return nil
}

func (d *container) encodeLocations() []byte {
	b := d.tables["iloc"]
	version := b.payload[0]
	idWidth := 2
	if version == 2 {
		idWidth = 4
	}
	data := append([]byte{}, b.payload[:4]...)
	// New extents use absolute 32-bit offsets and have a zero base. Keep
	// the input's base width for the other items.
	baseWidth := int(b.payload[5] >> 4)
	data = append(data, 0x44, byte(baseWidth<<4|d.indexSize))
	data = appendUint(data, idWidth, uint64(len(d.locations)))
	for _, l := range d.locations {
		data = appendUint(data, idWidth, uint64(l.id))
		if version != 0 {
			data = be.AppendUint16(data, l.method)
		}
		data = be.AppendUint16(data, l.ref)
		data = appendUint(data, baseWidth, l.base)
		data = be.AppendUint16(data, uint16(len(l.extents)))
		for _, e := range l.extents {
			data = appendUint(data, d.indexSize, e.index)
			data = be.AppendUint32(data, uint32(e.offset))
			data = be.AppendUint32(data, uint32(e.length))
		}
	}
	return encodeBox("iloc", data)
}

func (d *container) addItemEntries(ctx context.Context, added []itemEdit) (info, refs []byte, err error) {
	if len(added) == 0 {
		return nil, nil, nil
	}
	iinf := d.tables["iinf"]
	count := len(d.infos) + len(added)
	if count > maxItems {
		return nil, nil, unsupported("too many item information entries")
	}
	infoData := append([]byte{}, iinf.payload[:4]...)
	infoWidth := 2 + 2*int(infoData[0])
	infoData = appendUint(infoData, infoWidth, uint64(count))
	infoChildren, err := boxes(ctx, iinf.payload[4+infoWidth:])
	if err != nil {
		return nil, nil, err
	}
	if len(infoChildren)+len(added) > maxBoxes {
		return nil, nil, unsupported("too many item information children after rewrite")
	}
	for _, child := range infoChildren {
		if child.kind == "infe" {
			infoData = appendBox(infoData, child)
		}
	}

	iref := d.tables["iref"]
	refData := make([]byte, 4)
	if iref.raw != nil {
		copy(refData, iref.payload[:4])
		children, err := boxes(ctx, iref.payload[4:])
		if err != nil {
			return nil, nil, err
		}
		if len(children)+len(added) > maxBoxes || d.refTargets+len(added) > maxExtents {
			return nil, nil, unsupported("too many item references after rewrite")
		}
		for _, child := range children {
			refData = appendBox(refData, child)
		}
	} else if d.primary > maxItems {
		refData[0] = 1
	}
	if d.primary > maxItems && refData[0] == 0 {
		return nil, nil, unsupported("primary ID exceeds existing reference width")
	}
	idWidth := 2 + 2*int(refData[0])

	for _, e := range added {
		infe := []byte{2, 0, 0, 0}
		infe = be.AppendUint16(infe, uint16(e.id))
		infe = be.AppendUint16(infe, 0) // item_protection_index
		if e.kind == exifKind {
			infe = append(infe, "ExifExif\x00"...)
		} else {
			infe = append(infe, "mimeXMP\x00"+xmpMIME+"\x00\x00"...)
		}
		infoData = append(infoData, encodeBox("infe", infe)...)
		ref := appendUint(nil, idWidth, uint64(e.id))
		ref = be.AppendUint16(ref, 1)
		ref = appendUint(ref, idWidth, uint64(d.primary))
		refData = append(refData, encodeBox("cdsc", ref)...)
	}
	for _, child := range infoChildren {
		if child.kind != "infe" {
			infoData = appendBox(infoData, child)
		}
	}
	return encodeBox("iinf", infoData), encodeBox("iref", refData), nil
}
