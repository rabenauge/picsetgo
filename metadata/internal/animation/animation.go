// Package animation shares playback metadata and edit planning across containers.
package animation

import (
	"fmt"
	"strconv"

	"github.com/rabenauge/picsetgo/metadata"
)

// Limit the number of expanded frame descriptors independently of pixel size.
const MaxFrames = 1 << 16

// Finish derives one traversal's timing without rounding intermediate steps.
func Finish(m *metadata.Metadata, a *metadata.AnimationMetadata) {
	a.CanvasWidth, a.CanvasHeight = m.Width, m.Height
	a.FrameCount = len(a.FrameMetadata)
	a.FrameDurations = make([]float64, a.FrameCount)
	var correction float64
	for i, f := range a.FrameMetadata {
		ms := float64(f.Ticks) * 1000 / float64(f.TimeBase)
		a.FrameDurations[i] = ms
		y := ms - correction
		sum := a.Duration + y
		correction = (sum - a.Duration) - y
		a.Duration = sum
	}
	if a.LoopCount != nil {
		switch *a.LoopCount {
		case 0:
			a.LoopMode = "infinite"
		case 1:
			a.LoopMode = "once"
		default:
			a.LoopMode = "finite"
		}
	}
	m.Animation = a
}

type Timing struct{ Ticks, TimeBase uint32 }
type Edits struct {
	Loop   *uint32
	Frames map[int]Timing
	Other  metadata.Patch
}

// Split consumes a validated patch. Later changes override earlier ones,
// including a global duration followed by individual frame changes.
func Split(p metadata.Patch, format string, count int) (Edits, error) {
	var e Edits
	var all *Timing
	for _, c := range p {
		if c.Field != metadata.FrameDuration && c.Field != metadata.LoopCount {
			e.Other = append(e.Other, c)
			continue
		}
		if count == 0 {
			return e, fmt.Errorf("%w: no %s animation", metadata.ErrUnsupported, format)
		}
		if c.Field == metadata.LoopCount {
			n, _ := strconv.ParseUint(c.Values[0], 10, 32)
			e.Loop = new(uint32(n))
			continue
		}
		n, d, err := metadata.ParseFrameDuration(format, c.Values[0])
		if err != nil {
			return e, err
		}
		t := Timing{n, d}
		if c.Frame == nil {
			all = &t
			e.Frames = nil
			continue
		}
		if *c.Frame >= count {
			return e, fmt.Errorf("%w: frame %d out of range", metadata.ErrInvalidPatch, *c.Frame)
		}
		if e.Frames == nil {
			e.Frames = make(map[int]Timing)
		}
		e.Frames[*c.Frame] = t
	}
	if all != nil {
		if e.Frames == nil {
			e.Frames = make(map[int]Timing, count)
		}
		for i := range count {
			if _, ok := e.Frames[i]; !ok {
				e.Frames[i] = *all
			}
		}
	}
	return e, nil
}

// GIFDisposal maps the three defined disposal methods. Zero and reserved
// codes leave the method unspecified.
func GIFDisposal(code int) string {
	switch code {
	case 1:
		return "none"
	case 2:
		return "background"
	case 3:
		return "previous"
	default:
		return "unspecified"
	}
}

// GIFPlays converts repetitions after the first play. A missing extension
// is represented by -1 in image/gif.
func GIFPlays(repeats int) *uint32 {
	if repeats < 0 {
		return new(uint32(1))
	}
	if repeats == 0 {
		return new(uint32(0))
	}
	return new(uint32(repeats) + 1)
}
