package jpeg

import (
	"bytes"
	"context"
	"fmt"
	"io"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/jpegstream"
	"github.com/rabenauge/picsetgo/internal/ultrahdr"
	"github.com/rabenauge/picsetgo/metadata"
)

func (s segment) gainXMP() bool {
	return s.kind == "XMP" && bytes.Contains(s.payload, []byte(ultrahdr.GainNS))
}

var unsafePair = fmt.Errorf("%w: missing, ambiguous or inconsistent JPEG gain map", metadata.ErrUnsupported)

// Plan both codestreams before emitting anything. A privacy edit can resize
// the gain JPEG, then its directory (and therefore the primary JPEG), then
// the MPF offsets. Rendering declarations are never ordinary text packets.
func (d *document) writeUltraHDR(ctx context.Context, w io.Writer, data []byte, edits []replacement, p metadata.Privacy) error {
	gain, err := ultrahdr.Find(ctx, data)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil || gain == nil || d.extended {
		return unsafePair
	}
	second, err := parseJPEG(ctx, data[gain.Offset:gain.Offset+gain.Size])
	if err != nil {
		return err
	}
	if second.extended {
		return unsafePair
	}
	if p != 0 {
		// An unindexed third image might contain further private copies.
		if gain.Offset+gain.Size != len(data) || len(bytes.Trim(data[d.end:gain.Offset], "\x00")) != 0 {
			return unsafePair
		}
	}
	var index segment
	var entries []jpegstream.MPEntry
	for _, s := range d.segments {
		if s.kind != "MPF" {
			continue
		}
		if index.payload != nil {
			return unsafePair
		}
		index = s
		entries, err = jpegstream.MPIndex(s.payload[4:], int64(s.start+8))
		if err != nil || len(entries) != 2 || (entries[0].Size != 0 && entries[0].Size != int64(d.end)) ||
			entries[1].Offset != int64(gain.Offset) || entries[1].Size != int64(gain.Size) {
			return unsafePair
		}
	}
	for _, s := range second.segments {
		if s.kind == "MPF" {
			return unsafePair
		}
	}
	padding := gain.Offset - d.end
	aux, err := second.gainEdits(ctx, p, false, padding, gain.Size, gain.Size)
	if err != nil {
		return err
	}
	if err := second.checkEdits(gain.Size, aux); err != nil {
		return err
	}
	newSize := gain.Size + int(shiftAt(aux, gain.Size))
	primary, err := d.gainEdits(ctx, p, true, padding, gain.Size, newSize)
	if err != nil {
		return err
	}
	edits = append(edits, primary...)
	if err := d.checkEdits(d.end, edits); err != nil {
		return err
	}
	delta := shiftAt(edits, d.end)
	if int64(len(data))+delta+int64(newSize-gain.Size) > imagelimit.MaxBytes {
		return imagelimit.ErrInputTooLarge
	}
	if entries != nil {
		if entries[0].Size != 0 {
			entries[0].Size += delta
		}
		entries[1].Offset += delta
		entries[1].Size = int64(newSize)
		if err := index.relocate(edits, entries); err != nil {
			return err
		}
	}
	for _, e := range aux {
		e.start += gain.Offset
		e.end += gain.Offset
		edits = append(edits, e)
	}
	return writeEdits(ctx, w, data, edits)
}

func (d *document) gainEdits(ctx context.Context, p metadata.Privacy, primary bool, padding, oldSize, newSize int) ([]replacement, error) {
	var edits []replacement
	var err error
	if p != 0 {
		edits, err = d.privacyEdits(ctx, p, true)
		if err != nil {
			return nil, err
		}
	}
	found := false
	for _, s := range d.segments {
		if !s.gainXMP() {
			continue
		}
		if found {
			return nil, unsafePair
		}
		found = true
		xmp := s.payload[len(xmpHeader):]
		if p != 0 && !p.Removes(metadata.StripMetadata) {
			b, err := filterSegment(ctx, s, p)
			if err != nil {
				return nil, err
			}
			if len(b) < len(xmpHeader) {
				return nil, unsafePair
			}
			filtered := b[len(xmpHeader):]
			if !ultrahdr.SameDeclarations(xmp, filtered) {
				return nil, unsafePair
			}
			xmp = filtered
		}
		xmp, err = ultrahdr.EditXMP(xmp, primary, padding, oldSize, newSize, p.Removes(metadata.StripMetadata))
		if err != nil {
			return nil, unsafePair
		}
		if p.Removes(metadata.StripMetadata) && p&metadata.KeepCopyright != 0 {
			if s.opaque {
				return nil, unsafePair
			}
			if rights := s.fields[metadata.Copyright]; len(rights) != 0 {
				xmp, err = rewriteXMP(xmp, metadata.Patch{{Field: metadata.Copyright, Op: metadata.Set, Values: rights}})
				if err != nil {
					return nil, err
				}
			}
		}
		if !bytes.Equal(xmp, s.payload[len(xmpHeader):]) {
			b, err := encodeSegment(s.id, append([]byte(xmpHeader), xmp...))
			if err != nil {
				return nil, err
			}
			edits = append(edits, replacement{start: s.start, end: s.end, data: b})
		}
	}
	return edits, nil
}
