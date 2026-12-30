package jpeg

import (
	"bytes"
	"context"
	"fmt"
	"io"

	"github.com/rabenauge/picsetgo/internal/jpegstream"
	"github.com/rabenauge/picsetgo/internal/mpo"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/streamio"
)

// RewriteMPO applies a patch to one zero-based MP index entry.
func (a Adapter) RewriteMPO(ctx context.Context, r io.Reader, w io.Writer, page int, p metadata.Patch) error {
	if err := a.ValidatePatch(p); err != nil {
		return err
	}
	return rewriteView(ctx, r, w, page, func(d *document) ([]replacement, error) {
		if err := d.updateJFIF(p); err != nil {
			return nil, err
		}
		return d.plan(ctx, p, a.NewFieldStandard)
	})
}

// RewriteMPOICC changes only the selected view's color profile.
func (Adapter) RewriteMPOICC(ctx context.Context, r io.Reader, w io.Writer, page int, profile []byte) error {
	return rewriteView(ctx, r, w, page, func(d *document) ([]replacement, error) { return d.iccEdits(profile) })
}

func rewriteView(ctx context.Context, r io.Reader, w io.Writer, page int, plan func(*document) ([]replacement, error)) error {
	data, err := streamio.ReadAll(ctx, r)
	if err != nil {
		return err
	}
	entries, err := mpo.Directory(ctx, bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return err
	}
	if page < 0 || page >= len(entries) {
		return fmt.Errorf("MPO view %d out of range for %d views", page, len(entries))
	}
	var selected *document
	var index segment
	for i, e := range entries {
		d, err := parseJPEG(ctx, data[e.Offset:e.Offset+e.Size])
		if err != nil {
			return fmt.Errorf("MPO view %d: %w", i, err)
		}
		if int64(d.end) != e.Size {
			return jpegstream.ErrMPIndex
		}
		for _, s := range d.segments {
			if s.kind != "MPF" {
				continue
			}
			b := s.payload[4:]
			order, offset := jpegstream.MPHeader(b)
			if order == nil {
				return jpegstream.ErrMPIndex
			}
			rows, _, err := jpegstream.MPDirectory(b, order, offset)
			if err != nil {
				return err
			}
			for ; len(rows) > 0; rows = rows[12:] {
				if order.Uint16(rows) != 0xb002 {
					continue
				}
				if i != 0 || index.payload != nil {
					return jpegstream.ErrMPIndex
				}
				index = s
			}
		}
		if i == page {
			selected = d
		}
	}
	edits, err := plan(selected)
	if err != nil {
		return err
	}
	if err := selected.checkEdits(len(data), edits); err != nil {
		return err
	}
	view := entries[page]
	for i := range edits {
		edits[i].start += int(view.Offset)
		edits[i].end += int(view.Offset)
	}
	delta := shiftAt(edits, len(data))
	for i := range entries {
		// Physical order can differ from MP index order.
		if i == page {
			entries[i].Size += delta
		}
		if entries[i].Offset > view.Offset {
			entries[i].Offset += delta
		}
	}
	if err := index.relocate(edits, entries); err != nil {
		return err
	}
	return writeEdits(ctx, w, data, edits)
}

func shiftAt(edits []replacement, pos int) int64 {
	var shift int64
	for _, e := range edits {
		if e.end <= pos {
			shift += int64(len(e.data) - (e.end - e.start))
		}
	}
	return shift
}

func (s segment) relocate(edits []replacement, entries []jpegstream.MPEntry) error {
	if s.kind != "MPF" {
		return jpegstream.ErrMPIndex
	}
	for i, e := range entries {
		for _, ref := range []uint16{e.Dependent1, e.Dependent2} {
			if int(ref) > len(entries) || int(ref) == i+1 {
				return jpegstream.ErrMPIndex
			}
		}
	}
	// The TIFF byte-order field moves with APP2, independently of SOI.
	base := int64(s.start+8) + shiftAt(edits, s.start)
	return jpegstream.RelocateMPIndex(s.payload[4:], base, entries)
}
