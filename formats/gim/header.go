package gim

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/imagereader"
)

type picture struct {
	image, palette surface
	bo             binary.ByteOrder
}

type stream struct {
	r   io.Reader
	pos int
	bo  binary.ByteOrder
}

// The root and picture enclose their children. next points at the first
// child and end points past the entire subtree. All reads move forward so
// configuration probes also work on pipes.
type block struct {
	kind               uint16
	next, content, end int
}

func (s *stream) header(at, n int) ([]byte, error) {
	if at < s.pos {
		return nil, errors.New("overlapping GIM headers")
	}
	if at > s.pos {
		if _, err := io.CopyN(io.Discard, s.r, int64(at-s.pos)); err != nil {
			return nil, err
		}
	}
	s.pos = at + n
	return imagereader.Header(s.r, n)
}

func (s *stream) block(at, limit int) (block, error) {
	if limit-at < 16 {
		return block{}, io.ErrUnexpectedEOF
	}
	b, err := s.header(at, 16)
	if err != nil {
		return block{}, err
	}
	kind := s.bo.Uint16(b)
	size, next, data := s.bo.Uint32(b[4:]), s.bo.Uint32(b[8:]), s.bo.Uint32(b[12:])
	if size < 16 || size > uint32(limit-at) || data < 16 || data > size || next > size {
		return block{}, errors.New("invalid GIM block extent")
	}
	if (kind == 2 || kind == 3) && next < 16 {
		return block{}, errors.New("invalid GIM child offset")
	}
	return block{kind, at + int(next), at + int(data), at + int(size)}, nil
}

func readPicture(r io.Reader, limit int, config bool) (picture, error) {
	var p picture
	b, err := imagereader.Header(r, 16)
	if err != nil {
		return p, err
	}
	p.bo = byteOrder(b)
	if p.bo == nil {
		return p, errors.New("invalid GIM 1.00 signature")
	}
	s := stream{r: r, pos: 16, bo: p.bo}
	root, err := s.block(16, limit)
	if err != nil {
		return p, err
	}
	if root.kind != 2 {
		return p, errors.New("missing GIM root")
	}
	for at := root.next; at < root.end; {
		pic, err := s.block(at, root.end)
		if err != nil {
			return p, err
		}
		at = pic.end
		if pic.kind != 3 {
			continue
		}
		for child := pic.next; child < pic.end; {
			b, err := s.block(child, pic.end)
			if err != nil {
				return p, err
			}
			child = b.end
			switch {
			case b.kind == 4 && p.image.width == 0:
				p.image, err = s.surface(b, false)
				if err != nil || config {
					return p, err
				}
			case b.kind == 5 && p.palette.width == 0 && !config:
				p.palette, err = s.surface(b, true)
				if err != nil {
					return p, err
				}
			}
		}
		break
	}
	if p.image.width == 0 {
		return p, errors.New("missing GIM image in first picture")
	}
	if p.image.indexed() && p.palette.width == 0 {
		return p, errors.New("indexed GIM requires an embedded palette")
	}
	return p, nil
}

type surface struct {
	format, order, width, height, depth, pitch, base, levels, frames int
	extended                                                         bool
}

var formatNames = [...]string{"RGBA5650", "RGBA5551", "RGBA4444", "RGBA8888", "INDEX4", "INDEX8", "INDEX16", "INDEX32", "DXT1", "DXT3", "DXT5"}
var depths = [...]int{16, 16, 16, 32, 4, 8, 16, 32, 4, 8, 8}

func (s surface) formatName() string {
	if s.extended {
		return formatNames[s.format] + "EXT"
	}
	return formatNames[s.format]
}

func (s surface) indexed() bool    { return s.format >= 4 && s.format <= 7 }
func (s surface) compressed() bool { return s.format >= 8 }

func aligned(n, alignment int) int { return ((n + alignment - 1) / alignment) * alignment }

func (s *stream) surface(b block, palette bool) (surface, error) {
	var h surface
	size := b.end - b.content
	if size < 48 {
		return h, io.ErrUnexpectedEOF
	}
	data, err := s.header(b.content, 48)
	if err != nil {
		return h, err
	}
	word := func(off int) int { return int(s.bo.Uint16(data[off:])) }
	h.format, h.order, h.width, h.height, h.depth = word(4), word(6), word(8), word(10), word(12)
	pitchAlign, heightAlign := word(14), word(16)
	h.levels, h.frames = word(42), word(46)
	if h.format >= 0x108 && h.format <= 0x10a {
		h.format -= 0x100
		h.extended = true
	}
	if h.format >= len(formatNames) || (palette && h.format > 3) {
		return h, fmt.Errorf("unsupported GIM pixel format %#x", h.format)
	}
	if h.order > 1 {
		return h, fmt.Errorf("unsupported GIM pixel order %d for %s", h.order, formatNames[h.format])
	}
	if h.depth != depths[h.format] || pitchAlign == 0 || heightAlign == 0 {
		return h, errors.New("invalid GIM bit depth or alignment")
	}
	if err := imagelimit.Dimensions(h.width, h.height); err != nil {
		return h, err
	}

	index, first, end := s.bo.Uint32(data[24:]), s.bo.Uint32(data[28:]), s.bo.Uint32(data[32:])
	count := uint64(h.levels) * uint64(h.frames)
	if word(0) < 48 || uint32(word(0)) > index || count == 0 || uint64(index)+count*4 > uint64(first) || first >= end || end > uint32(size) {
		return h, errors.New("invalid GIM frame table or extent")
	}
	n := 4
	if count > 1 {
		n = 8
	}
	idx, err := s.header(b.content+int(index), n)
	if err != nil {
		return h, err
	}
	start := s.bo.Uint32(idx)
	if count > 1 {
		next := s.bo.Uint32(idx[4:])
		if next > end {
			return h, errors.New("invalid GIM second frame offset")
		}
		end = next
	}
	if start < first || start >= end {
		return h, errors.New("invalid GIM base frame offset")
	}
	h.base = b.content + int(start)
	rows := aligned(h.height, heightAlign)
	h.pitch = aligned((h.width*h.depth+7)/8, pitchAlign)
	if h.compressed() {
		// The declared pitch measures one pixel row; each compressed block
		// contains four such rows. Round partial blocks out to four pixels.
		h.pitch = 4 * aligned(((h.width+3)/4)*h.depth/2, pitchAlign)
		rows = (rows + 3) / 4
	} else if h.order == 1 {
		h.pitch = aligned(h.pitch, 16)
		rows = aligned(rows, 8)
	}
	if uint64(h.pitch)*uint64(rows) > uint64(end-start) {
		return h, errors.New("truncated GIM base raster")
	}
	return h, nil
}
