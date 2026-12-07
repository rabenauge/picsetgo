package cameraraw

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/rabenauge/picsetgo/internal/bmff"
)

const (
	canonUUID   = "\x85\xc0\xb6\x87\x82\x0f\x11\xe0\x81\x11\xf4\xce\x46\x2b\x6a\x48"
	previewUUID = "\xea\xf4\x2b\x5e\x1c\x98\x4b\x88\xb9\xfb\xb7\xdc\x40\x6e\x4d\x16"
	xmpUUID     = "\xbe\x7a\xcf\xcb\x97\xa9\x42\xe8\x9c\x71\x99\x94\x91\xe3\xaf\xac"
	maxCR3Boxes = 4096
)

type cr3Box struct {
	name       string
	start, end int64 // payload bounds after the 8- or 16-byte BMFF header
}

func (b cr3Box) read(s *source, off, n int64) ([]byte, error) {
	if off < 0 || off > b.end-b.start || n < 0 || n > b.end-b.start-off {
		return nil, io.ErrUnexpectedEOF
	}
	return s.read(b.start+off, n)
}

type cr3Parser struct {
	s     *source
	count int
}

func (p *cr3Parser) boxAt(off, end int64) (cr3Box, error) {
	if p.count >= maxCR3Boxes {
		return cr3Box{}, ErrLimit
	}
	p.count++
	parent := cr3Box{start: off, end: end}
	h, err := parent.read(p.s, 0, 8)
	if err != nil {
		return cr3Box{}, err
	}
	if binary.BigEndian.Uint32(h) == 1 {
		extended, err := parent.read(p.s, 8, 8)
		if err != nil {
			return cr3Box{}, err
		}
		h = append(h, extended...)
	}
	header, size, err := bmff.Header(h, uint64(end-off))
	if err != nil {
		return cr3Box{}, fmt.Errorf("camera RAW: CR3 box %.4q: %w", h[4:8], err)
	}
	return cr3Box{name: string(h[4:8]), start: off + int64(header), end: off + int64(size)}, nil
}

func (p *cr3Parser) boxes(off, end int64) ([]cr3Box, error) {
	var boxes []cr3Box
	if off > end {
		return nil, io.ErrUnexpectedEOF
	}
	for off < end {
		b, err := p.boxAt(off, end)
		if err != nil {
			return nil, err
		}
		boxes = append(boxes, b)
		off = b.end
	}
	return boxes, nil
}

func identifyOther(s *source) (string, error) {
	if s.size < 8 {
		return "", nil
	}
	h, err := s.read(0, min(s.size, 16))
	if err != nil {
		return "", err
	}
	if string(h) == rafMagic {
		return "raf", nil
	}
	if string(h[4:8]) != "ftyp" {
		return "", nil
	}
	p := cr3Parser{s: s}
	ftyp, err := p.boxAt(0, s.size)
	if err != nil {
		return unclaimedContainer(err)
	}
	n := ftyp.end - ftyp.start
	if n < 8 || n > 4096 || n%4 != 0 {
		return "", nil
	}
	brands, err := s.read(ftyp.start, n)
	if err != nil {
		return "", err
	}
	canon := false
	for i := 0; i < len(brands); i += 4 {
		if i == 4 {
			continue
		}
		switch string(brands[i : i+4]) {
		case "crx ":
			canon = true
		case "heic", "heix", "hevc", "hevx", "avif", "avis", "mif1", "msf1", "miaf":
			return "", nil
		}
	}
	if !canon {
		return "", nil
	}
	// The same brand can occur in Canon movies, whose CNCV version identifies CRM.
	for off := ftyp.end; off < s.size; {
		b, err := p.boxAt(off, s.size)
		if err != nil {
			return unclaimedContainer(err)
		}
		if b.name == "moov" {
			claimed, err := p.hasCanonStillLayout(b)
			if err != nil {
				return unclaimedContainer(err)
			}
			if claimed {
				return "cr3", nil
			}
		}
		off = b.end
	}
	return "", nil
}

func (p *cr3Parser) hasCanonStillLayout(moov cr3Box) (bool, error) {
	boxes, err := p.boxes(moov.start, moov.end)
	if err != nil {
		return false, err
	}
	for _, b := range boxes {
		if b.name != "uuid" {
			continue
		}
		id, err := b.read(p.s, 0, 16)
		if err != nil {
			return false, err
		}
		if string(id) != canonUUID {
			continue
		}
		children, err := p.boxes(b.start+16, b.end)
		if err != nil {
			return false, err
		}
		marker := false
		for _, c := range children {
			switch c.name {
			case "CNCV":
				v, err := c.read(p.s, 0, min(c.end-c.start, 12))
				return strings.HasPrefix(string(v), "CanonCR3"), err
			case "CMT1", "THMB":
				marker = true
			}
		}
		if marker {
			return true, nil
		}
	}
	return false, nil
}

func unclaimedContainer(err error) (string, error) {
	if fatalError(err) {
		return "", err
	}
	return "", nil
}

func parseOther(s *source, format string) (*document, error) {
	switch format {
	case "raf":
		return parseRAF(s)
	case "cr3":
		return parseCR3(s)
	default:
		return nil, fmt.Errorf("camera RAW: unsupported container %q", format)
	}
}

func parseCR3(s *source) (*document, error) {
	p := cr3Parser{s: s}
	top, err := p.boxes(0, s.size)
	if err != nil {
		return nil, err
	}
	d := &document{format: "cr3", meta: map[string]any{"make": "Canon"}}
	var media []cr3Box
	for _, b := range top {
		if b.name == "mdat" {
			media = append(media, b)
		}
	}
	for _, b := range top {
		switch b.name {
		case "moov":
			children, err := p.boxes(b.start, b.end)
			if err != nil {
				return nil, err
			}
			for _, child := range children {
				var err error
				switch child.name {
				case "uuid":
					err = p.canonMetadata(child, d)
				case "trak":
					var c *candidate
					c, err = p.stillTrack(child, media)
					if c != nil {
						d.candidates = append(d.candidates, *c)
					}
				}
				if err != nil {
					if fatalError(err) {
						return nil, err
					}
					d.warnings = append(d.warnings, "CR3 "+child.name+": "+err.Error())
				}
			}
		case "uuid":
			if err := p.topUUID(b, d); err != nil {
				if fatalError(err) {
					return nil, err
				}
				d.warnings = append(d.warnings, "CR3 UUID: "+err.Error())
			}
		}
	}
	return d, nil
}

func (p *cr3Parser) canonMetadata(box cr3Box, d *document) error {
	id, err := box.read(p.s, 0, 16)
	if err != nil {
		return err
	}
	if string(id) != canonUUID {
		return nil
	}
	boxes, err := p.boxes(box.start+16, box.end)
	if err != nil {
		return err
	}
	for _, b := range boxes {
		var err error
		switch b.name {
		case "THMB":
			err = p.boxJPEG(b, d)
		case "CMT1", "CMT2", "CMT3":
			err = p.cmt(b, d)
			if err != nil {
				d.meta["metadataOmitted"] = true
			}
		}
		if err != nil {
			if fatalError(err) {
				return err
			}
			d.warnings = append(d.warnings, "CR3 "+b.name+": "+err.Error())
		}
	}
	return nil
}

func (p *cr3Parser) cmt(b cr3Box, d *document) error {
	if b.end-b.start > 1<<20 {
		d.meta["metadataOmitted"] = true
		return nil
	}
	sub, err := p.s.section(b.start, b.end-b.start)
	if err != nil {
		return err
	}
	if b.name == "CMT3" {
		return cr3SensorInfo(sub, d)
	}
	exif, err := parsePreviewEXIF(sub)
	if err != nil {
		return err
	}
	if exif == nil {
		return errors.New("invalid TIFF metadata")
	}
	for k, v := range exif.meta {
		// CMT directories carry distributed metadata; publish their typed values.
		if _, binaryValue := v.([]byte); !binaryValue {
			d.meta[k] = v
		}
	}
	d.warnings = append(d.warnings, exif.warnings...)
	return nil
}

// CMT3 is a standalone TIFF whose first IFD uses Canon MakerNote tag IDs.
func cr3SensorInfo(s *source, d *document) error {
	f, err := openTIFF(s, "", true)
	if err != nil {
		return err
	}
	if f == nil {
		return errors.New("invalid CMT3 directory")
	}
	dir := f.first
	tag := dir.fields[0xe0]
	if tag.typ != 3 || tag.count < 3 {
		return nil
	}
	data, err := dir.data(tag, 65535)
	if err != nil {
		return err
	}
	if int(dir.order.Uint16(data)) != len(data) {
		return errors.New("inconsistent Canon SensorInfo size")
	}
	w, h := int16(dir.order.Uint16(data[2:])), int16(dir.order.Uint16(data[4:]))
	if w > 0 && h > 0 {
		d.meta["sensorWidth"] = int(w)
		d.meta["sensorHeight"] = int(h)
	}
	return nil
}

func (p *cr3Parser) topUUID(b cr3Box, d *document) error {
	id, err := b.read(p.s, 0, 16)
	if err != nil {
		return err
	}
	switch string(id) {
	case previewUUID:
		boxes, err := p.boxes(b.start+24, b.end)
		if err != nil {
			return err
		}
		for _, box := range boxes {
			if box.name == "PRVW" {
				if err := p.boxJPEG(box, d); err != nil {
					return err
				}
			}
		}
	case xmpUUID:
		if _, ok := d.meta["xmp"]; ok {
			return nil
		}
		n := b.end - b.start - 16
		if n > 1<<20 {
			d.meta["metadataOmitted"] = true
			return nil
		}
		xmp, err := b.read(p.s, 16, n)
		if err != nil {
			return err
		}
		d.meta["xmp"] = bytes.TrimRight(xmp, "\x00")
	}
	return nil
}

func (p *cr3Parser) boxJPEG(b cr3Box, d *document) error {
	h, err := b.read(p.s, 0, 16)
	if err != nil {
		return err
	}
	// PRVW and THMB version zero carry a JPEG after the 16-byte header.
	if binary.BigEndian.Uint32(h) != 0 {
		return nil
	}
	wh, lenOff := 4, 8
	if b.name == "PRVW" {
		wh, lenOff = 6, 12
	}
	w, hgt := int(binary.BigEndian.Uint16(h[wh:])), int(binary.BigEndian.Uint16(h[wh+2:]))
	n := int64(binary.BigEndian.Uint32(h[lenOff:]))
	if w == 0 || hgt == 0 || n == 0 || n > b.end-b.start-16 {
		return errors.New("invalid JPEG bounds")
	}
	d.candidates = append(d.candidates, candidate{kind: "jpeg", origin: "CR3 " + b.name, offset: b.start + 16, length: n, width: w, height: hgt})
	return nil
}
