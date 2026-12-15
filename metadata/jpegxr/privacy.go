package jpegxr

import (
	"context"
	"fmt"
	"io"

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
	budget := maxMetadata
	var spans []span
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
				return fmt.Errorf("%w: selective JPEG XR child directory cleanup", metadata.ErrUnsupported)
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
			if len(raw) > budget {
				return metadataLimit()
			}
			budget -= len(raw)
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
				spans = append(spans, span{start, start + len(value)})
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
	sortSpans(spans)
	for i := 1; i < len(spans); i++ {
		if spans[i-1].overlaps(spans[i]) {
			return fmt.Errorf("%w: shared JPEG XR values", metadata.ErrUnsupported)
		}
	}
	return streamio.Write(ctx, dst, out)
}
