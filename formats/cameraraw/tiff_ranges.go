package cameraraw

import (
	"fmt"
	"sort"
)

type tiffSpan struct{ start, end int64 }

// Strip and tile counts in some RAWs are nominal uncompressed sizes
// (Hasselblad H3D, for example). Clip to EOF; these ranges only exclude
// candidates, they are never read by the preview decoder.
func (w *tiffWalk) sensorBlocks(d *tiffDir) error {
	for _, tags := range [][2]uint16{{273, 279}, {324, 325}} {
		offsets, err := d.numbers(tags[0], 16384)
		if err != nil {
			return err
		}
		counts, err := d.numbers(tags[1], 16384)
		if err != nil {
			return err
		}
		if w.f.format == "srf" && d == w.f.first && len(offsets) == 0 {
			continue
		} // encrypted Sony SRF offsets are not TIFF strip pointers
		if len(counts) != len(offsets) {
			return fmt.Errorf("sensor offset/count array mismatch in IFD at %d", d.off)
		}
		if len(w.sensorSpans)+len(offsets) > 32768 {
			return ErrLimit
		}
		for i, off := range offsets {
			start := d.base + int64(off)
			end := min(d.end, start+int64(counts[i]))
			if start < end {
				w.sensorSpans = append(w.sensorSpans, tiffSpan{start, end})
			}
		}
	}
	return nil
}
func (w *tiffWalk) restrictPreviews() {
	spans := w.sensorSpans
	sort.Slice(spans, func(i, j int) bool { return spans[i].start < spans[j].start })
	merged := spans[:0]
	for _, s := range spans {
		if len(merged) > 0 && s.start <= merged[len(merged)-1].end {
			last := &merged[len(merged)-1]
			last.end = max(last.end, s.end)
		} else {
			merged = append(merged, s)
		}
	}
	overlaps := func(off, n int64) bool {
		i := sort.Search(len(merged), func(i int) bool { return merged[i].end > off })
		return i < len(merged) && merged[i].start < off+n
	}
	out := w.doc.candidates[:0]
	for i, c := range w.doc.candidates {
		blocked := false
		if blocks := w.rgbBlocks[i]; len(blocks) > 0 {
			for _, b := range blocks {
				if overlaps(b.source, b.size) {
					blocked = true
					break
				}
			}
		} else {
			blocked = overlaps(c.offset, c.length)
		}
		if blocked {
			w.badPreview(c.origin, fmt.Errorf("preview overlaps sensor data"))
			continue
		}
		out = append(out, c)
	}
	w.doc.candidates = out
}
func (w *tiffWalk) badPreview(name string, err error) {
	err = fmt.Errorf("%s: %w", name, err)
	if w.doc.previewErr == nil {
		w.doc.previewErr = err
	}
	w.doc.warnings = append(w.doc.warnings, err.Error())
}
