package tiff

import (
	"bytes"
	"cmp"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"maps"
	"math"
	"slices"
	"strconv"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/streamio"
)

// Bound the index and work even when many IFDs refer to the same bytes.
const (
	maxDirectories      = 1 << 16
	maxDirectoryEntries = 1 << 18 // cumulative across main IFDs
	maxRangeChecks      = 1 << 24 // cumulative raster ranges and child directory pointers
)

type document struct {
	photoRows                         [][]byte
	photoTail                         []byte
	data                              []byte
	order                             binary.ByteOrder
	big                               bool
	countSize, pointerSize, entrySize int
	pages                             []directory
	entryCount                        int
}

type directory struct {
	offset, next  uint64
	raw           []byte
	entries       []entry
	width, height int
}

type entry struct {
	tag, typ uint16
	count    uint64
	data     []byte // Inline or referenced value. Nil for an unknown field type.
	raw      []byte // Entire original record, including unused inline value bytes.
}

type replacement struct {
	typ   uint16
	count uint64
	data  []byte
}

func parseDocument(ctx context.Context, data []byte) (*document, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(data) > imagelimit.MaxBytes {
		return nil, imagelimit.ErrInputTooLarge
	}
	if len(data) < 8 {
		return nil, errors.New("tiff: truncated header")
	}
	d := &document{data: data}
	switch string(data[:2]) {
	case "II":
		d.order = binary.LittleEndian
	case "MM":
		d.order = binary.BigEndian
	default:
		return nil, errors.New("tiff: invalid byte order")
	}
	switch d.order.Uint16(data[2:]) {
	case 42:
		d.countSize, d.pointerSize, d.entrySize = 2, 4, 12
	case 43:
		if len(data) < 16 || d.order.Uint16(data[4:]) != 8 || d.order.Uint16(data[6:]) != 0 {
			return nil, errors.New("tiff: invalid BigTIFF header")
		}
		d.big = true
		d.countSize, d.pointerSize, d.entrySize = 8, 8, 20
	default:
		return nil, errors.New("tiff: invalid version")
	}
	off := d.pointer(data[d.pointerSize:])
	if off == 0 {
		return nil, errors.New("tiff: missing first directory")
	}
	seen := make(map[uint64]bool)
	remainingChecks := maxRangeChecks
	for off != 0 {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if seen[off] {
			return nil, fmt.Errorf("tiff: cyclic directory at %d", off)
		}
		if len(seen) >= maxDirectories {
			return nil, errors.New("tiff: directory limit exceeded")
		}
		seen[off] = true
		p, err := d.readDirectory(ctx, off, &d.entryCount, &remainingChecks)
		if err != nil {
			return nil, err
		}
		d.pages = append(d.pages, p)
		off = p.next
	}
	return d, nil
}

func (d *document) readDirectory(ctx context.Context, off uint64, entryCount, remainingChecks *int) (directory, error) {
	raw, n, err := d.table(off)
	if err != nil {
		return directory{}, err
	}
	if n > maxDirectoryEntries-*entryCount {
		return directory{}, errors.New("tiff: entry limit exceeded")
	}
	*entryCount += n
	p := directory{offset: off, raw: raw, next: d.pointer(raw[len(raw)-d.pointerSize:]), entries: make([]entry, 0, n)}
	for i := range n {
		if i%1024 == 0 {
			if err := ctx.Err(); err != nil {
				return directory{}, err
			}
		}
		pos := d.countSize + i*d.entrySize
		e, err := d.readEntry(raw[pos : pos+d.entrySize])
		if err != nil {
			return directory{}, fmt.Errorf("tiff: directory at %d: %w", off, err)
		}
		p.entries = append(p.entries, e)
	}
	if err := d.validateReferences(ctx, &p, remainingChecks); err != nil {
		return directory{}, fmt.Errorf("tiff: directory at %d: %w", off, err)
	}
	return p, nil
}

// table checks the whole directory span before converting the count to int.
func (d *document) table(off uint64) ([]byte, int, error) {
	if !d.inBounds(off, uint64(d.countSize+d.pointerSize)) {
		return nil, 0, fmt.Errorf("tiff: invalid directory offset %d", off)
	}
	b := d.data[off:]
	n := uint64(d.order.Uint16(b))
	if d.big {
		n = d.order.Uint64(b)
	}
	if n > uint64((len(b)-d.countSize-d.pointerSize)/d.entrySize) {
		return nil, 0, fmt.Errorf("tiff: truncated directory at %d", off)
	}
	return b[:d.countSize+int(n)*d.entrySize+d.pointerSize], int(n), nil
}

func (d *document) inBounds(off, size uint64) bool {
	return off >= uint64(2*d.pointerSize) && off <= uint64(len(d.data)) && size <= uint64(len(d.data))-off
}

func (d *document) pointer(b []byte) uint64 {
	if d.big {
		return d.order.Uint64(b)
	}
	return uint64(d.order.Uint32(b))
}

func (d *document) putPointer(b []byte, v uint64) {
	if d.big {
		d.order.PutUint64(b, v)
	} else {
		d.order.PutUint32(b, uint32(v))
	}
}

func fieldWidth(typ uint16) uint64 {
	switch typ {
	case 1, 2, 6, 7, 129:
		return 1
	case 3, 8:
		return 2
	case 4, 9, 11, 13:
		return 4
	case 5, 10, 12, 16, 17, 18:
		return 8
	default:
		return 0
	}
}

func (d *document) readEntry(raw []byte) (entry, error) {
	e := entry{tag: d.order.Uint16(raw), typ: d.order.Uint16(raw[2:]), count: d.pointer(raw[4:]), raw: raw}
	w := fieldWidth(e.typ)
	if w == 0 {
		return e, nil
	}
	if e.count > uint64(len(d.data))/w {
		return e, fmt.Errorf("tag %d value exceeds input", e.tag)
	}
	n := e.count * w
	v := raw[4+d.pointerSize:]
	if n <= uint64(d.pointerSize) {
		e.data = v[:n]
		return e, nil
	}
	off := d.pointer(v)
	if !d.inBounds(off, n) {
		return e, fmt.Errorf("tag %d has invalid value offset %d", e.tag, off)
	}
	e.data = d.data[off : off+n]
	return e, nil
}

// unsignedAt is used for integer-valued TIFF tags after validating the type
// and array count. No decoded offset/count arrays are allocated.
func (d *document) unsignedAt(e entry, i uint64) uint64 {
	switch e.typ {
	case 3:
		return uint64(d.order.Uint16(e.data[2*i:]))
	case 4, 13:
		return uint64(d.order.Uint32(e.data[4*i:]))
	default:
		return d.order.Uint64(e.data[8*i:])
	}
}

func unsignedField(e entry) bool { return e.typ == 3 || e.typ == 4 || e.typ == 16 }
func (d *document) scalar(e entry) uint64 {
	if !unsignedField(e) || e.count != 1 {
		return 0
	}
	return d.unsignedAt(e, 0)
}

func (d *document) validateReferences(ctx context.Context, p *directory, budget *int) error {
	// A small fixed set of fields describes raster spans and the one legacy
	// uncompressed strip layout where the byte count can be derived exactly.
	tags := make(map[uint16]entry)
	for _, e := range p.entries {
		switch e.tag {
		case 256, 257, 258, 259, 273, 277, 278, 279, 284, 324, 325, 513, 514:
			if _, exists := tags[e.tag]; exists {
				return fmt.Errorf("duplicate raster tag %d", e.tag)
			}
			tags[e.tag] = e
		}
		if e.typ == 13 || e.typ == 18 || e.tag == 330 || e.tag == 34665 || e.tag == 34853 || e.tag == 40965 {
			if e.typ != 13 && e.typ != 18 && e.typ != 4 && e.typ != 16 {
				return fmt.Errorf("invalid directory pointer type for tag %d", e.tag)
			}
			if e.count > uint64(*budget) {
				return errors.New("directory pointer limit exceeded")
			}
			*budget -= int(e.count)
			for i := range e.count {
				if i%1024 == 0 {
					if err := ctx.Err(); err != nil {
						return err
					}
				}
				if off := d.unsignedAt(e, i); off != 0 {
					if _, _, err := d.table(off); err != nil {
						return fmt.Errorf("tag %d: %w", e.tag, err)
					}
				}
			}
		}
	}
	w, h := d.scalar(tags[256]), d.scalar(tags[257])
	if w > math.MaxInt || h > math.MaxInt {
		return errors.New("dimensions exceed integer range")
	}
	p.width, p.height = int(w), int(h)
	for _, pair := range [][2]uint16{{273, 279}, {324, 325}, {513, 514}} {
		offsets, hasOffsets := tags[pair[0]]
		counts, hasCounts := tags[pair[1]]
		if !hasOffsets && !hasCounts {
			continue
		}
		if !hasOffsets || !unsignedField(offsets) || offsets.count == 0 {
			return fmt.Errorf("invalid offsets for tag %d", pair[0])
		}
		if !hasCounts && pair[0] == 273 && d.validLegacyStrip(tags) {
			continue
		}
		if !hasCounts && pair[0] == 513 && offsets.count == 1 && d.inBounds(d.scalar(offsets), 1) {
			continue
		}
		if !unsignedField(counts) || counts.count != offsets.count {
			return fmt.Errorf("incompatible offset and byte count tags %d/%d", pair[0], pair[1])
		}
		if offsets.count > uint64(*budget) {
			return errors.New("raster range limit exceeded")
		}
		*budget -= int(offsets.count)
		for i := range offsets.count {
			if i%1024 == 0 {
				if err := ctx.Err(); err != nil {
					return err
				}
			}
			off, size := d.unsignedAt(offsets, i), d.unsignedAt(counts, i)
			// A zero pair denotes a sparse strip or tile.
			if off == 0 && size == 0 {
				continue
			}
			if !d.inBounds(off, size) {
				return fmt.Errorf("tag %d raster range %d outside file", pair[0], i)
			}
		}
	}
	return nil
}

// Older scanners sometimes omit StripByteCounts for a single uncompressed,
// contiguous strip. Match the raster decoder's compatibility case without
// changing any source tags or invoking a pixel decoder.
func (d *document) validLegacyStrip(tags map[uint16]entry) bool {
	value := func(tag uint16) uint64 { return d.scalar(tags[tag]) }
	if value(259) != 1 || tags[324].typ != 0 || tags[325].typ != 0 || (tags[284].typ != 0 && value(284) != 1) {
		return false
	}
	w, h, bits, samples := value(256), value(257), value(258), value(277)
	if w == 0 || w > math.MaxUint32 || h == 0 || bits == 0 || bits > 16 || samples == 0 || samples > 4 || (tags[278].typ != 0 && value(278) < h) {
		return false
	}
	off := value(273)
	if !d.inBounds(off, 1) {
		return false
	}
	rowBytes := (w*bits*samples + 7) / 8
	return rowBytes <= (uint64(len(d.data))-off)/h
}

// GDAL records Cloud Optimized GeoTIFF layout promises in the bytes between
// the header and the first IFD. Only interpret lines within its declared size.
func (d *document) declaresIFDsBeforeData() bool {
	ghost := d.data[2*d.pointerSize : d.pages[0].offset]
	size, ok := bytes.CutPrefix(ghost, []byte("GDAL_STRUCTURAL_METADATA_SIZE="))
	if !ok || len(size) < 6 {
		return false
	}
	payload, ok := bytes.CutPrefix(size[6:], []byte(" bytes\n"))
	if !ok {
		return false
	}
	n, err := strconv.ParseUint(string(size[:6]), 10, 32)
	if err != nil || n > uint64(len(payload)) {
		return false
	}
	for line := range bytes.SplitSeq(payload[:n], []byte{'\n'}) {
		if string(line) == "LAYOUT=IFDS_BEFORE_DATA" {
			return true
		}
	}
	return false
}

// The original address space is preserved. New values and IFDs follow EOF,
// and the only overwritten bytes are the header's pointer to the first IFD.
// This also preserves shared data and opaque offsets in proprietary records.
func (d *document) rewrite(ctx context.Context, dst io.Writer, page int, changes map[uint16]*replacement) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if page < 0 || page >= len(d.pages) {
		return fmt.Errorf("%w: %d", ErrPageOutOfRange, page)
	}
	if len(changes) == 0 && d.photoRows == nil {
		return streamio.Write(ctx, dst, d.data)
	}
	if d.declaresIFDsBeforeData() {
		return fmt.Errorf("%w: appending TIFF directories would break the declared IFD-before-data layout", metadata.ErrUnsupported)
	}
	tail := directoryTail{size: len(d.data), alignment: d.countSize}
	if err := tail.add(d.photoTail); err != nil {
		return err
	}
	target := d.pages[page]
	records := make([][]byte, 0, len(target.entries))
	if d.photoRows != nil {
		for _, raw := range d.photoRows {
			if _, changed := changes[d.order.Uint16(raw)]; !changed {
				records = append(records, raw)
			}
		}
	} else {
		for _, e := range target.entries {
			if _, changed := changes[e.tag]; !changed {
				records = append(records, e.raw)
			}
		}
	}
	for _, tag := range slices.Sorted(maps.Keys(changes)) {
		if err := ctx.Err(); err != nil {
			return err
		}
		r := changes[tag]
		if r == nil {
			continue
		}
		w := fieldWidth(r.typ)
		if w == 0 || r.count > uint64(len(r.data))/w || r.count*w != uint64(len(r.data)) {
			return fmt.Errorf("tiff: invalid replacement for tag %d", tag)
		}
		raw := make([]byte, d.entrySize)
		d.order.PutUint16(raw, tag)
		d.order.PutUint16(raw[2:], r.typ)
		d.putPointer(raw[4:], r.count)
		v := raw[4+d.pointerSize:]
		if len(r.data) <= len(v) {
			copy(v, r.data)
		} else {
			off, err := tail.appendAligned(r.data)
			if err != nil {
				return err
			}
			d.putPointer(v, off)
		}
		records = append(records, raw)
	}
	if d.entryCount-len(target.entries)+len(records) > maxDirectoryEntries || (!d.big && len(records) > math.MaxUint16) {
		return fmt.Errorf("%w: rewritten TIFF exceeds entry limit", metadata.ErrUnsupported)
	}
	slices.SortStableFunc(records, func(a, b []byte) int { return cmp.Compare(d.order.Uint16(a), d.order.Uint16(b)) })
	table := make([]byte, d.countSize+len(records)*d.entrySize+d.pointerSize)
	if d.big {
		d.order.PutUint64(table, uint64(len(records)))
	} else {
		d.order.PutUint16(table, uint16(len(records)))
	}
	for i, raw := range records {
		copy(table[d.countSize+i*d.entrySize:], raw)
	}
	d.putPointer(table[len(table)-d.pointerSize:], target.next)
	next, err := tail.appendAligned(table)
	if err != nil {
		return err
	}
	for i := page - 1; i >= 0; i-- {
		if err := ctx.Err(); err != nil {
			return err
		}
		raw := d.pages[i].raw
		off, err := tail.appendAligned(raw[:len(raw)-d.pointerSize])
		if err != nil {
			return err
		}
		p := make([]byte, d.pointerSize)
		d.putPointer(p, next)
		if err := tail.add(p); err != nil {
			return err
		}
		next = off
	}
	header := slices.Clone(d.data[:2*d.pointerSize])
	d.putPointer(header[d.pointerSize:], next)
	if err := streamio.Write(ctx, dst, header); err != nil {
		return err
	}
	if err := streamio.Write(ctx, dst, d.data[len(header):]); err != nil {
		return err
	}
	for _, part := range tail.parts {
		if err := streamio.Write(ctx, dst, part); err != nil {
			return err
		}
	}
	return nil
}

// Keep slices of the source and user values, so writing a metadata update
// doesn't require buffering a second copy of the complete TIFF.
type directoryTail struct {
	size, alignment int
	parts           [][]byte
}

func (t *directoryTail) add(b []byte) error {
	if len(b) > imagelimit.MaxBytes-t.size {
		return fmt.Errorf("%w: rewritten TIFF exceeds byte limit", metadata.ErrUnsupported)
	}
	t.size += len(b)
	t.parts = append(t.parts, b)
	return nil
}

func (t *directoryTail) appendAligned(b []byte) (uint64, error) {
	if pad := (-t.size) & (t.alignment - 1); pad != 0 {
		if err := t.add(make([]byte, pad)); err != nil {
			return 0, err
		}
	}
	off := uint64(t.size)
	return off, t.add(b)
}
