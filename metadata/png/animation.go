package png

import (
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"math"

	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/animation"
)

// Control slices start at the type and include the CRC. Compressed data
// is never retained separately. The default IDAT may be a separate poster.
type apng struct {
	actl                []byte
	frames              [][]byte
	sequence            uint32
	frameData           bool
	usesIDAT            bool
	background, palette []byte
}

func (d *document) control(kind string, block []byte, hasIDAT bool) error {
	b := block[4 : len(block)-4]
	be := binary.BigEndian
	if kind == "acTL" {
		if d.actl != nil || hasIDAT || len(b) != 8 || be.Uint32(b) == 0 || be.Uint32(b) > animation.MaxFrames || be.Uint32(b[4:]) > math.MaxInt32 {
			return errors.New("png: invalid APNG animation control")
		}
		d.actl = block
		return nil
	}
	if d.actl == nil || len(b) < 4 || be.Uint32(b) != d.sequence {
		return errors.New("png: invalid APNG sequence")
	}
	d.sequence++
	if kind == "fdAT" {
		if !hasIDAT || d.usesIDAT || len(d.frames) == 0 {
			return errors.New("png: misplaced fdAT")
		}
		d.frameData = d.frameData || len(b) > 4
		return nil
	}
	if len(b) != 26 || len(d.frames) >= int(be.Uint32(d.actl[4:])) || len(d.frames) > 0 && (!hasIDAT || !d.frameData) {
		return errors.New("png: invalid or misplaced fcTL")
	}
	w, h, x, y := be.Uint32(b[4:]), be.Uint32(b[8:]), be.Uint32(b[12:]), be.Uint32(b[16:])
	if w == 0 || h == 0 || uint64(w)+uint64(x) > uint64(d.width) || uint64(h)+uint64(y) > uint64(d.height) || b[24] > 2 || b[25] > 1 {
		return errors.New("png: invalid APNG frame geometry or flags")
	}
	if !hasIDAT && (w != uint32(d.width) || h != uint32(d.height)) {
		return errors.New("png: IDAT frame must fill canvas")
	}
	d.usesIDAT, d.frameData = !hasIDAT, !hasIDAT
	d.frames = append(d.frames, block)
	return nil
}

func (d *document) backgroundColor() string {
	b := d.background
	switch {
	case d.color == 3 && len(b) == 1:
		i := 3 * int(b[0])
		if i+3 <= len(d.palette) {
			return fmt.Sprintf("#%xff", d.palette[i:i+3])
		}
	case (d.color == 0 || d.color == 4) && len(b) == 2, (d.color == 2 || d.color == 6) && len(b) == 6:
		maxValue := uint32(1)<<d.depth - 1
		var rgb [3]byte
		for i := range rgb {
			v := uint32(binary.BigEndian.Uint16(b[2*i%len(b):]))
			if v > maxValue {
				return ""
			}
			rgb[i] = byte((v*255 + maxValue/2) / maxValue)
		}
		return fmt.Sprintf("#%xff", rgb)
	}
	return ""
}

func (d *document) playback(m *metadata.Metadata) {
	if d.actl == nil {
		return
	}
	m.Variant = "APNG"
	m.Technical.MIMEType = "image/apng"
	be := binary.BigEndian
	a := &metadata.AnimationMetadata{LoopCount: new(be.Uint32(d.actl[8:])), BackgroundColor: d.backgroundColor()}
	for _, raw := range d.frames {
		b := raw[4:]
		den := be.Uint16(b[22:])
		if den == 0 {
			den = 100
		}
		a.FrameMetadata = append(a.FrameMetadata, metadata.AnimationFrameMetadata{Width: int(be.Uint32(b[4:])), Height: int(be.Uint32(b[8:])), Ticks: uint32(be.Uint16(b[20:])), TimeBase: uint32(den)})
		a.FrameOffsets = append(a.FrameOffsets, metadata.FrameOffset{X: int(be.Uint32(b[12:])), Y: int(be.Uint32(b[16:]))})
		a.DisposalMethods = append(a.DisposalMethods, []string{"none", "background", "previous"}[b[24]])
		a.BlendModes = append(a.BlendModes, []string{"source", "over"}[b[25]])
	}
	animation.Finish(m, a)
}

func (d *document) editPlayback(p metadata.Patch) (metadata.Patch, error) {
	e, err := animation.Split(p, "png", len(d.frames))
	if err != nil {
		return nil, err
	}
	be := binary.BigEndian
	checksum := func(b []byte) { end := len(b) - 4; be.PutUint32(b[end:], crc32.ChecksumIEEE(b[:end])) }
	if e.Loop != nil {
		be.PutUint32(d.actl[8:], *e.Loop)
		checksum(d.actl)
	}
	for i, t := range e.Frames {
		b := d.frames[i]
		be.PutUint16(b[24:], uint16(t.Ticks))
		be.PutUint16(b[26:], uint16(t.TimeBase))
		checksum(b)
	}
	return e.Other, nil
}
