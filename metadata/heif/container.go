package heif

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"sort"

	"github.com/rabenauge/picsetgo/internal/bmff"
	heifbrands "github.com/rabenauge/picsetgo/internal/heif"
	"github.com/rabenauge/picsetgo/metadata"
)

const (
	maxBoxes   = 1 << 16
	maxItems   = 1<<16 - 1
	maxExtents = 1 << 20
)

const (
	exifKind = "EXIF"
	xmpKind  = "XMP"
	xmpMIME  = "application/rdf+xml"
)

var (
	be           = binary.BigEndian
	errMalformed = errors.New("metadata: malformed HEIF container")
)

type box struct {
	raw, payload []byte
	kind         string
	start        int
}

func boxes(ctx context.Context, data []byte) ([]box, error) {
	var list []box
	for start := 0; start < len(data); {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if len(list) == maxBoxes {
			return nil, unsupported("too many boxes")
		}
		remaining := data[start:]
		header, size, err := bmff.Header(remaining, uint64(len(remaining)))
		if err != nil {
			return nil, fmt.Errorf("%w: box at offset %d: %v", errMalformed, start, err)
		}
		list = append(list, box{remaining[:size], remaining[header:size], string(remaining[4:8]), start})
		start += int(size)
	}
	return list, ctx.Err()
}

type cursor struct {
	data []byte
	bad  bool
}

func (c *cursor) take(n int) []byte {
	if c.bad || n > len(c.data) {
		c.bad = true
		return nil
	}
	b := c.data[:n]
	c.data = c.data[n:]
	return b
}

func (c *cursor) uint(n int) uint64 {
	var v uint64
	for _, b := range c.take(n) {
		v = v<<8 | uint64(b)
	}
	return v
}

func (c *cursor) cstring() []byte {
	n := bytes.IndexByte(c.data, 0)
	if n < 0 {
		c.bad = true
		return nil
	}
	b := c.take(n + 1)
	if c.bad {
		return nil
	}
	return b[:n]
}

func fullBox(b box, maxVersion byte) (cursor, error) {
	if len(b.payload) < 4 {
		return cursor{}, fmt.Errorf("%w: %s FullBox header", errMalformed, b.kind)
	}
	if b.payload[0] > maxVersion {
		return cursor{}, unsupported(fmt.Sprintf("%s version %d", b.kind, b.payload[0]))
	}
	return cursor{data: b.payload[4:]}, nil
}

func unsupported(reason string) error {
	return fmt.Errorf("%w: HEIF %s", metadata.ErrUnsupported, reason)
}

type itemInfo struct {
	id     uint32
	kind   string
	opaque bool
}

type extent struct {
	offset, length, index uint64
}

type location struct {
	id          uint32
	method, ref uint16
	base        uint64
	extents     []extent
}

type container struct {
	auxiliary, premultiplied map[uint32]bool
	data                     []byte
	top, children            []box
	meta                     box
	mdat                     []box
	idat                     []byte
	primary                  uint32
	infos                    []itemInfo
	locations                []location
	locByID                  map[uint32]int
	descriptions             map[uint32]bool // Value identifies a description shared with another image.
	reserved                 map[uint32]bool
	tables                   map[string]box
	refTargets               int
	indexSize                int
	sequence                 bool
}

func parseContainer(ctx context.Context, format string, data []byte) (*container, error) {
	top, err := boxes(ctx, data)
	if err != nil {
		return nil, err
	}
	if len(top) == 0 || top[0].kind != "ftyp" {
		return nil, unsupported("missing leading file type")
	}
	ftyp := top[0].payload
	if len(ftyp) < 8 || len(ftyp)%4 != 0 {
		return nil, fmt.Errorf("%w: ftyp", errMalformed)
	}
	brand, sequence := heifbrands.MetadataFormat(top[0].raw, ftyp)
	isHEIF := format == "heif" && brand == "heic"
	if brand != format && !isHEIF {
		return nil, unsupported("file type does not match " + format)
	}
	d := &container{data: data, top: top, sequence: sequence}
	for _, b := range top {
		switch b.kind {
		case "meta":
			if d.meta.raw != nil {
				return nil, unsupported("multiple top-level meta boxes")
			}
			d.meta = b
		case "mdat":
			d.mdat = append(d.mdat, b)
		case "moov", "moof", "mfra", "sidx", "ssix", "fidx":
			d.sequence = true
		}
	}
	if d.meta.raw == nil {
		return nil, unsupported("missing picture meta box")
	}
	c, err := fullBox(d.meta, 0)
	if err != nil {
		return nil, err
	}
	d.children, err = boxes(ctx, c.data)
	if err != nil {
		return nil, err
	}
	d.tables = make(map[string]box)
	d.reserved = make(map[uint32]bool)
	for _, b := range d.children {
		switch b.kind {
		case "hdlr", "pitm", "iinf", "iloc", "iref", "idat", "iprp", "grpl":
			if _, duplicate := d.tables[b.kind]; duplicate {
				return nil, fmt.Errorf("%w: duplicate %s", errMalformed, b.kind)
			}
			d.tables[b.kind] = b
		}
	}
	h, err := fullBox(d.tables["hdlr"], 0)
	if err != nil {
		return nil, err
	}
	h.take(4)
	if string(h.take(4)) != "pict" {
		return nil, unsupported("meta handler is not pict")
	}
	pitm := d.tables["pitm"]
	if pitm.raw == nil {
		return nil, unsupported("missing primary image item")
	}
	p, err := fullBox(pitm, 1)
	if err != nil {
		return nil, err
	}
	d.primary = uint32(p.uint(2 + 2*int(pitm.payload[0])))
	if p.bad || d.primary == 0 {
		return nil, fmt.Errorf("%w: primary item ID", errMalformed)
	}
	d.reserved[d.primary] = true
	d.idat = d.tables["idat"].payload
	if err := d.parseInfo(ctx); err != nil {
		return nil, err
	}
	if err := d.parseLocations(ctx); err != nil {
		return nil, err
	}
	if err := d.parseReferences(ctx); err != nil {
		return nil, err
	}
	return d, nil
}

func (d *container) parseInfo(ctx context.Context) error {
	b := d.tables["iinf"]
	c, err := fullBox(b, 1)
	if err != nil {
		return err
	}
	count := c.uint(2 + 2*int(b.payload[0]))
	children, err := boxes(ctx, c.data)
	if err != nil {
		return err
	}
	if c.bad {
		return fmt.Errorf("%w: iinf entry count", errMalformed)
	}
	if count > maxItems {
		return unsupported("too many item information entries")
	}
	seen := make(map[uint32]bool)
	for _, child := range children {
		if child.kind == "free" || child.kind == "skip" {
			continue
		}
		if child.kind != "infe" {
			return unsupported("unknown iinf entry")
		}
		r, err := fullBox(child, 3)
		if err != nil {
			return err
		}
		idWidth := 2
		if child.payload[0] == 3 {
			idWidth = 4
		}
		item := itemInfo{id: uint32(r.uint(idWidth)), opaque: r.uint(2) != 0}
		var typ string
		if child.payload[0] >= 2 {
			typ = string(r.take(4))
		}
		r.cstring() // item_name
		switch typ {
		case "Exif":
			item.kind = exifKind
		case "mime":
			if string(r.cstring()) == xmpMIME {
				item.kind = xmpKind
				// content_encoding is optional.
				if len(r.data) != 0 {
					item.opaque = len(r.cstring()) != 0 || item.opaque
				}
			}
		}
		if r.bad || item.id == 0 || seen[item.id] {
			return fmt.Errorf("%w: infe item ID or fields", errMalformed)
		}
		seen[item.id], d.reserved[item.id] = true, true
		d.infos = append(d.infos, item)
	}
	if uint64(len(d.infos)) != count {
		return fmt.Errorf("%w: iinf entry count", errMalformed)
	}
	if !seen[d.primary] {
		return fmt.Errorf("%w: primary item missing from iinf", errMalformed)
	}
	return nil
}

func (d *container) parseLocations(ctx context.Context) error {
	b := d.tables["iloc"]
	c, err := fullBox(b, 2)
	if err != nil {
		return err
	}
	version := b.payload[0]
	sizes, moreSizes := int(c.uint(1)), int(c.uint(1))
	offsetSize, lengthSize, baseSize := sizes>>4, sizes&15, moreSizes>>4
	if version > 0 {
		d.indexSize = moreSizes & 15
	}
	if max(offsetSize, lengthSize, baseSize, d.indexSize) > 8 {
		return unsupported("iloc field width")
	}
	idWidth := 2
	if version == 2 {
		idWidth = 4
	}
	count := c.uint(idWidth)
	if count > maxItems {
		return unsupported("too many iloc items")
	}
	d.locByID = make(map[uint32]int)
	totalExtents := 0
	for range count {
		if err := ctx.Err(); err != nil {
			return err
		}
		l := location{id: uint32(c.uint(idWidth))}
		if version > 0 {
			l.method = uint16(c.uint(2))
		}
		l.ref, l.base = uint16(c.uint(2)), c.uint(baseSize)
		n := int(c.uint(2))
		if c.bad || l.id == 0 {
			return fmt.Errorf("%w: iloc item entry", errMalformed)
		}
		if _, duplicate := d.locByID[l.id]; duplicate {
			return fmt.Errorf("%w: duplicate iloc item ID", errMalformed)
		}
		totalExtents += n
		if totalExtents > maxExtents {
			return unsupported("too many iloc extents")
		}
		if n*(d.indexSize+offsetSize+lengthSize) > len(c.data) {
			return fmt.Errorf("%w: truncated iloc extent table", errMalformed)
		}
		l.extents = make([]extent, n)
		for i := range l.extents {
			index, offset, length := c.uint(d.indexSize), c.uint(offsetSize), c.uint(lengthSize)
			l.extents[i] = extent{offset: offset, length: length, index: index}
		}
		d.locByID[l.id], d.reserved[l.id] = len(d.locations), true
		d.locations = append(d.locations, l)
	}
	if c.bad || len(c.data) != 0 {
		return fmt.Errorf("%w: iloc table size", errMalformed)
	}
	return nil
}

func (d *container) parseReferences(ctx context.Context) error {
	d.descriptions = make(map[uint32]bool)
	b := d.tables["iref"]
	if b.raw == nil {
		return nil
	}
	c, err := fullBox(b, 1)
	if err != nil {
		return err
	}
	idWidth := 2 + 2*int(b.payload[0])
	refs, err := boxes(ctx, c.data)
	if err != nil {
		return err
	}
	d.auxiliary = make(map[uint32]bool)
	d.premultiplied = make(map[uint32]bool)
	otherDescriptions := make(map[uint32]bool)
	for _, ref := range refs {
		if err := ctx.Err(); err != nil {
			return err
		}
		if ref.kind == "free" || ref.kind == "skip" {
			continue
		}
		r := cursor{data: ref.payload}
		from := uint32(r.uint(idWidth))
		count := int(r.uint(2))
		d.refTargets += count
		if d.refTargets > maxExtents {
			return unsupported("too many item references")
		}
		if r.bad || len(r.data) != count*idWidth {
			return fmt.Errorf("%w: %s item reference", errMalformed, ref.kind)
		}
		d.reserved[from] = true
		var primary, other bool
		for range count {
			to := uint32(r.uint(idWidth))
			d.reserved[to] = true
			if ref.kind == "auxl" && to == d.primary {
				d.auxiliary[from] = true
			}
			if ref.kind == "prem" && from == d.primary {
				d.premultiplied[to] = true
			}
			primary = primary || to == d.primary
			other = other || to != d.primary
		}
		if ref.kind == "cdsc" {
			if primary {
				d.descriptions[from] = false
			}
			if other {
				otherDescriptions[from] = true
			}
		}
	}
	for id := range d.descriptions {
		d.descriptions[id] = otherDescriptions[id]
	}
	return nil
}

// Group identifiers share the item ID namespace at the file level.
func (d *container) reserveGroupIDs(ctx context.Context) error {
	groups := d.tables["grpl"]
	if groups.raw == nil {
		return nil
	}
	children, err := boxes(ctx, groups.payload)
	if err != nil {
		return err
	}
	for _, b := range children {
		if b.kind == "free" || b.kind == "skip" {
			continue
		}
		if len(b.payload) < 12 {
			return fmt.Errorf("%w: entity group header", errMalformed)
		}
		d.reserved[be.Uint32(b.payload[4:])] = true
	}
	return nil
}

func (d *container) itemData(l location, limit int) ([]byte, error) {
	if l.ref != 0 || l.method > 1 {
		return nil, unsupported("external or item-relative metadata location")
	}
	if len(l.extents) == 0 {
		return nil, fmt.Errorf("%w: metadata item has no extents", errMalformed)
	}
	var data []byte
	for _, e := range l.extents {
		if e.length == 0 {
			return nil, unsupported("metadata extent without explicit length")
		}
		if e.length > uint64(limit-len(data)) {
			return nil, unsupported("metadata exceeds 16 MiB")
		}
		part, err := d.extentData(l, e)
		if err != nil {
			return nil, err
		}
		if len(l.extents) == 1 {
			return part, nil
		}
		data = append(data, part...)
	}
	return data, nil
}

func (d *container) extentData(l location, e extent) ([]byte, error) {
	src := d.data
	if l.method == 1 {
		src = d.idat
	}
	if l.base > uint64(len(src)) || e.offset > uint64(len(src))-l.base {
		return nil, fmt.Errorf("%w: item extent offset", errMalformed)
	}
	offset := l.base + e.offset
	if e.length > uint64(len(src))-offset {
		return nil, fmt.Errorf("%w: item extent length", errMalformed)
	}
	if l.method == 0 {
		j := sort.Search(len(d.mdat), func(i int) bool {
			b := d.mdat[i]
			return uint64(b.start+len(b.raw)) > offset
		})
		if j == len(d.mdat) {
			return nil, fmt.Errorf("%w: item extent outside mdat", errMalformed)
		}
		b := d.mdat[j]
		start := uint64(b.start + len(b.raw) - len(b.payload))
		if offset < start || offset+e.length > uint64(b.start+len(b.raw)) {
			return nil, fmt.Errorf("%w: item extent outside mdat payload", errMalformed)
		}
	}
	return src[offset : offset+e.length], nil
}
