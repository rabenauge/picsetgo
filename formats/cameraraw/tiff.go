package cameraraw

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"strings"
)

const (
	maxTIFFDirectories = 64
	maxTIFFDepth       = 12
	maxTIFFEntries     = 2048
	maxTIFFMetadata    = 16 << 20
)

type tiffArea struct {
	s         *source
	order     binary.ByteOrder
	base, end int64 // absolute file coordinates, pointers relative to base
}
type tiffField struct {
	typ   uint16
	count uint32
	value []byte // four on-disk bytes, including inline values
}
type tiffDir struct {
	tiffArea
	fields    map[uint16]tiffField
	off, next uint32
}

func tiffOrder(b []byte) binary.ByteOrder {
	switch string(b) {
	case "II":
		return binary.LittleEndian
	case "MM":
		return binary.BigEndian
	}
	return nil
}
func (a tiffArea) read(off, n int64) ([]byte, error) {
	if off < 0 || n < 0 || off > a.end-a.base || n > a.end-a.base-off {
		return nil, io.ErrUnexpectedEOF
	}
	return a.s.read(a.base+off, n)
}
func (a tiffArea) directory(off uint32) (*tiffDir, error) {
	nbuf, err := a.read(int64(off), 2)
	if err != nil {
		return nil, err
	}
	n := int(a.order.Uint16(nbuf))
	if n > maxTIFFEntries {
		return nil, fmt.Errorf("%w: TIFF directory has %d entries", ErrLimit, n)
	}
	data, err := a.read(int64(off)+2, int64(12*n+4))
	if err != nil {
		return nil, err
	}
	d := &tiffDir{tiffArea: a, off: off, next: a.order.Uint32(data[12*n:]), fields: make(map[uint16]tiffField, n)}
	for i := 0; i < n; i++ {
		e := data[12*i:]
		id := a.order.Uint16(e)
		if _, ok := d.fields[id]; ok {
			return nil, fmt.Errorf("duplicate TIFF tag 0x%04x", id)
		}
		d.fields[id] = tiffField{a.order.Uint16(e[2:]), a.order.Uint32(e[4:]), e[8:12]}
	}
	return d, nil
}
func (f tiffField) length() int64 {
	var size int64
	switch f.typ {
	case 1, 2, 6, 7:
		size = 1
	case 3, 8:
		size = 2
	case 4, 9, 11, 13:
		size = 4
	case 5, 10, 12:
		size = 8
	}
	return size * int64(f.count)
}
func (d *tiffDir) data(f tiffField, limit int64) ([]byte, error) {
	n := f.length()
	if n > limit {
		return nil, ErrLimit
	}
	if n <= 4 {
		return f.value[:n], nil
	}
	return d.read(int64(d.order.Uint32(f.value)), n)
}
func (d *tiffDir) number(tag uint16) uint32 {
	f := d.fields[tag]
	if f.count != 1 {
		return 0
	}
	switch f.typ {
	case 3:
		return uint32(d.order.Uint16(f.value))
	case 4, 13:
		return d.order.Uint32(f.value)
	}
	return 0
}
func (d *tiffDir) numbers(id uint16, limit int) ([]uint32, error) {
	f := d.fields[id]
	if f.count == 0 {
		return nil, nil
	}
	if f.typ != 3 && f.typ != 4 && f.typ != 13 {
		return nil, fmt.Errorf("invalid type for TIFF tag 0x%04x", id)
	}
	if f.count > uint32(limit) {
		return nil, ErrLimit
	}
	b, err := d.data(f, int64(limit)*4)
	if err != nil {
		return nil, err
	}
	a := make([]uint32, int(f.count))
	for i := range a {
		if f.typ == 3 {
			a[i] = uint32(d.order.Uint16(b[2*i:]))
		} else {
			a[i] = d.order.Uint32(b[4*i:])
		}
	}
	return a, nil
}
func (d *tiffDir) ascii(id uint16) (string, error) {
	f := d.fields[id]
	if f.typ != 2 || f.count == 0 {
		return "", nil
	}
	if f.count > 4096 {
		return "", fmt.Errorf("oversized TIFF text field 0x%04x", id)
	}
	b, err := d.data(f, 4096)
	if err != nil {
		return "", err
	}
	b, _, _ = bytes.Cut(b, []byte{0})
	return strings.TrimSpace(string(b)), nil
}
func (d *tiffDir) sensor() bool {
	p := d.number(262)
	return p == 32803 || p == 34892 || (d.fields[33421].count == 2 && d.fields[33422].count >= 4)
}

func (d *tiffDir) rawImageIFD() bool {
	if !d.sensor() || d.number(256) == 0 || d.number(257) == 0 {
		return false
	}
	for _, pair := range [][2]uint16{{273, 279}, {324, 325}} {
		off, length := d.fields[pair[0]], d.fields[pair[1]]
		if (off.typ == 3 || off.typ == 4) && (length.typ == 3 || length.typ == 4) && off.count > 0 && off.count == length.count {
			return true
		}
	}
	return false
}

// Nikon DSLR, Z and 1-series bodies write NEF. COOLPIX A and early E
// models also write NEF. The following compact models write NRW. Future
// models can use an explicit hint, after validating an actual sensor IFD.
func nikonFamily(model, hint string) string {
	m := strings.TrimPrefix(strings.ToUpper(model), "NIKON ")
	switch m {
	case "COOLPIX A1000", "COOLPIX B700", "COOLPIX P1000", "COOLPIX P1100", "COOLPIX P330", "COOLPIX P340", "COOLPIX P6000", "COOLPIX P7000", "COOLPIX P7100", "COOLPIX P7700", "COOLPIX P7800", "COOLPIX P950":
		return "nrw"
	case "COOLPIX A", "E5400", "E5700", "E8400", "E8700", "E8800", "DF":
		return "nef"
	}
	if (len(m) > 1 && m[0] == 'D' && m[1] >= '0' && m[1] <= '9') || strings.HasPrefix(m, "Z ") || strings.HasPrefix(m, "Z5") || strings.HasPrefix(m, "Z6") || strings.HasPrefix(m, "1 ") {
		return "nef"
	}
	if hint == "nef" || hint == "nrw" {
		return hint
	}
	return ""
}

type tiffFile struct {
	first     *tiffDir
	format    string
	cr2Sensor uint32
}

func openTIFF(s *source, hint string, exif bool) (*tiffFile, error) {
	if s.size < 8 {
		return nil, nil
	}
	h, err := s.read(0, 8)
	if err != nil {
		return nil, err
	}
	o := tiffOrder(h[:2])
	if o == nil {
		return nil, nil
	}
	a := tiffArea{s, o, 0, s.size}
	magic := o.Uint16(h[2:])
	first := o.Uint32(h[4:])
	f := &tiffFile{}
	switch magic {
	case 42:
	case 0x4f52, 0x5352:
		f.format = "orf"
	case 85:
		if first < 24 || s.size < 24 {
			return nil, nil
		}
		id, err := s.read(8, 16)
		if err != nil {
			return nil, err
		}
		if string(id) != "\x88\xe7\x74\xd8\xf8\x25\x1d\x4d\x94\x7a\x6e\x77\x82\x2b\x5d\x6a" {
			return nil, nil
		}
		f.format = "rw2"
	default:
		return nil, nil
	}
	if exif && magic != 42 {
		return nil, nil
	}
	if first < 8 {
		return nil, nil
	}
	if magic == 42 && !exif && first >= 16 && s.size >= 16 {
		h, err := s.read(8, 8)
		if err != nil {
			return nil, err
		}
		if string(h[:4]) == "CR\x02\x00" {
			raw := o.Uint32(h[4:])
			if raw >= 16 && int64(raw) <= s.size-6 {
				f.format = "cr2"
				f.cr2Sensor = raw
			}
		} else if string(h[:7]) == "MMMMRaw" || (string(h[:4]) == "IIII" && string(h[5:]) == "waR") {
			f.format = "iiq"
		}
	}
	f.first, err = a.directory(first)
	if err != nil {
		if f.format != "" {
			return f, err
		}
		if fatalError(err) && !errors.Is(err, ErrLimit) {
			return nil, err
		}
		return nil, nil
	}
	if exif {
		return f, nil
	}
	if f.format == "rw2" {
		makeName, err := f.first.ascii(271)
		if err != nil {
			return f, err
		}
		if strings.HasPrefix(strings.ToUpper(makeName), "LEICA") {
			f.format = "rwl"
		}
	}
	if f.format != "" {
		return f, nil
	}
	d := f.first
	v := d.fields[50706]
	if v.typ == 1 && v.count == 4 && v.value[0] == 1 {
		f.format = "dng"
		return f, nil
	}
	// Only a recognized vendor paired with evidence of a RAW image can
	// specialize classic TIFF. Next-IFD is also used by ordinary multipage TIFF.
	if !d.sensor() && d.fields[330].count == 0 && !(d.number(262) == 2 && d.fields[273].count == 0 && d.fields[279].count == 1) {
		return nil, nil
	}
	makeName, err := d.ascii(271)
	if err != nil {
		return nil, optionalRecognitionError(err)
	}
	brand := strings.ToUpper(makeName)
	switch {
	case strings.HasPrefix(brand, "NIKON"):
		model, err := d.ascii(272)
		if err != nil {
			return nil, optionalRecognitionError(err)
		}
		f.format = nikonFamily(model, hint)
		if f.format == "" {
			return nil, nil
		}
	case brand == "SONY":
		f.format = "arw"
		model, err := d.ascii(272)
		if err != nil {
			return nil, optionalRecognitionError(err)
		}
		switch model {
		case "DSC-R1":
			f.format = "sr2"
		case "DSC-F828", "DSC-V3":
			ok, err := isSonySRF(d)
			if err != nil {
				return nil, optionalRecognitionError(err)
			}
			if ok {
				f.format = "srf"
				return f, nil
			}
			return nil, nil
		}
	case strings.HasPrefix(brand, "PENTAX"), strings.HasPrefix(brand, "RICOH"):
		f.format = "pef"
	case strings.HasPrefix(brand, "SAMSUNG"):
		f.format = "srw"
	case strings.Contains(brand, "EPSON"):
		f.format = "erf"
	case strings.HasPrefix(brand, "MAMIYA"):
		f.format = "mef"
	case strings.HasPrefix(brand, "HASSELBLAD"):
		// An FFF can use the same CFA layout. Only the explicit 3FR hint
		// disambiguates this family when no format-specific evidence is present.
		if hint != "3fr" {
			return nil, nil
		}
		f.format = "3fr"
	default:
		return nil, nil
	}
	if d.rawImageIFD() {
		return f, nil
	}
	refs, err := d.numbers(330, maxTIFFDirectories)
	if err != nil {
		return nil, optionalRecognitionError(err)
	}
	for _, off := range refs {
		child, err := a.directory(off)
		if err != nil {
			if fatalError(err) && !errors.Is(err, ErrLimit) {
				return nil, err
			}
			continue
		}
		if child.rawImageIFD() {
			return f, nil
		}
	}
	return nil, nil
}
func optionalRecognitionError(err error) error {
	if fatalError(err) && !errors.Is(err, ErrLimit) {
		return err
	}
	return nil
}
func isSonySRF(d *tiffDir) (bool, error) {
	// Both early SRF bodies describe their sensor as RGB with no strip
	// offset and carry a Sony SRF0 directory beginning with its key offset.
	if d.number(262) != 2 || d.fields[273].count != 0 || d.number(279) == 0 || d.number(34665) == 0 {
		return false, nil
	}
	x, err := d.directory(d.number(34665))
	if err != nil {
		return false, err
	}
	m := x.fields[37500]
	if m.typ != 7 || m.count < 18 {
		return false, nil
	}
	b, err := d.read(int64(d.order.Uint32(m.value)), 14)
	if err != nil {
		return false, err
	}
	return d.order.Uint16(b) == 1 && d.order.Uint16(b[2:]) == 3 && d.order.Uint16(b[4:]) == 4 && d.order.Uint32(b[6:]) == 1, nil
}
func identifyTIFF(s *source, hint string) (string, error) {
	f, err := openTIFF(s, hint, false)
	if f == nil {
		return "", err
	}
	return f.format, err
}
func parseTIFF(s *source, hint string) (*document, error) {
	f, err := openTIFF(s, hint, false)
	if f == nil {
		return nil, err
	}
	return inspectTIFF(f, err)
}
func parsePreviewEXIF(s *source) (*document, error) {
	f, err := openTIFF(s, "", true)
	if f == nil && err == nil {
		return nil, errors.New("invalid EXIF TIFF header or first directory")
	}
	if f == nil {
		return nil, err
	}
	return inspectTIFF(f, err)
}

var errTIFFCycle = errors.New("cyclic TIFF directory")

type tiffWalk struct {
	structureErr  error
	sensorSpans   []tiffSpan
	rgbBlocks     map[int][]tiffBlock
	f             *tiffFile
	doc           *document
	seen          map[int64]bool
	active        map[int64]bool
	metadataBytes int64
}

func inspectTIFF(f *tiffFile, err error) (*document, error) {
	d := &document{format: f.format, meta: map[string]any{}}
	if err != nil {
		return d, err
	}
	w := &tiffWalk{f: f, doc: d, seen: map[int64]bool{}, active: map[int64]bool{}}
	w.rgbBlocks = make(map[int][]tiffBlock)
	err = w.walk(f.first, "IFD0", 0, false)
	if err == nil {
		w.restrictPreviews()
		if len(d.candidates) == 0 && w.structureErr != nil {
			err = w.structureErr
		}
	}
	return d, err
}
func (w *tiffWalk) walk(d *tiffDir, name string, depth int, exif bool) error {
	abs := d.base + int64(d.off)
	if w.active[abs] {
		return fmt.Errorf("%w at %d", errTIFFCycle, abs)
	}
	if w.seen[abs] {
		return nil
	}
	if depth > maxTIFFDepth || len(w.seen) >= maxTIFFDirectories {
		return ErrLimit
	}
	w.seen[abs] = true
	w.active[abs] = true
	defer delete(w.active, abs)
	if err := w.metadata(d, name, exif); err != nil {
		return err
	}
	if !exif {
		if err := w.images(d, name); err != nil {
			return err
		}
	}
	if exif {
		return w.maker(d)
	}
	if off := d.number(34665); off != 0 {
		child, err := d.directory(off)
		if err == nil {
			err = w.walk(child, name+".ExifIFD", depth+1, true)
		}
		if err != nil {
			if fatalError(err) || errors.Is(err, errTIFFCycle) {
				return err
			}
			w.omit(name+".ExifIFD", err)
		}
	}
	refs, err := d.numbers(330, maxTIFFDirectories)
	if err != nil {
		if fatalError(err) {
			return err
		}
		w.damagedDirectory(name+".SubIFDs", err)
	}
	for i, off := range refs {
		if err := w.child(d, off, fmt.Sprintf("%s.SubIFD%d", name, i), depth+1); err != nil {
			return err
		}
	}
	// Mamiya ZD stores its SubIFDs in the explicit array and leaves
	// non-directory values in their next-offset fields.
	if d.next != 0 && !(w.f.format == "mef" && strings.Contains(name, ".SubIFD")) {
		return w.child(d, d.next, name+".next", depth+1)
	}
	return nil
}
func (w *tiffWalk) child(d *tiffDir, off uint32, name string, depth int) error {
	child, err := d.directory(off)
	if err != nil {
		if fatalError(err) {
			return err
		}
		w.damagedDirectory(name, err)
		return nil
	}
	return w.walk(child, name, depth, false)
}
func (w *tiffWalk) damagedDirectory(name string, err error) {
	if w.structureErr == nil {
		w.structureErr = fmt.Errorf("%s: %w", name, err)
	}
	w.badPreview(name, err)
}
