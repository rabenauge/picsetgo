package jpegxr

import (
	"bytes"
	"cmp"
	"context"
	"encoding/binary"
	"fmt"
	"math"
	"slices"
	"sort"

	"github.com/rabenauge/picsetgo/internal/jpegxrfile"
	"github.com/rabenauge/picsetgo/metadata"
)

const (
	maxPages   = 4096
	maxEntries = 1 << 18
)

var le = binary.LittleEndian

type span struct{ start, end int }

func (s span) overlaps(other span) bool { return s.start < other.end && other.start < s.end }

type entry [jpegxrfile.EntrySize]byte

func (e entry) tag() uint16   { return le.Uint16(e[:]) }
func (e entry) kind() uint16  { return le.Uint16(e[2:]) }
func (e entry) count() uint32 { return le.Uint32(e[4:]) }
func (e entry) word() uint32  { return le.Uint32(e[8:]) }

func (e entry) scalar() (uint32, bool) {
	if e.count() != 1 {
		return 0, false
	}
	switch e.kind() {
	case 1:
		return uint32(e[8]), true
	case 3:
		return uint32(le.Uint16(e[8:])), true
	case 4:
		return e.word(), true
	default:
		return 0, false
	}
}

type page struct {
	table         span
	next          uint32
	entries       []entry
	guid          []byte
	image, alpha  span
	normalLengths map[uint16]uint32
	width, height int
	orientation   uint32
}

type document struct {
	data      []byte
	pages     []page
	protected []span // Directory tables and codestream ranges, merged and sorted.
}

func parseDocument(ctx context.Context, data []byte) (*document, error) {
	if len(data) < jpegxrfile.HeaderSize || string(data[:3]) != jpegxrfile.Magic || data[3] > 1 {
		return nil, fmt.Errorf("%w: expected a JPEG XR Annex A container", metadata.ErrUnsupported)
	}
	d := &document{data: data}
	source := bytes.NewReader(data)
	seen := make(map[uint32]bool)
	entryCount := 0
	tables := []span{}
	streams := []span{}
	for off := le.Uint32(data[4:]); off != 0; {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if seen[off] {
			return nil, fmt.Errorf("JPEG XR: cyclic IFD at %d", off)
		}
		if len(d.pages) == maxPages {
			return nil, fmt.Errorf("%w: JPEG XR directory limit", metadata.ErrUnsupported)
		}
		seen[off] = true
		raw, err := jpegxrfile.ReadDirectory(source, int64(off), int64(len(data)))
		if err != nil {
			return nil, err
		}
		entryCount += len(raw.Entries) / jpegxrfile.EntrySize
		if entryCount > maxEntries {
			return nil, fmt.Errorf("%w: JPEG XR entry limit", metadata.ErrUnsupported)
		}
		p := page{table: span{int(off), int(off) + 6 + len(raw.Entries)}, next: raw.Next}
		index := make(map[uint16]entry)
		for chunk := range slices.Chunk(raw.Entries, jpegxrfile.EntrySize) {
			e := entry(chunk)
			if _, duplicate := index[e.tag()]; duplicate {
				return nil, fmt.Errorf("JPEG XR: duplicate IFD tag %#04x", e.tag())
			}
			index[e.tag()] = e
			p.entries = append(p.entries, e)
		}
		if err := d.parseImage(&p, index); err != nil {
			return nil, fmt.Errorf("JPEG XR IFD at %d: %w", off, err)
		}
		tables = append(tables, p.table)
		streams = append(streams, p.image)
		if p.alpha.end != 0 {
			streams = append(streams, p.alpha)
		}
		d.pages = append(d.pages, p)
		off = raw.Next
	}
	if len(d.pages) == 0 {
		return nil, fmt.Errorf("JPEG XR: missing image directory")
	}

	sortSpans(tables)
	for i := 1; i < len(tables); i++ {
		if tables[i-1].overlaps(tables[i]) {
			return nil, fmt.Errorf("JPEG XR: overlapping image directories")
		}
	}
	for _, s := range streams {
		if overlapsAny(tables, s) {
			return nil, fmt.Errorf("JPEG XR: image codestream overlaps an IFD")
		}
	}
	all := append(tables, streams...)
	sortSpans(all)
	for _, s := range all {
		n := len(d.protected)
		if n > 0 && s.start <= d.protected[n-1].end {
			d.protected[n-1].end = max(d.protected[n-1].end, s.end)
		} else {
			d.protected = append(d.protected, s)
		}
	}
	for i := range d.pages {
		p := &d.pages[i]
		for _, e := range p.entries {
			if e.tag() == jpegxrfile.PixelFormat {
				guid, err := d.payload(e)
				if err != nil {
					return nil, err
				}
				p.guid = guid
				break
			}
		}
	}
	return d, nil
}

func sortSpans(spans []span) {
	slices.SortFunc(spans, func(a, b span) int { return cmp.Compare(a.start, b.start) })
}

func overlapsAny(ranges []span, s span) bool {
	i := sort.Search(len(ranges), func(i int) bool { return ranges[i].end > s.start })
	return i < len(ranges) && ranges[i].overlaps(s)
}

func (d *document) parseImage(p *page, index map[uint16]entry) error {
	width, widthOK := index[jpegxrfile.Width].scalar()
	height, heightOK := index[jpegxrfile.Height].scalar()
	if !widthOK || !heightOK || min(width, height) == 0 || max(width, height) > math.MaxInt32 {
		return fmt.Errorf("invalid image dimensions")
	}
	p.width, p.height = int(width), int(height)
	if orientation, present := index[jpegxrfile.Orientation]; present {
		o, ok := orientation.scalar()
		if !ok {
			return fmt.Errorf("invalid spatial transformation tag")
		}
		if o <= 7 {
			p.orientation = o
		}
	}
	guid := index[jpegxrfile.PixelFormat]
	if guid.kind() != 1 || guid.count() != 16 {
		return fmt.Errorf("invalid pixel-format GUID")
	}
	imageOff, imageOffOK := index[jpegxrfile.ImageOffset].scalar()
	imageLen, imageLenOK := index[jpegxrfile.ImageLength].scalar()
	if !imageOffOK || !imageLenOK {
		return fmt.Errorf("missing or invalid image codestream tags")
	}
	alphaOffset, hasOffset := index[jpegxrfile.AlphaOffset]
	alphaLength, hasLength := index[jpegxrfile.AlphaLength]
	if hasOffset != hasLength {
		return fmt.Errorf("separate alpha needs both an offset and a length")
	}

	var err error
	limit := uint32(len(d.data))
	if imageLen == 0 && imageOff < limit {
		imageLen = limit - imageOff
		p.setLength(jpegxrfile.ImageLength, imageLen)
	}
	p.image, err = d.codestream(imageOff, imageLen)
	if err != nil {
		return err
	}
	if !hasOffset {
		return nil
	}
	alphaOff, offsetOK := alphaOffset.scalar()
	alphaLen, lengthOK := alphaLength.scalar()
	if !offsetOK || !lengthOK {
		return fmt.Errorf("invalid separate alpha codestream tags")
	}
	if alphaOff == 0 && alphaLen == 0 {
		return nil // Older interleaved files can contain two zero placeholders.
	}
	if alphaOff < limit && alphaLen == limit {
		// jxrlib used to store the end offset instead of the length.
		alphaLen = limit - alphaOff
		p.setLength(jpegxrfile.AlphaLength, alphaLen)
	}
	p.alpha, err = d.codestream(alphaOff, alphaLen)
	if err != nil {
		return err
	}
	if p.alpha.overlaps(p.image) {
		return fmt.Errorf("image and separate alpha codestreams overlap")
	}
	return nil
}

func (p *page) setLength(tag uint16, length uint32) {
	if p.normalLengths == nil {
		p.normalLengths = make(map[uint16]uint32)
	}
	p.normalLengths[tag] = length
}

func (d *document) codestream(off, size uint32) (span, error) {
	limit := uint32(len(d.data))
	if off < jpegxrfile.HeaderSize || off > limit || size > limit-off || size < uint32(len(jpegxrfile.StreamMagic)) {
		return span{}, fmt.Errorf("invalid codestream offset or length")
	}
	if !bytes.HasPrefix(d.data[off:off+size], []byte(jpegxrfile.StreamMagic)) {
		return span{}, fmt.Errorf("invalid codestream signature")
	}
	return span{int(off), int(off + size)}, nil
}

func typeWidth(kind uint16) uint64 {
	switch kind {
	case 1, 2, 6, 7:
		return 1
	case 3, 8:
		return 2
	case 4, 9, 11:
		return 4
	case 5, 10, 12:
		return 8
	default:
		return 0
	}
}

func (d *document) payload(e entry) ([]byte, error) {
	width := typeWidth(e.kind())
	if width == 0 {
		return nil, fmt.Errorf("%w: JPEG XR tag %#x type %d", metadata.ErrUnsupported, e.tag(), e.kind())
	}
	size := uint64(e.count()) * width
	if size <= 4 {
		return e[8 : 8+size], nil
	}
	b, err := d.external(uint64(e.word()), size)
	if err != nil {
		return nil, fmt.Errorf("JPEG XR tag %#x: %w", e.tag(), err)
	}
	return b, nil
}

func (d *document) external(off, size uint64) ([]byte, error) {
	if off&1 != 0 || off < jpegxrfile.HeaderSize || off > uint64(len(d.data)) || size > uint64(len(d.data))-off {
		return nil, fmt.Errorf("invalid value range")
	}
	r := span{int(off), int(off + size)}
	if overlapsAny(d.protected, r) {
		return nil, fmt.Errorf("metadata overlaps an IFD or codestream")
	}
	return d.data[r.start:r.end], nil
}
