package cameraraw

import (
	"encoding/binary"
	"errors"
	"io"
	"slices"
	"sort"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

// A virtual classic TIFF keeps a small generated directory followed by
// validated pixel blocks. The codec cannot follow tags back into the RAW.
type tiffBlock struct{ start, source, size int64 }
type tiffRaster struct {
	header []byte
	blocks []tiffBlock
	r      io.ReaderAt
}

func (r *tiffRaster) ReadAt(p []byte, off int64) (int, error) {
	if off < 0 {
		return 0, io.ErrUnexpectedEOF
	}
	var n int
	if off < int64(len(r.header)) {
		n = copy(p, r.header[off:])
		off += int64(n)
	}
	i := sort.Search(len(r.blocks), func(i int) bool { return r.blocks[i].start+r.blocks[i].size > off })
	for n < len(p) && i < len(r.blocks) {
		b := r.blocks[i]
		within := off - b.start
		next := min(int64(len(p)-n), b.size-within)
		got, err := r.r.ReadAt(p[n:n+int(next)], b.source+within)
		n += got
		off += int64(got)
		if err != nil && !(err == io.EOF && int64(got) == next) {
			return n, err
		}
		if int64(got) != next {
			return n, io.ErrUnexpectedEOF
		}
		i++
	}
	if n < len(p) {
		return n, io.EOF
	}
	return n, nil
}

func (w *tiffWalk) renderedTIFF(d *tiffDir, name string) error {
	// Only unsigned, chunky RGB with a known sample layout is a rendered page.
	if v := d.number(284); d.fields[284].count != 0 && v != 1 {
		return nil
	}
	if v := d.number(266); d.fields[266].count != 0 && v != 1 {
		return nil
	}
	comp := d.number(259)
	switch comp {
	case 1, 5, 8, 32946, 32773:
	default:
		return nil
	}
	pred := d.number(317)
	if d.fields[317].count != 0 && pred != 1 && pred != 2 {
		return nil
	}
	bits, err := d.numbers(258, 3)
	if err != nil {
		return err
	}
	if len(bits) != 3 || (bits[0] != 8 && bits[0] != 16) || bits[0] != bits[1] || bits[0] != bits[2] {
		return nil
	}
	if f := d.fields[339]; f.count != 0 {
		v, err := d.numbers(339, 3)
		if err != nil {
			return err
		}
		for _, format := range v {
			if format != 1 {
				return nil
			}
		}
	}
	width, height := d.number(256), d.number(257)
	if width == 0 || height == 0 {
		return nil
	}
	if uint64(width)*uint64(height) > imagelimit.MaxBytes/8 {
		return ErrLimit
	}
	useTiles := d.fields[324].count != 0
	offsetTag, countTag := uint16(273), uint16(279)
	bw, bh := width, d.number(278)
	if bh == 0 || bh > height {
		bh = height
	}
	if useTiles {
		offsetTag, countTag = 324, 325
		bw, bh = d.number(322), d.number(323)
		if bw < 8 || bh < 8 {
			return nil
		}
	}
	across, down := (uint64(width)+uint64(bw)-1)/uint64(bw), (uint64(height)+uint64(bh)-1)/uint64(bh)
	if across*down > 8192 || uint64(bw)*uint64(bh) > imagelimit.MaxBytes/8 {
		return ErrLimit
	}
	// Bound total padded pixels too, including partial tiles at the edges.
	if across*down > imagelimit.MaxBytes/8/(uint64(bw)*uint64(bh)) {
		return ErrLimit
	}
	n := int(across * down)
	offsets, err := d.numbers(offsetTag, 8192)
	if err != nil {
		return err
	}
	counts, err := d.numbers(countTag, 8192)
	if err != nil {
		return err
	}
	if len(offsets) != n || len(counts) != n {
		w.badPreview(name, errors.New("invalid TIFF block count"))
		return nil
	}
	for i, off := range offsets {
		size := int64(counts[i])
		if size == 0 || size > d.end-d.base-int64(off) {
			w.badPreview(name, io.ErrUnexpectedEOF)
			return nil
		}
		rows := uint64(bh)
		if !useTiles && i == n-1 {
			rows = uint64(height) - uint64(bh)*uint64(i)
		}
		if comp == 1 && uint64(size) != rows*uint64(bw)*3*uint64(bits[0]/8) {
			w.badPreview(name, errors.New("invalid RGB strip or tile size"))
			return nil
		}
	}
	type tag struct {
		id, typ uint16
		v       []uint32
	}
	var tags []tag
	one := func(id, typ uint16, val uint32) { tags = append(tags, tag{id, typ, []uint32{val}}) }
	one(256, 4, width)
	one(257, 4, height)
	tags = append(tags, tag{258, 3, bits})
	one(259, 3, comp)
	one(262, 3, 2)
	one(277, 3, 3)
	if useTiles {
		one(322, 4, bw)
		one(323, 4, bh)
	} else {
		one(278, 4, bh)
	}
	if pred == 2 {
		one(317, 3, pred)
	}
	positions := make([]uint32, n)
	tags = append(tags, tag{offsetTag, 4, positions}, tag{countTag, 4, counts})
	sort.Slice(tags, func(i, j int) bool { return tags[i].id < tags[j].id })
	dataStart := 8 + 2 + 12*len(tags) + 4
	end := dataStart
	for _, t := range tags {
		size := 2
		if t.typ == 4 {
			size = 4
		}
		bytes := len(t.v) * size
		if bytes > 4 {
			end += bytes
		}
	}
	r := &tiffRaster{header: make([]byte, end), r: d.s.r, blocks: make([]tiffBlock, n)}
	size := int64(end)
	for i, off := range offsets {
		positions[i] = uint32(size)
		r.blocks[i] = tiffBlock{size, d.base + int64(off), int64(counts[i])}
		size += int64(counts[i])
		if size > imagelimit.MaxBytes {
			return ErrLimit
		}
	}
	h := r.header
	o := d.order
	if o == binary.LittleEndian {
		copy(h, "II")
	} else {
		copy(h, "MM")
	}
	o.PutUint16(h[2:], 42)
	o.PutUint32(h[4:], 8)
	o.PutUint16(h[8:], uint16(len(tags)))
	for i, t := range tags {
		e := h[10+12*i:]
		o.PutUint16(e, t.id)
		o.PutUint16(e[2:], t.typ)
		o.PutUint32(e[4:], uint32(len(t.v)))
		step := 2
		if t.typ == 4 {
			step = 4
		}
		b := e[8:]
		if len(t.v)*step > 4 {
			o.PutUint32(b, uint32(dataStart))
			b = h[dataStart:]
			dataStart += len(t.v) * step
		}
		for j, v := range t.v {
			if step == 2 {
				o.PutUint16(b[2*j:], uint16(v))
			} else {
				o.PutUint32(b[4*j:], v)
			}
		}
	}
	for i, blocks := range w.rgbBlocks {
		other := w.doc.candidates[i]
		if other.width == int(width) && other.height == int(height) && slices.Equal(blocks, r.blocks) {
			return nil
		}
	}
	w.rgbBlocks[len(w.doc.candidates)] = r.blocks
	w.doc.candidates = append(w.doc.candidates, candidate{kind: "tiff", origin: name + ".RGB", width: int(width), height: int(height), orientation: ifdOrientation(d), raster: func() (io.ReaderAt, int64, error) { return r, size, nil }})
	return nil
}
