package tiff

import (
	"context"
	"fmt"
	"io"

	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/packet"
	"github.com/rabenauge/picsetgo/metadata/internal/streamio"
)

// Sanitize covers every page, regardless of the adapter's selected read page.
func (Adapter) Sanitize(ctx context.Context, src io.Reader, dst io.Writer, p metadata.Privacy) error {
	if err := p.Validate(); err != nil {
		return err
	}
	data, err := streamio.ReadAll(ctx, src)
	if err != nil {
		return err
	}
	out, err := sanitize(ctx, data, p, false)
	if err != nil {
		return err
	}
	return streamio.Write(ctx, dst, out)
}

// SanitizeEXIF processes a bare TIFF payload. In EXIF the directory after
// IFD0 holds a thumbnail. In standalone TIFF it is another full image.
func SanitizeEXIF(ctx context.Context, data []byte, p metadata.Privacy) ([]byte, error) {
	if err := p.Validate(); err != nil {
		return nil, err
	}
	if p.Removes(metadata.StripMetadata) && p&metadata.KeepCopyright == 0 {
		return nil, nil
	}
	if len(data) > maxMetadata {
		return nil, fmt.Errorf("%w: oversized EXIF", metadata.ErrUnsupported)
	}
	return sanitize(ctx, data, p, true)
}

// Build into zeroed storage at original offsets. Old directories, dead
// values, padding and thumbnails must not survive as unreferenced bytes.
type scrubber struct {
	*document
	ctx       context.Context
	policy    metadata.Privacy
	out, used []byte
	exif      bool
	remaining int
}

func sanitize(ctx context.Context, data []byte, p metadata.Privacy, exif bool) ([]byte, error) {
	d, err := parseDocument(ctx, data)
	if err != nil {
		return nil, err
	}
	if d.declaresIFDsBeforeData() {
		return nil, fmt.Errorf("%w: cloud optimized TIFF", metadata.ErrUnsupported)
	}
	s := scrubber{document: d, ctx: ctx, policy: p, exif: exif, out: make([]byte, len(data)), used: make([]byte, (len(data)+7)/8), remaining: maxRangeChecks}
	copy(s.out, data[:2*d.pointerSize])
	for i, page := range d.pages {
		if exif && i > 0 && p.Removes(metadata.RemoveThumbnails) {
			break
		}
		if exif && p.Removes(metadata.RemoveThumbnails) {
			page.next = 0
		}
		if err := s.directory(page, 0); err != nil {
			return nil, err
		}
	}
	if exif && p.Removes(metadata.StripMetadata) && d.order.Uint16(s.out[d.pages[0].offset:]) == 0 {
		return nil, nil
	}
	return s.out, ctx.Err()
}

// Reject aliasing of kept ranges. A malicious directory must never cause a
// rewritten tag or nested directory to overwrite a strip, tile or other tag.
func (s *scrubber) reserve(off uint64, n int) error {
	if !s.inBounds(off, uint64(n)) {
		return fmt.Errorf("tiff: invalid retained range")
	}
	for i := int(off); i < int(off)+n; i++ {
		mask := byte(1 << (i % 8))
		if s.used[i/8]&mask != 0 {
			return fmt.Errorf("%w: overlapping TIFF ranges", metadata.ErrUnsupported)
		}
		s.used[i/8] |= mask
	}
	return nil
}

func (s *scrubber) child(off uint64, tag uint16) error {
	if off == 0 {
		return nil
	}
	raw, n, err := s.table(off)
	if err != nil {
		return err
	}
	if n > maxDirectoryEntries-s.entryCount || s.pointer(raw[len(raw)-s.pointerSize:]) != 0 {
		return fmt.Errorf("%w: complex EXIF directory", metadata.ErrUnsupported)
	}
	s.entryCount += n
	page := directory{offset: off, raw: raw}
	for i := range n {
		start := s.countSize + i*s.entrySize
		e, err := s.readEntry(raw[start : start+s.entrySize])
		if err != nil {
			return err
		}
		page.entries = append(page.entries, e)
	}
	return s.directory(page, tag)
}

func (s *scrubber) directory(page directory, parent uint16) error {
	if err := s.reserve(page.offset, len(page.raw)); err != nil {
		return err
	}
	table := s.out[page.offset:]
	n := 0
	tags := map[uint16]entry{}
	for _, e := range page.entries {
		if err := s.ctx.Err(); err != nil {
			return err
		}
		switch e.tag {
		case 273, 279, 324, 325, 513, 514:
			if parent != 0 {
				return fmt.Errorf("%w: image data in nested directory", metadata.ErrUnsupported)
			}
			tags[e.tag] = e
		case 330, 519, 520, 521:
			return fmt.Errorf("%w: TIFF SubIFDs or indirect JPEG tables", metadata.ErrUnsupported)
		}
		if e.data == nil {
			return fmt.Errorf("%w: unknown TIFF type %d", metadata.ErrUnsupported, e.typ)
		}
		if len(e.data) > s.pointerSize {
			if err := s.reserve(s.pointer(e.raw[4+s.pointerSize:]), len(e.data)); err != nil {
				return err
			}
		}
		if e.tag == 270 && s.policy.Removes(metadata.RemovePersonalData) {
			structural, err := structuralDescription(e.data)
			if err != nil {
				return err
			}
			if structural {
				return fmt.Errorf("%w: structural TIFF description", metadata.ErrUnsupported)
			}
		}
		if s.drop(e.tag, parent) {
			continue
		}
		switch e.tag {
		case 34665, 34853, 40965:
			if e.count != 1 || (e.typ != 4 && e.typ != 13 && e.typ != 16 && e.typ != 18) || (parent != 0 && !(parent == 34665 && e.tag == 40965)) {
				return fmt.Errorf("%w: complex EXIF pointer", metadata.ErrUnsupported)
			}
			if err := s.child(s.unsignedAt(e, 0), e.tag); err != nil {
				return err
			}
		default:
			if e.typ == 13 || e.typ == 18 {
				return fmt.Errorf("%w: private directory reference", metadata.ErrUnsupported)
			}
		}
		value := e.data
		var err error
		switch e.tag {
		case xmpTag:
			value, err = packet.SanitizeXMP(value, s.policy, maxMetadata)
		case 33723:
			if e.typ != 1 && e.typ != 7 {
				return fmt.Errorf("%w: non-byte TIFF IPTC", metadata.ErrUnsupported)
			}
			value, err = packet.SanitizeIIM(value, s.policy, maxMetadata)
		case 34377:
			value, err = packet.SanitizeResources(s.ctx, value, s.policy, nil)
		}
		if err != nil {
			return err
		}
		if value == nil {
			continue
		}
		if len(value) > len(e.data) {
			return fmt.Errorf("%w: filtered packet exceeds TIFF allocation", metadata.ErrUnsupported)
		}
		pos := s.countSize + n*s.entrySize
		next := table[pos : pos+s.entrySize]
		copy(next, e.raw[:4+s.pointerSize])
		if len(value) != len(e.data) {
			if fieldWidth(e.typ) != 1 {
				return fmt.Errorf("%w: non-byte TIFF packet", metadata.ErrUnsupported)
			}
			s.putPointer(next[4:], uint64(len(value)))
		}
		v := next[4+s.pointerSize:]
		if len(value) <= s.pointerSize {
			copy(v, value)
		} else {
			copy(v, e.raw[4+s.pointerSize:])
			copy(s.out[s.pointer(v):], value)
		}
		n++
	}
	if s.big {
		s.order.PutUint64(table, uint64(n))
	} else {
		s.order.PutUint16(table, uint16(n))
	}
	s.putPointer(table[s.countSize+n*s.entrySize:], page.next)
	if parent != 0 || s.exif && s.policy.Removes(metadata.RemoveThumbnails) {
		return nil
	}
	for _, pair := range [][2]uint16{{273, 279}, {324, 325}, {513, 514}} {
		offsets, counts := tags[pair[0]], tags[pair[1]]
		if offsets.count != counts.count || offsets.count > uint64(s.remaining) {
			return fmt.Errorf("%w: missing or excessive TIFF raster counts", metadata.ErrUnsupported)
		}
		s.remaining -= int(offsets.count)
		for i := range offsets.count {
			off, size := s.unsignedAt(offsets, i), s.unsignedAt(counts, i)
			if size == 0 {
				continue
			}
			if err := s.reserve(off, int(size)); err != nil {
				return err
			}
			copy(s.out[off:off+size], s.data[off:off+size])
		}
	}
	return nil
}

func (s *scrubber) drop(tag, parent uint16) bool {
	p := s.policy
	if tag == 33432 {
		return p.Removes(metadata.RemovePersonalData) && p&metadata.KeepCopyright == 0
	}
	if p.Removes(metadata.StripMetadata) {
		if (tag == 700 || tag == 33723 || tag == 34377) && p&metadata.KeepCopyright != 0 {
			return false
		}
		if s.exif {
			return true
		}
		// Keep image layout, sample interpretation, compression and color tags.
		switch tag {
		case 254, 255, 256, 257, 258, 259, 262, 263, 264, 265, 266, 273, 274, 277, 278, 279, 280, 281, 284, 290, 291, 292, 293, 297, 301, 317, 318, 319, 320, 321, 322, 323, 324, 325, 326, 327, 328, 332, 333, 334, 336, 337, 338, 339, 340, 341, 342, 343, 344, 345, 346, 347, 512, 513, 514, 515, 517, 518, 529, 530, 531, 532, 34675, 34712, 32997, 32998:
			return false
		}
		return true
	}
	if parent == 34853 {
		return false
	}
	switch tag {
	case 273, 279, 324, 325, 513, 514:
		return s.exif && p.Removes(metadata.RemoveThumbnails)
	case 34853, 33550, 33922, 34264, 34735, 34736, 34737:
		return p.Removes(metadata.RemoveGPS)
	case 0xa431, 0xc62f, 0xfde8:
		return p.Removes(metadata.RemoveCameraSerial)
	case 0xa435:
		return p.Removes(metadata.RemoveLensSerial)
	case 0x9286, 0x9c9c:
		return p.Removes(metadata.RemoveComments)
	case 0x927c:
		return p.Removes(metadata.RemoveGPS | metadata.RemoveCameraSerial | metadata.RemoveLensSerial | metadata.RemoveThumbnails | metadata.RemoveHistory | metadata.RemoveComments)
	case 306, 0x9213, 0xa420, 0x935c:
		return p.Removes(metadata.RemoveHistory)
	case 269, 270, 285, 315, 316, 32781, 0x9003, 0x9004, 0x9010, 0x9011, 0x9012, 0xa430, 0x9c9d, 0x9c9e, 0x9c9f, 0x9290, 0x9291, 0x9292:
		return p.Removes(metadata.RemovePersonalData)
	}
	return false
}
