package jpegxr

import (
	"context"
	"fmt"
	"io"
	"slices"

	"github.com/rabenauge/picsetgo/internal/jpegxrfile"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/packet"
	"github.com/rabenauge/picsetgo/metadata/internal/streamio"
)

// Sanitize rebuilds the active directory chain at its original offsets and
// retains only live payloads. Alpha and image codestreams are never relocated.
func (Adapter) Sanitize(ctx context.Context, src io.Reader, dst io.Writer, p metadata.Privacy) error {
	if err := p.Validate(); err != nil {
		return err
	}
	data, err := streamio.ReadAll(ctx, src)
	if err != nil {
		return err
	}
	d, err := parseDocument(ctx, data)
	if err != nil {
		return err
	}
	out := make([]byte, len(data))
	copy(out, data[:jpegxrfile.HeaderSize])
	s := scrubber{document: d, out: out, policy: p, budget: maxMetadata}
	for _, page := range d.pages {
		for _, s := range []span{page.image, page.alpha} {
			copy(out[s.start:s.end], data[s.start:s.end])
		}
		table := out[page.table.start:page.table.end]
		count := 0
		for _, e := range page.entries {
			if err := ctx.Err(); err != nil {
				return err
			}
			tag := e.tag()
			switch tag {
			case tagEXIF, tagGPS:
				if p.Removes(metadata.StripMetadata) || tag == tagGPS && p.Removes(metadata.RemoveGPS) {
					continue
				}
				if err := s.child(ctx, e); err != nil {
					return err
				}
			case tagCopyright:
				if p.Removes(metadata.RemovePersonalData) && p&metadata.KeepCopyright == 0 {
					continue
				}
			case tagAuthors, tagHost, tagDescription, tagPageName:
				if p.Removes(metadata.RemovePersonalData) {
					continue
				}
			case tagDate:
				if p.Removes(metadata.RemoveHistory) {
					continue
				}
			case tagICC, tagXMP, tagIPTC:
			default:
				if p.Removes(metadata.StripMetadata) && tag&0xff00 != 0xbc00 {
					continue
				}
			}
			raw, err := d.payload(e)
			if err != nil {
				return err
			}
			if err := s.reserve(e.word(), len(raw), len(raw) > 4); err != nil {
				return err
			}
			value := raw
			switch tag {
			case tagXMP:
				value, err = packet.SanitizeXMP(raw, p, maxMetadata)
			case tagIPTC:
				value, err = packet.SanitizeIIM(raw, p, maxMetadata)
			}
			if err != nil {
				return err
			}
			if value == nil {
				continue
			}
			if len(value) > len(raw) || len(value) != len(raw) && typeWidth(e.kind()) != 1 {
				return fmt.Errorf("%w: JPEG XR packet layout", metadata.ErrUnsupported)
			}
			if len(value) != len(raw) {
				le.PutUint32(e[4:], uint32(len(value)))
			}
			if len(value) > 4 {
				start := int(e.word())
				copy(out[start:], value)
			} else {
				clear(e[8:])
				copy(e[8:], value)
			}
			copy(table[2+count*jpegxrfile.EntrySize:], e[:])
			count++
		}
		le.PutUint16(table, uint16(count))
		le.PutUint32(table[2+count*jpegxrfile.EntrySize:], page.next)
	}
	spans := s.spans
	sortSpans(spans)
	for i := 1; i < len(spans); i++ {
		if spans[i-1].overlaps(spans[i]) {
			return fmt.Errorf("%w: shared JPEG XR values", metadata.ErrUnsupported)
		}
	}
	return streamio.Write(ctx, dst, out)
}

type scrubber struct {
	*document
	out    []byte
	policy metadata.Privacy
	budget int
	spans  []span
}

func (s *scrubber) reserve(off uint32, size int, external bool) error {
	if size > s.budget {
		return metadataLimit()
	}
	s.budget -= size
	if external {
		s.spans = append(s.spans, span{int(off), int(off) + size})
	}
	return nil
}

// JPEG XR child IFDs have no trailing next-directory pointer. Compact the
// surviving rows at their original offset, leaving removed bytes zeroed.
// Reserve discarded payloads too, so another tag cannot restore them.
func (s *scrubber) child(ctx context.Context, pointer entry) error {
	if pointer.kind() != 4 || pointer.count() != 1 {
		return fmt.Errorf("%w: JPEG XR EXIF pointer", metadata.ErrUnsupported)
	}
	off := pointer.word()
	header, err := s.external(uint64(off), 2)
	if err != nil {
		return err
	}
	size := 2 + int(le.Uint16(header))*jpegxrfile.EntrySize
	raw, err := s.external(uint64(off), uint64(size))
	if err != nil {
		return err
	}
	if err = s.reserve(off, size, true); err != nil {
		return err
	}
	table := s.out[int(off) : int(off)+size]
	count := 0
	for row := range slices.Chunk(raw[2:], jpegxrfile.EntrySize) {
		if err := ctx.Err(); err != nil {
			return err
		}
		e := entry(row)
		value, err := s.payload(e)
		if err != nil {
			return err
		}
		if len(value) > 4 {
			if err = s.reserve(e.word(), len(value), true); err != nil {
				return err
			}
		}
		if pointer.tag() != tagGPS {
			if packet.PrivateEXIFTag(e.tag(), s.policy) {
				continue
			}
			switch e.tag() {
			case 0xa005: // Only ExifIFD can point to an interoperability IFD.
				if pointer.tag() != tagEXIF {
					return fmt.Errorf("%w: nested JPEG XR interoperability directory", metadata.ErrUnsupported)
				}
				if err = s.child(ctx, e); err != nil {
					return err
				}
			case tagEXIF, tagGPS, tagXMP, tagIPTC, 273, 279, 324, 325, 330, 513, 514, 34377:
				return fmt.Errorf("%w: indirect JPEG XR EXIF data", metadata.ErrUnsupported)
			}
		}
		if len(value) > 4 {
			copy(s.out[int(e.word()):], value)
		}
		copy(table[2+count*jpegxrfile.EntrySize:], e[:])
		count++
	}
	le.PutUint16(table, uint16(count))
	return nil
}
