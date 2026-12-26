package tiff

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/bigtiff"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	stdtiff "golang.org/x/image/tiff"
)

func (d Decoder) decodeBigTIFF(r io.ReaderAt, size int64) (*picsetgo.Image, error) {
	page, err := bigtiff.FirstDirectory(r, size)
	if err != nil {
		return nil, err
	}
	return d.decodeBigPage(page, picsetgo.DecodeLimits{})
}

func (d Decoder) decodeBigPage(page *bigtiff.Directory, l picsetgo.DecodeLimits) (*picsetgo.Image, error) {
	r, err := classicView(page, true)
	if err != nil {
		return nil, err
	}
	img, err := d.decodeImage(r, l)
	if err == nil {
		img.Meta["variant"] = "BigTIFF"
		img.Meta["byteOrder"] = "little"
		if page.Order == binary.BigEndian {
			img.Meta["byteOrder"] = "big"
		}
	}
	return img, err
}

func (d Decoder) bigPages(data []byte) ([]picsetgo.CollectionEntry, error) {
	f, err := bigtiff.Open(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, err
	}
	var entries []picsetgo.CollectionEntry
	var pageCount int
	seen := map[uint64]bool{}
	remaining := len(data)
	for off := f.First; off != 0; {
		if seen[off] {
			return nil, errors.New("tiff: cyclic BigTIFF directory")
		}
		if len(entries) == picsetgo.MaxCollectionEntries {
			return nil, picsetgo.ErrDecodeLimit
		}
		seen[off] = true
		page, err := f.Directory(off)
		if err != nil {
			return nil, err
		}
		remaining -= 16 + len(page.Entries)
		if remaining < 0 {
			return nil, errors.New("tiff: overlapping directories exceed file size")
		}
		info := picsetgo.EntryInfo{Kind: picsetgo.EntryPage, SourceIndex: len(entries), Orientation: page.Orientation()}
		for b := page.Entries; len(b) > 0; b = b[bigtiff.EntrySize:] {
			switch f.Order.Uint16(b) {
			case 256, 257:
				v := page.Scalar(b)
				if v == 0 || v > math.MaxInt {
					return nil, errors.New("tiff: invalid page dimension")
				}
				if f.Order.Uint16(b) == 256 {
					info.Width = int(v)
				} else {
					info.Height = int(v)
				}
			}
		}
		if info.Width == 0 || info.Height == 0 {
			return nil, errors.New("tiff: missing page dimensions")
		}
		// Retain the directory offset only. Strip/tile arrays and pixel data
		// are read on demand for the selected page.
		offset := off
		entries = append(entries, picsetgo.CollectionEntry{Info: info, Decode: func(l picsetgo.DecodeLimits) (*picsetgo.Image, error) {
			p, err := f.Directory(offset)
			if err != nil {
				return nil, err
			}
			img, err := d.decodeBigPage(p, l)
			if err == nil {
				img.Meta["pageIndex"], img.Meta["pageCount"] = info.SourceIndex, pageCount
			}
			return img, err
		}})
		off = page.Next
	}
	pageCount = len(entries)
	return entries, nil
}

// classicView presents just the raster tags to x/image/tiff. The original
// file follows a synthetic classic header, so even a large compressed page
// needs no raster copy. Metadata stays in the original 64-bit address space.
func classicView(p *bigtiff.Directory, pixels bool) (*io.SectionReader, error) {
	fields := make(map[uint16][]uint32)
	var tags []uint16
	extra := 0
	o := p.Order
	for e := p.Entries; len(e) > 0; e = e[bigtiff.EntrySize:] {
		tag := o.Uint16(e)
		limit := 1
		switch tag {
		case 256, 257, 259, 262, 266, 277, 278, 284, 292, 293, 317, 322, 323:
		case 258, 338, 339:
			limit = 4
		case 320:
			limit = 3 * 256
		case 273, 279, 324, 325:
			if !pixels {
				continue
			}
			limit = 1 << 20
		default:
			continue
		}
		if fields[tag] != nil {
			return nil, fmt.Errorf("tiff: duplicate raster tag %d", tag)
		}
		values, err := bigValues(p, e, limit)
		if err != nil {
			return nil, fmt.Errorf("tiff: tag %d: %w", tag, err)
		}
		fields[tag] = values
		tags = append(tags, tag)
		if len(values) > 1 {
			extra += 4 * len(values)
		}
	}
	if v := fields[284]; v != nil && v[0] != 1 {
		return nil, stdtiff.UnsupportedError("planar BigTIFF")
	}
	if v := fields[277]; v != nil && v[0] != uint32(max(1, len(fields[258]))) {
		return nil, errors.New("tiff: inconsistent sample count")
	}
	if w, h := fields[322], fields[323]; w != nil && h != nil && uint64(w[0])*uint64(h[0]) > imagelimit.MaxBytes/8 {
		return nil, picsetgo.ErrDecodeLimit
	}
	slices.Sort(tags)
	pos := 8 + 2 + 12*len(tags) + 4
	headerSize := pos + extra
	if pixels {
		if err := relocateBlocks(fields, p.Source.Size(), uint32(headerSize)); err != nil {
			return nil, err
		}
	}
	// The codec accepts unsigned LONGs for all of these integer tags.
	h := make([]byte, headerSize)
	if o == binary.LittleEndian {
		copy(h, "II")
	} else {
		copy(h, "MM")
	}
	o.PutUint16(h[2:], 42)
	o.PutUint32(h[4:], 8)
	o.PutUint16(h[8:], uint16(len(tags)))
	for i, tag := range tags {
		e := h[10+i*12:]
		o.PutUint16(e, tag)
		o.PutUint16(e[2:], 4)
		v := fields[tag]
		o.PutUint32(e[4:], uint32(len(v)))
		if len(v) == 1 {
			o.PutUint32(e[8:], v[0])
			continue
		}
		o.PutUint32(e[8:], uint32(pos))
		for _, x := range v {
			o.PutUint32(h[pos:], x)
			pos += 4
		}
	}
	return io.NewSectionReader(prefixedTIFF{h, p.Source}, 0, int64(len(h))+p.Source.Size()), nil
}

// relocateBlocks checks the source ranges before moving them past the
// synthetic header. The bounded input plus the header fits in a LONG.
func relocateBlocks(fields map[uint16][]uint32, size int64, shift uint32) error {
	first := func(tag uint16) uint64 {
		if v := fields[tag]; len(v) != 0 {
			return uint64(v[0])
		}
		return 0
	}
	w, h := first(256), first(257)
	if w == 0 || h == 0 {
		return errors.New("tiff: invalid dimensions")
	}
	offsets, counts := fields[273], fields[279]
	var blocks uint64
	if fields[322] != nil || fields[323] != nil || fields[324] != nil || fields[325] != nil {
		tw, th := first(322), first(323)
		if tw == 0 || th == 0 || offsets != nil || counts != nil {
			return errors.New("tiff: invalid tile layout")
		}
		blocks = ((w + tw - 1) / tw) * ((h + th - 1) / th)
		offsets, counts = fields[324], fields[325]
	} else {
		rows := first(278)
		if rows == 0 {
			rows = h
		}
		blocks = (h + rows - 1) / rows
	}
	if uint64(len(offsets)) != blocks || len(offsets) != len(counts) {
		return errors.New("tiff: inconsistent strip or tile arrays")
	}
	for i, off := range offsets {
		if off < 16 || counts[i] == 0 || int64(off)+int64(counts[i]) > size {
			return fmt.Errorf("tiff: invalid strip or tile range %d", i)
		}
		offsets[i] += shift
	}
	return nil
}

type prefixedTIFF struct {
	header []byte
	src    io.ReaderAt
}

func (r prefixedTIFF) ReadAt(buf []byte, off int64) (int, error) {
	if off < 0 {
		return 0, io.ErrUnexpectedEOF
	}
	n := 0
	if off < int64(len(r.header)) {
		n = copy(buf, r.header[off:])
		if n == len(buf) {
			return n, nil
		}
	}
	m, err := r.src.ReadAt(buf[n:], off+int64(n)-int64(len(r.header)))
	return n + m, err
}

func bigValues(p *bigtiff.Directory, e []byte, limit int) ([]uint32, error) {
	o := p.Order
	n := o.Uint64(e[4:])
	if n == 0 || n > uint64(limit) {
		return nil, errors.New("invalid value count")
	}
	typ := o.Uint16(e[2:])
	var width int
	switch typ {
	case 3:
		width = 2
	case 4:
		width = 4
	case 16:
		width = 8
	default:
		return nil, stdtiff.UnsupportedError("BigTIFF field type")
	}
	raw := e[12:20]
	if size := int(n) * width; size > 8 {
		off := o.Uint64(raw)
		if off < 16 || off > uint64(p.Source.Size()) || uint64(size) > uint64(p.Source.Size())-off {
			return nil, io.ErrUnexpectedEOF
		}
		raw = make([]byte, size)
		if _, err := p.Source.ReadAt(raw, int64(off)); err != nil {
			return nil, err
		}
	}
	v := make([]uint32, n)
	for i := range v {
		switch width {
		case 2:
			v[i] = uint32(o.Uint16(raw))
		case 4:
			v[i] = o.Uint32(raw)
		case 8:
			x := o.Uint64(raw)
			if x > math.MaxUint32 {
				return nil, errors.New("value exceeds classic TIFF range")
			}
			v[i] = uint32(x)
		}
		raw = raw[width:]
	}
	return v, nil
}
