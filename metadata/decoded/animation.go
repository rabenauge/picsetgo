package decoded

import (
	"fmt"
	"image/color"
	"math"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/animation"
)

// A decoded frame delay is in centiseconds. Prefer exact playback times
// and original ANI step rates, including explicit zero durations.
func readPlayback(m *metadata.Metadata, img *picsetgo.Image) error {
	n := len(img.Frames)
	if n == 0 {
		return nil
	}
	if n > animation.MaxFrames {
		return fmt.Errorf("metadata: too many decoded frames")
	}
	a := &metadata.AnimationMetadata{}
	timing, _ := img.Meta["frameTiming"].([]picsetgo.FrameTiming)
	if plays, ok := img.Meta["plays"].(uint32); ok {
		a.LoopCount = &plays
	}
	var rates []uint32
	var sequence []int
	switch img.Format {
	case "gif":
		if v, ok := img.Meta["loopCount"].(int); n == 1 && img.Frames[0].Delay == 0 && (!ok || v == -1) {
			return nil
		}
		if v, ok := img.Meta["loopCount"].(int); ok && v >= -1 && v <= math.MaxUint16 {
			a.LoopCount = animation.GIFPlays(v)
		}
		if values, ok := img.Meta["disposal"].([]int); ok && len(values) == n {
			for _, code := range values {
				a.DisposalMethods = append(a.DisposalMethods, animation.GIFDisposal(code))
			}
		}
		pal, _ := img.Meta["globalPalette"].(color.Palette)
		if i, ok := img.Meta["backgroundIndex"].(int); ok && i >= 0 && i < len(pal) && pal[i] != nil {
			c := color.NRGBAModel.Convert(pal[i]).(color.NRGBA)
			a.BackgroundColor = fmt.Sprintf("#%02x%02x%02x%02x", c.R, c.G, c.B, c.A)
		}
	case "ani":
		rates, _ = img.Meta["ratesJiffies"].([]uint32)
		sequence, _ = img.Meta["sequence"].([]int)
		a.LoopMode = "infinite"
	}
	for i, frame := range img.Frames {
		var f metadata.AnimationFrameMetadata
		if len(timing) == n && timing[i].TimeBase != 0 {
			f.Ticks, f.TimeBase = timing[i].Ticks, timing[i].TimeBase
		} else if len(rates) == n {
			f.Ticks, f.TimeBase = rates[i], 60
		} else {
			if frame.Delay < 0 || uint64(frame.Delay) > math.MaxUint32 {
				return fmt.Errorf("metadata: invalid delay for frame %d", i)
			}
			f.Ticks, f.TimeBase = uint32(frame.Delay), 100
		}
		if len(sequence) == n {
			f.SourceIndex = new(sequence[i])
		}
		var offset metadata.FrameOffset
		if frame.Image != nil {
			b := frame.Image.Bounds()
			f.Width, f.Height = b.Dx(), b.Dy()
			offset = metadata.FrameOffset{X: b.Min.X, Y: b.Min.Y}
		}
		a.FrameMetadata = append(a.FrameMetadata, f)
		a.FrameOffsets = append(a.FrameOffsets, offset)
	}
	animation.Finish(m, a)
	return nil
}
