package iff

import (
	"encoding/binary"
	"fmt"
	"math"
	"slices"

	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/animation"
)

func (g *group) animHeader() ([]byte, error) {
	var h []byte
	for _, c := range g.chunks {
		if c.id() == "ANHD" {
			if h != nil || len(c.data()) < 24 {
				return nil, fmt.Errorf("%w: short or duplicate ANHD", metadata.ErrUnsupported)
			}
			h = c.data()
		}
	}
	return h, nil
}

// Match the ANIM decoder’s 100 ms fallback for missing or zero delays.
func ticks(h []byte) uint32 {
	if h != nil {
		if v := binary.BigEndian.Uint32(h[14:]); v != 0 {
			return v
		}
	}
	return 6
}

func (d *document) playback(m *metadata.Metadata) error {
	if len(d.frames) == 0 {
		return nil
	}
	be := binary.BigEndian
	if m.Width == 0 {
		if dims, _ := d.frames[0].initialBitmap(); dims != nil {
			m.Width, m.Height = int(be.Uint16(dims)), int(be.Uint16(dims[2:]))
		}
	}
	a := &metadata.AnimationMetadata{}
	for i, g := range d.frames {
		h, err := g.animHeader()
		if err != nil {
			return err
		}
		info := metadata.AnimationFrameMetadata{Width: m.Width, Height: m.Height, Ticks: ticks(h), TimeBase: 60, Fields: m.FrameFields[i]}
		var offset metadata.FrameOffset
		if h != nil {
			if w, v := be.Uint16(h[2:]), be.Uint16(h[4:]); w != 0 && v != 0 {
				info.Width, info.Height = int(w), int(v)
			}
			offset = metadata.FrameOffset{X: int(int16(be.Uint16(h[6:]))), Y: int(int16(be.Uint16(h[8:])))}
		}
		if title := info.Fields[metadata.Title]; len(title) > 0 {
			if a.FrameNames == nil {
				a.FrameNames = make([]string, len(d.frames))
			}
			a.FrameNames[i] = title[0]
		}
		a.FrameMetadata = append(a.FrameMetadata, info)
		a.FrameOffsets = append(a.FrameOffsets, offset)
	}
	animation.Finish(m, a)
	return nil
}

// A few initial frames wrap the bitmap in a second ILBM. As in the
// decoder, its outer FORM owns the animation header.
func (g *group) initialBitmap() ([]byte, int) {
	var dims []byte
	body, nested := -1, -1
	for i, c := range g.chunks {
		switch {
		case c.id() == "BMHD":
			dims = c.data()[:4]
		case c.id() == "BODY":
			body = i
		case c.bitmap != nil:
			if nested != -1 {
				return nil, -1
			}
			nested = i
		}
	}
	if dims == nil && body < 0 && nested >= 0 {
		dims, _ = g.chunks[nested].bitmap.initialBitmap()
		return dims, nested
	}
	if body < 0 {
		return nil, -1
	}
	return dims, body
}

// Only the first full bitmap can omit ANHD. Insert an operation-zero
// header if it needs an explicit duration, keeping BODY and DLTA intact.
func (g *group) insertHeader() ([]byte, error) {
	dims, i := g.initialBitmap()
	if dims == nil {
		return nil, fmt.Errorf("%w: missing initial ANIM bitmap", metadata.ErrUnsupported)
	}
	raw := make([]byte, 48)
	copy(raw, "ANHD")
	binary.BigEndian.PutUint32(raw[4:], 40)
	copy(raw[10:], dims)
	g.chunks = slices.Insert(g.chunks, i, chunk{raw: raw})
	return raw[8:], nil
}

func (d *document) editPlayback(p metadata.Patch) (metadata.Patch, error) {
	e, err := animation.Split(p, "iff", len(d.frames))
	if err != nil || len(e.Frames) == 0 {
		return e.Other, err
	}
	var start uint64
	be := binary.BigEndian
	for i, g := range d.frames {
		h, err := g.animHeader()
		if err != nil {
			return nil, err
		}
		t, changed := e.Frames[i]
		if h == nil {
			if i != 0 || d.count >= maxChunks {
				return nil, fmt.Errorf("%w: missing ANHD for frame %d", metadata.ErrUnsupported, i)
			}
			if !changed {
				start += uint64(ticks(nil))
				continue
			}
			h, err = g.insertHeader()
			if err != nil {
				return nil, err
			}
			d.count++
		}
		if i == 0 {
			start = uint64(be.Uint32(h[10:]))
		}
		if start > math.MaxUint32 {
			return nil, fmt.Errorf("%w: ANIM absolute time overflow", metadata.ErrInvalidPatch)
		}
		be.PutUint32(h[10:], uint32(start))
		if changed {
			be.PutUint32(h[14:], t.Ticks)
		}
		start += uint64(ticks(h))
	}
	return e.Other, nil
}
