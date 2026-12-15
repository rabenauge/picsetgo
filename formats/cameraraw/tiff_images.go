package cameraraw

import (
	"encoding/binary"
	"fmt"
	"io"
	"math"

	"github.com/rabenauge/picsetgo/internal/exifcomment"
	"github.com/rabenauge/picsetgo/internal/exifgps"
)

// Interchange streams are independent JPEGs. A compressed sensor strip
// is never eligible just because its compression tag says JPEG.
func (w *tiffWalk) images(d *tiffDir, name string) error {
	p := d.number(262)
	spp := d.number(277)
	role := d.number(254)
	if (w.f.format == "rw2" || w.f.format == "rwl") && d == w.f.first {
		w.dimension(d, 2, 3)
		w.blob(d, 46, "Panasonic.JpgFromRaw")
		off := d.number(0x118)
		if off == 0 {
			off = d.number(273)
		}
		if off != 0 && int64(off) < d.end-d.base {
			w.sensorSpans = append(w.sensorSpans, tiffSpan{d.base + int64(off), d.end})
		}
		return nil
	}
	orfMosaic := w.f.format == "orf" && d == w.f.first && spp == 1 && p == 1 && d.number(258) > 8
	srfMosaic := w.f.format == "srf" && d == w.f.first
	cr2Mosaic := w.f.cr2Sensor != 0 && d.off == w.f.cr2Sensor
	if orfMosaic || srfMosaic || cr2Mosaic || d.sensor() {
		if role == 0 && w.doc.meta["sensorWidth"] == nil {
			w.dimension(d, 256, 257)
			if w.doc.meta["sensorWidth"] != nil {
				w.doc.meta["sensorByteOrder"] = "little"
				if d.order == binary.BigEndian {
					w.doc.meta["sensorByteOrder"] = "big"
				}
				if n := d.number(258); n > 0 && n <= 64 {
					w.doc.meta["sensorBitDepth"] = int(n)
				}
				if spp > 0 && spp <= 64 {
					w.doc.meta["sensorChannels"] = int(spp)
				}
				if p == 32803 {
					w.doc.meta["sensorColorModel"] = "CFA"
				}
				if v := d.number(259); v != 0 {
					w.doc.meta["sensorCompression"] = int(v)
				}
			}
		}
		return w.sensorBlocks(d)
	}
	if role > 1 || (d.fields[262].count != 0 && p != 2 && p != 6 && p != 1 && p != 0) {
		return nil
	}
	// APP1 primary EXIF contains capture metadata.
	if w.f.format == "" && name == "IFD0" {
		return nil
	}
	if d.fields[513].count != 0 && d.fields[514].count != 0 {
		w.pair(d, 513, 514, name+".JPEGInterchangeFormat")
	}
	comp := d.number(259)
	if comp == 6 || comp == 7 {
		// CR2 IFD0 uses one baseline JPEG strip without a photometry tag.
		if (p == 6 || p == 2) && (spp == 0 || spp == 3) || w.f.format == "cr2" && d == w.f.first {
			if rows := d.number(278); rows == 0 || rows >= d.number(257) {
				w.jpegBlock(d, 273, 279, name+".JPEGStrip")
			}
			if d.number(322) >= d.number(256) && d.number(323) >= d.number(257) {
				w.jpegBlock(d, 324, 325, name+".JPEGTile")
			}
		}
	} else if p == 2 && spp == 3 {
		if err := w.renderedTIFF(d, name); err != nil {
			if fatalError(err) {
				return err
			}
			w.badPreview(name, err)
		}
	}
	return nil
}
func (w *tiffWalk) dimension(d *tiffDir, width, height uint16) {
	x, y := d.number(width), d.number(height)
	if x > 0 && y > 0 && x <= 0x7fffffff && y <= 0x7fffffff {
		w.doc.meta["sensorWidth"] = int(x)
		w.doc.meta["sensorHeight"] = int(y)
	}
}
func (w *tiffWalk) pair(d *tiffDir, offset, length uint16, name string) {
	off, n := d.number(offset), d.number(length)
	if off == 0 || n == 0 {
		return
	}
	w.jpeg(d, int64(off), int64(n), name)
}

// A JPEG strip/tile can be returned as the full preview only if its
// coded dimensions agree with the page dimensions in this directory.
func (w *tiffWalk) jpegBlock(d *tiffDir, offset, length uint16, name string) {
	before := len(w.doc.candidates)
	w.pair(d, offset, length, name)
	if len(w.doc.candidates) > before {
		c := &w.doc.candidates[before]
		x, y := d.number(256), d.number(257)
		if x > 0x7fffffff || y > 0x7fffffff {
			w.doc.candidates = w.doc.candidates[:before]
			w.badPreview(name, fmt.Errorf("invalid TIFF block dimensions"))
			return
		}
		c.width = int(x)
		c.height = int(y)
	}
}
func (w *tiffWalk) blob(d *tiffDir, tag uint16, name string) {
	f := d.fields[tag]
	if (f.typ != 1 && f.typ != 7) || f.count <= 4 {
		return
	}
	w.jpeg(d, int64(d.order.Uint32(f.value)), int64(f.count), name)
}
func (w *tiffWalk) jpeg(d *tiffDir, off, n int64, name string) {
	if n > d.end-d.base-off {
		w.badPreview(name, io.ErrUnexpectedEOF)
		return
	}
	w.doc.candidates = append(w.doc.candidates, candidate{kind: "jpeg", offset: d.base + off, length: n, origin: name, orientation: ifdOrientation(d)})
}
func ifdOrientation(d *tiffDir) int {
	n := d.number(274)
	if n >= 1 && n <= 8 {
		return int(n)
	}
	return 0
}

// MakerNote pointers use manufacturer-specific bases. Directories with
// note-relative offsets are confined to the declared note, except for
// documented EXIF-relative external image blocks (e.g. Epson R-D1).
func (w *tiffWalk) maker(d *tiffDir) error {
	f := d.fields[37500]
	if f.typ != 7 || f.count < 16 {
		return nil
	}
	pos := int64(d.order.Uint32(f.value))
	end := pos + int64(f.count)
	if end > d.end-d.base {
		return io.ErrUnexpectedEOF
	}
	h, err := d.read(pos, 16)
	if err != nil {
		return err
	}
	a := tiffArea{s: d.s, order: d.order, base: d.base + pos, end: d.base + end}
	switch {
	case string(h[:7]) == "Nikon\x00\x02":
		a.base += 10
		a.order = tiffOrder(h[10:12])
		if a.order == nil || a.order.Uint16(h[12:14]) != 42 {
			return nil
		}
		head, err := a.read(4, 4)
		if err != nil {
			return err
		}
		m, err := a.directory(a.order.Uint32(head))
		if err != nil {
			return err
		}
		return w.previewIFD(m, 0x0011, "Nikon.PreviewIFD")
	case string(h[:8]) == "OLYMPUS\x00":
		a.order = tiffOrder(h[8:10])
		if a.order == nil {
			return nil
		}
		m, err := a.directory(12)
		if err != nil {
			return err
		}
		w.blob(m, 0x100, "Olympus.ThumbnailImage")
		if off := m.number(0x2020); off != 0 {
			cs, err := a.directory(off)
			if err != nil {
				return err
			}
			if cs.number(0x100) == 1 {
				w.pair(cs, 0x101, 0x102, "Olympus.CameraSettings.PreviewImage")
			}
		}
	case string(h[:6]) == "EPSON\x00" || string(h[:6]) == "OLYMP\x00":
		m, err := d.directory(uint32(pos + 8))
		if err != nil {
			return err
		}
		if string(h[:6]) == "EPSON\x00" {
			if err := w.epson(m); err != nil {
				return err
			}
		}
		w.blob(m, 0x100, "Olympus.ThumbnailImage")
		w.pair(m, 0x88, 0x89, "Olympus.PreviewImage")
	case string(h[:4]) == "AOC\x00":
		o := tiffOrder(h[4:6])
		if o == nil {
			return nil
		}
		a = d.tiffArea
		a.order = o
		m, err := a.directory(uint32(pos + 6))
		if err != nil {
			return err
		}
		w.pair(m, 4, 3, "Pentax.PreviewImage")
	case w.f.format == "srw":
		m, err := a.directory(0)
		if err != nil {
			return err
		}
		return w.previewIFD(m, 0x35, "Samsung.PreviewIFD")
	case w.f.format == "cr2":
		m, err := d.directory(uint32(pos))
		if err != nil {
			return err
		}
		sensor := m.fields[0xe0]
		if sensor.typ == 3 && sensor.count >= 3 && sensor.count <= 100 {
			b, err := m.data(sensor, 200)
			if err != nil {
				return err
			}
			x, y := m.order.Uint16(b[2:]), m.order.Uint16(b[4:])
			if x > 0 && y > 0 {
				w.doc.meta["sensorWidth"] = int(x)
				w.doc.meta["sensorHeight"] = int(y)
			}
		}
	case w.f.format == "iiq" && (string(h[:7]) == "MMMMRaw" || string(h[:4]) == "IIII" && string(h[5:8]) == "waR"):
		return w.phaseOne(a, h)
	}
	return nil
}
func (w *tiffWalk) previewIFD(d *tiffDir, tag uint16, name string) error {
	off := d.number(tag)
	if off == 0 {
		return nil
	}
	p, err := d.directory(off)
	if err != nil {
		return err
	}
	w.pair(p, 513, 514, name)
	return nil
}

// Phase One's private directory stores 16-byte entries and a tag count
// after its byte-order/signature header. Sensor data is an opaque payload.
func (w *tiffWalk) phaseOne(a tiffArea, h []byte) error {
	a.order = tiffOrder(h[:2])
	off := int64(a.order.Uint32(h[8:]))
	nbuf, err := a.read(off, 8)
	if err != nil {
		return err
	}
	n := a.order.Uint32(nbuf)
	if n > maxTIFFEntries {
		return ErrLimit
	}
	data, err := a.read(off+8, int64(n)*16)
	if err != nil {
		return err
	}
	for i := uint32(0); i < n; i++ {
		e := data[16*i:]
		tag := a.order.Uint32(e)
		if tag == 0x10f {
			size := int64(a.order.Uint32(e[8:]))
			start := a.base + int64(a.order.Uint32(e[12:]))
			if size > 0 && start < a.end {
				w.sensorSpans = append(w.sensorSpans, tiffSpan{start, min(start+size, a.end)})
			}
		}
		if (tag == 0x108 || tag == 0x109) && a.order.Uint32(e[8:]) == 4 {
			v := a.order.Uint32(e[12:])
			if v == 0 || v > 0x7fffffff {
				continue
			}
			if tag == 0x108 {
				w.doc.meta["sensorWidth"] = int(v)
			} else {
				w.doc.meta["sensorHeight"] = int(v)
			}
		}
	}
	return nil
}
func (w *tiffWalk) metadata(d *tiffDir, name string, exif bool) error {
	if d != w.f.first && !exif {
		return nil
	}
	for _, t := range []struct {
		id  uint16
		key string
	}{{271, "make"}, {272, "model"}, {306, "dateTime"}, {36867, "dateTimeOriginal"}, {36881, "offsetTimeOriginal"}, {42016, "imageID"}, {42033, "cameraSerial"}, {42035, "lensMake"}, {42036, "lensModel"}, {42037, "lensSerial"}} {
		s, err := d.ascii(t.id)
		if err != nil {
			if fatalError(err) {
				return err
			}
			w.omit(t.key, err)
			continue
		}
		if s != "" {
			w.doc.meta[t.key] = s
		}
	}
	if d == w.f.first && d.number(0x8825) != 0 {
		gps, err := d.directory(d.number(0x8825))
		if err == nil {
			err = w.gps(gps)
		}
		if err != nil {
			if fatalError(err) {
				return err
			}
			w.omit("GPS", err)
		}
	}
	for _, t := range []struct {
		id  uint16
		key string
	}{
		{0x9209, "flash"}, {0x9207, "meteringMode"}, {0x8822, "exposureProgram"},
		{0xa403, "whiteBalance"}, {0xa405, "focalLength35mm"}, {0xa210, "focalPlaneResolutionUnit"},
	} {
		if f := d.fields[t.id]; f.typ == 3 && f.count == 1 {
			w.doc.meta[t.key] = int(d.number(t.id))
		}
	}
	if v := d.number(40961); v > 0 {
		w.doc.meta["colorSpace"] = int(v)
	}
	if v := d.number(296); v > 0 {
		w.doc.meta["resolutionUnit"] = int(v)
	}
	if iso := d.number(34855); iso > 0 {
		w.doc.meta["iso"] = int(iso)
	}
	if o := ifdOrientation(d); o != 0 {
		w.doc.meta["orientation"] = o
		w.doc.meta["orientationSource"] = name
	}
	for _, t := range []struct {
		id  uint16
		key string
	}{
		{33434, "exposureTime"}, {33437, "fNumber"}, {37386, "focalLength"}, {282, "xResolution"}, {283, "yResolution"},
		{0x9204, "exposureCompensation"}, {0x9206, "focusDistance"}, {0xa20e, "focalPlaneXResolution"}, {0xa20f, "focalPlaneYResolution"},
	} {
		f := d.fields[t.id]
		kind := uint16(5)
		if t.id == 0x9204 {
			kind = 10
		}
		if f.typ != kind || f.count != 1 {
			continue
		}
		b, err := d.data(f, 8)
		if err != nil {
			if fatalError(err) {
				return err
			}
			w.omit(t.key, err)
			continue
		}
		den := d.order.Uint32(b[4:])
		if den == 0 {
			w.omit(t.key, fmt.Errorf("zero TIFF rational denominator"))
			continue
		}
		num := d.order.Uint32(b)
		switch {
		case kind == 10:
			w.doc.meta[t.key] = float64(int32(num)) / float64(int32(den))
		case t.id == 0x9206 && num == 0:
			continue // Unknown subject distance.
		case t.id == 0x9206 && num == math.MaxUint32:
			w.doc.meta[t.key] = "infinity"
		default:
			w.doc.meta[t.key] = float64(num) / float64(den)
		}
	}
	for _, t := range []struct {
		id  uint16
		key string
	}{{700, "xmp"}, {33723, "iptc"}, {34675, "iccProfile"}, {exifcomment.Tag, "exifUserComment"}} {
		f := d.fields[t.id]
		if f.count == 0 {
			continue
		}
		if f.typ != 1 && f.typ != 7 && !(t.id == 33723 && f.typ == 4) {
			continue
		}
		if t.id == exifcomment.Tag && (!exif || f.typ != 7 || f.count > exifcomment.MaxBytes) {
			continue
		}
		if f.length() > maxTIFFMetadata-w.metadataBytes {
			w.omit(t.key, fmt.Errorf("metadata exceeds byte budget"))
			continue
		}
		b, err := d.data(f, maxTIFFMetadata-w.metadataBytes)
		if err != nil {
			if fatalError(err) {
				return err
			}
			w.omit(t.key, err)
			continue
		}
		w.metadataBytes += int64(len(b))
		w.doc.meta[t.key] = b
		if t.id == exifcomment.Tag {
			if value, ok := exifcomment.Decode(b, d.order); ok {
				w.doc.meta["comments"] = value
			} else {
				delete(w.doc.meta, "comments")
			}
		}
	}
	return nil
}

// Only read the three bounded GPS measurements. The GPS IFD is a leaf.
func (w *tiffWalk) gps(d *tiffDir) error {
	for _, t := range []struct {
		id    uint16
		key   string
		count uint32
	}{
		{2, "gpsLatitude", 3}, {4, "gpsLongitude", 3}, {6, "gpsAltitude", 1},
	} {
		f := d.fields[t.id]
		if f.typ != 5 || f.count != t.count {
			continue
		}
		raw, err := d.data(f, 24)
		if err != nil {
			return err
		}
		ref := d.fields[t.id-1]
		var sign []byte
		if t.id == 6 && ref.typ == 1 && ref.count == 1 {
			sign = ref.value[:1]
		}
		if t.id != 6 && ref.typ == 2 && ref.count == 2 {
			sign = ref.value[:2]
		}
		if v, ok := exifgps.Measurement(t.id, d.order, raw, sign); ok {
			w.doc.meta[t.key] = v
		} else {
			w.omit(t.key, fmt.Errorf("invalid GPS measurement"))
		}
	}
	return nil
}

func (w *tiffWalk) omit(key string, err error) {
	w.doc.meta["metadataOmitted"] = true
	w.doc.warnings = append(w.doc.warnings, "omitting "+key+": "+err.Error())
}

// Epson R-D1 changes the leading JPEG byte in its tagged preview from
// 0xff to 0xee. ExifTool restores it on extraction. Supply the original
// section with just its SOI byte restored and keep the remaining data lazy.
func (w *tiffWalk) epson(d *tiffDir) error {
	before := len(w.doc.candidates)
	w.blob(d, 0x280, "Epson.PreviewImage")
	if len(w.doc.candidates) == before {
		return nil
	}
	c := &w.doc.candidates[before]
	off, n := c.offset, c.length
	c.raster = func() (io.ReaderAt, int64, error) {
		h, err := d.s.read(off, 3)
		if err != nil {
			return nil, 0, err
		}
		if string(h) == "\xee\xd8\xff" {
			return &tiffRaster{header: []byte{0xff}, blocks: []tiffBlock{{1, off + 1, n - 1}}, r: d.s.r}, n, nil
		}
		return io.NewSectionReader(d.s.r, off, n), n, nil
	}
	return nil
}
