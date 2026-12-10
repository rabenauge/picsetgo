package cameraraw

import (
	"bytes"

	"fmt"
	"io"

	"github.com/rabenauge/picsetgo/internal/photoshopresource"
)

const xmpPrefix = "http://ns.adobe.com/xap/1.0/\x00"

// JPEG APP segments can supply the capture metadata or another, smaller
// thumbnail (notably in RAF). Only inspect markers before the first scan.
func jpegResources(s *source, c candidate, d *document, m map[string]any, left *int64) error {
	it := jpegMarkers{s: s, off: c.offset + 2, end: c.offset + c.length}
	type fragment struct{ off, n int64 }
	var parts []fragment
	var iccBytes int64
	for {
		marker, start, size, err := it.next()
		if err != nil {
			if fatalError(err) {
				return err
			}
			break
		}
		if marker != 0xe1 && marker != 0xe2 && marker != 0xed {
			continue
		}
		prefix, err := s.read(start, min(size, 32))
		if err != nil {
			return err
		}
		switch {
		case marker == 0xe1 && bytes.HasPrefix(prefix, []byte("Exif\x00\x00")):
			if size > *left {
				m["metadataOmitted"] = true
				continue
			}
			*left -= size
			sub, err := s.section(start+6, size-6)
			if err != nil {
				return err
			}
			ex, err := parsePreviewEXIF(sub)
			if err != nil {
				if fatalError(err) {
					return err
				}
				d.warnings = append(d.warnings, fmt.Sprintf("ignored damaged %s EXIF: %v", c.origin, err))
				continue
			}
			if ex == nil {
				continue
			}
			for _, warning := range ex.warnings {
				d.warnings = append(d.warnings, fmt.Sprintf("%s EXIF: %s", c.origin, warning))
			}
			if orientation, ok := ex.meta["orientation"].(int); ok {
				m["previewOrientation"] = orientation
			}
			for k, v := range ex.meta {
				switch k {
				case "sensorWidth", "sensorHeight", "width", "height", "rawFormat", "embeddedPreview", "orientation":
					continue
				}
				if _, ok := m[k]; !ok {
					m[k] = v
				}
			}
			if _, ok := m["exif"]; !ok {
				m["exif"], err = sub.read(0, sub.size)
				if err != nil {
					return err
				}
			}
			for _, thumb := range ex.candidates {
				if thumb.kind != "jpeg" || thumb.raster != nil || thumb.offset < 0 || thumb.length <= 0 || thumb.offset > sub.size || thumb.length > sub.size-thumb.offset {
					continue
				}
				if len(d.candidates) >= 256 {
					return ErrLimit
				}
				thumb.offset += start + 6
				thumb.origin = c.origin + "/EXIF"
				d.candidates = append(d.candidates, thumb)
			}
		case marker == 0xe1 && bytes.HasPrefix(prefix, []byte(xmpPrefix)):
			if _, ok := m["xmp"]; ok {
				continue
			}
			n := size - int64(len(xmpPrefix))
			if n > *left {
				m["metadataOmitted"] = true
				continue
			}
			*left -= n
			m["xmp"], err = s.read(start+int64(len(xmpPrefix)), n)
			if err != nil {
				return err
			}
		case marker == 0xed && bytes.HasPrefix(prefix, []byte("Photoshop 3.0\x00")):
			if _, ok := m["iptc"]; ok {
				continue
			}
			const labelSize = int64(len("Photoshop 3.0\x00"))
			r := io.NewSectionReader(s.r, start+labelSize, size-labelSize)
			if err := jpegIPTC(r, m, left); err != nil {
				if fatalError(err) {
					return err
				}
				d.warnings = append(d.warnings, "ignoring damaged JPEG APP13 metadata: "+err.Error())
			}
		case marker == 0xe2 && len(prefix) >= 14 && string(prefix[:12]) == "ICC_PROFILE\x00":
			if _, ok := m["iccProfile"]; ok {
				continue
			}
			i, count := int(prefix[12]), int(prefix[13])
			if count == 0 || i == 0 || i > count {
				continue
			}
			if parts == nil {
				parts = make([]fragment, count)
			}
			if len(parts) != count || parts[i-1].n != 0 {
				continue
			}
			parts[i-1] = fragment{start + 14, size - 14}
			iccBytes += size - 14
		}
	}
	if len(parts) > 0 {
		if iccBytes > *left {
			m["metadataOmitted"] = true
			return nil
		}
		for _, p := range parts {
			if p.n <= 0 {
				return nil
			}
		}
		*left -= iccBytes
		buf := make([]byte, 0, iccBytes)
		for _, p := range parts {
			b, err := s.read(p.off, p.n)
			if err != nil {
				return err
			}
			buf = append(buf, b...)
		}
		m["iccProfile"], m["iccProfileSize"] = buf, len(buf)
	}
	return nil
}

func jpegIPTC(r *io.SectionReader, m map[string]any, left *int64) error {
	for i := 0; ; i++ {
		pos, err := r.Seek(0, io.SeekCurrent)
		if err != nil {
			return err
		}
		if pos == r.Size() {
			return nil
		}
		if i >= 4096 {
			return ErrLimit
		}
		sig, id, n, err := photoshopresource.Header(r)
		if err != nil {
			return err
		}
		pos, err = r.Seek(0, io.SeekCurrent)
		if err != nil {
			return err
		}
		padded := n + n%2
		if padded > r.Size()-pos {
			return io.ErrUnexpectedEOF
		}
		if sig == "8BIM" && id == 0x0404 {
			if n > *left {
				m["metadataOmitted"] = true
				return nil
			}
			*left -= n
			data := make([]byte, n)
			if _, err = io.ReadFull(r, data); err != nil {
				return err
			}
			m["iptc"] = data
			return nil
		}
		if _, err = r.Seek(padded, io.SeekCurrent); err != nil {
			return err
		}
	}
}
