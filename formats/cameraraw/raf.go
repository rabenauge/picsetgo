package cameraraw

import (
	"encoding/binary"
	"fmt"
	"io"
	"strings"
)

const rafMagic = "FUJIFILMCCD-RAW "

// The RAF header names three independent, big-endian sections. Sensor bytes
// are never needed, including on early Super CCD models with a non-TIFF CFA.
func parseRAF(s *source) (*document, error) {
	h, err := s.read(0, 108)
	if err != nil {
		return nil, err
	}
	if string(h[:16]) != rafMagic {
		return nil, fmt.Errorf("camera RAW: invalid RAF signature")
	}
	d := &document{format: "raf", meta: map[string]any{"make": "FUJIFILM"}}
	model, _, _ := strings.Cut(string(h[28:60]), "\x00")
	if model = strings.TrimSpace(model); model != "" {
		d.meta["model"] = model
	}
	type extent struct{ start, end int64 }
	var sections [3]extent
	for i := range sections {
		entry := h[84+8*i:]
		start := int64(binary.BigEndian.Uint32(entry))
		size := int64(binary.BigEndian.Uint32(entry[4:]))
		if size == 0 {
			continue
		}
		if start < 108 || start > s.size || size > s.size-start {
			return nil, fmt.Errorf("camera RAW: invalid RAF section %d", i)
		}
		end := start + size
		for _, prev := range sections[:i] {
			if start < prev.end && prev.start < end {
				return nil, fmt.Errorf("camera RAW: overlapping RAF sections")
			}
		}
		sections[i] = extent{start: start, end: end}
	}
	if jpeg := sections[0]; jpeg.end > jpeg.start {
		d.candidates = append(d.candidates, candidate{kind: "jpeg", origin: "RAF JPEG", offset: jpeg.start, length: jpeg.end - jpeg.start})
	}
	if meta := sections[1]; meta.end > meta.start {
		sub, err := s.section(meta.start, meta.end-meta.start)
		if err != nil {
			return nil, err
		}
		if err := readRAFMetadata(sub, d); err != nil {
			if fatalError(err) {
				return nil, err
			}
			d.warnings = append(d.warnings, "RAF sensor metadata: "+err.Error())
			d.meta["metadataOmitted"] = true
		}
	}
	return d, nil
}

func readRAFMetadata(s *source, d *document) error {
	data, err := s.read(0, 4)
	if err != nil {
		return err
	}
	n := binary.BigEndian.Uint32(data)
	if n > 4096 {
		return ErrLimit
	}
	p := int64(4)
	for range n {
		tag, err := s.read(p, 4)
		if err != nil {
			return err
		}
		size := int64(binary.BigEndian.Uint16(tag[2:]))
		p += 4
		if size > s.size-p {
			return io.ErrUnexpectedEOF
		}
		if binary.BigEndian.Uint16(tag) == 0x100 && size == 4 {
			dims, err := s.read(p, 4)
			if err != nil {
				return err
			}
			h, w := binary.BigEndian.Uint16(dims), binary.BigEndian.Uint16(dims[2:])
			if w != 0 && h != 0 {
				d.meta["sensorWidth"] = int(w)
				d.meta["sensorHeight"] = int(h)
			}
		}
		p += size
	}
	return nil
}
