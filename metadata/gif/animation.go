package gif

import (
	"encoding/binary"
	"fmt"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/animation"
)

func (d *document) playback(m *metadata.Metadata, data []byte) {
	if len(d.frames) == 0 {
		return
	}
	if len(d.frames) == 1 && d.loop == 0 {
		off := d.frames[0].control
		if off == 0 || uint16At(data[off+4:]) == 0 {
			return
		}
	}
	a := &metadata.AnimationMetadata{}
	if d.ambiguousLoop {
		m.Warnings = append(m.Warnings, "GIF: ambiguous loop extension")
	} else {
		repeats := -1
		if d.loop != 0 {
			repeats = uint16At(data[d.loop+16:])
		}
		a.LoopCount = animation.GIFPlays(repeats)
	}
	if i := 13 + int(data[11])*3; i+3 <= d.headerEnd {
		a.BackgroundColor = fmt.Sprintf("#%xff", data[i:i+3])
	}
	for _, f := range d.frames {
		b := data[f.start+1:]
		a.FrameOffsets = append(a.FrameOffsets, metadata.FrameOffset{X: uint16At(b), Y: uint16At(b[2:])})
		info := metadata.AnimationFrameMetadata{Width: uint16At(b[4:]), Height: uint16At(b[6:]), TimeBase: 100}
		disposal, blend := "unspecified", "source"
		if f.control != 0 {
			g := data[f.control:]
			info.Ticks = uint32(uint16At(g[4:]))
			disposal = animation.GIFDisposal(int(g[3] >> 2 & 7))
			if g[3]&1 != 0 {
				info.TransparentIndex = new(int(g[6]))
				blend = "over"
			}
		}
		a.FrameMetadata = append(a.FrameMetadata, info)
		a.DisposalMethods = append(a.DisposalMethods, disposal)
		a.BlendModes = append(a.BlendModes, blend)
	}
	animation.Finish(m, a)
}

// Change existing words in place. Insert missing graphic controls directly
// before their images, after any plain text or other rendering extensions.
func (d *document) editPlayback(data []byte, p metadata.Patch) ([]byte, metadata.Patch, bool, error) {
	e, err := animation.Split(p, "gif", len(d.frames))
	if err != nil {
		return nil, nil, false, err
	}
	var insertLoop []byte
	removeLoop := false
	growth := 0
	if e.Loop != nil {
		if d.ambiguousLoop {
			return nil, nil, false, fmt.Errorf("%w: ambiguous GIF loop control", metadata.ErrUnsupported)
		}
		if *e.Loop == 1 {
			removeLoop = d.loop != 0
		} else {
			n := *e.Loop
			if n > 0 {
				n--
			}
			if d.loop != 0 {
				binary.LittleEndian.PutUint16(data[d.loop+16:], uint16(n))
			} else {
				insertLoop = []byte("!\xff\x0bNETSCAPE2.0\x03\x01\x00\x00\x00")
				binary.LittleEndian.PutUint16(insertLoop[16:], uint16(n))
				growth += len(insertLoop)
			}
		}
	}
	for i, t := range e.Frames {
		if off := d.frames[i].control; off != 0 {
			binary.LittleEndian.PutUint16(data[off+4:], uint16(t.Ticks))
		} else if t.Ticks > 0 {
			growth += 8
		}
	}
	if growth == 0 && !removeLoop {
		return data, e.Other, false, nil
	}
	if growth > imagelimit.MaxBytes-len(data) {
		return nil, nil, false, imagelimit.ErrInputTooLarge
	}
	if growth > 0 {
		copy(data, "GIF89a")
	}
	out := make([]byte, 0, len(data)+growth)
	out = append(out, data[:d.headerEnd]...)
	out = append(out, insertLoop...)
	pos := d.headerEnd
	copyUntil := func(end int) {
		if removeLoop && d.loop >= pos && d.loop < end {
			out = append(out, data[pos:d.loop]...)
			pos = d.loop + 19
		}
		out = append(out, data[pos:end]...)
		pos = end
	}
	for i, f := range d.frames {
		if t, ok := e.Frames[i]; ok && f.control == 0 && t.Ticks > 0 {
			copyUntil(f.start)
			out = append(out, 0x21, 0xf9, 4, 0, byte(t.Ticks), byte(t.Ticks>>8), 0, 0)
		}
	}
	copyUntil(len(data))
	return out, e.Other, true, nil
}
