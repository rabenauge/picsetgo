package metadata

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// FrameDuration is set in milliseconds, or as a fraction of a second
// such as "1/60s". Without Change.Frame it sets every playback step.
// LoopCount counts complete plays, including the first. Zero means infinite.
const (
	FrameDuration Field = "frameDuration"
	LoopCount     Field = "loopCount"
)

// FrameOffset locates the top left corner of a frame on the canvas.
type FrameOffset struct {
	X int `json:"x"`
	Y int `json:"y"`
}

// AnimationFrameMetadata describes one playback step. Ticks / TimeBase
// gives the exact duration in seconds. SourceIndex addresses ANI icons.
type AnimationFrameMetadata struct {
	Width            int          `json:"width,omitempty"`
	Height           int          `json:"height,omitempty"`
	Ticks            uint32       `json:"ticks"`
	TimeBase         uint32       `json:"timeBase"`
	SourceIndex      *int         `json:"sourceIndex,omitempty"`
	Hotspot          *FrameOffset `json:"hotspot,omitempty"`
	TransparentIndex *int         `json:"transparentIndex,omitempty"`
	Fields           Fields       `json:"fields,omitempty"`
}

// AnimationMetadata describes one traversal in playback order. Durations
// are milliseconds. An omitted loop count means no count was specified.
// BackgroundColor is straight RGBA in #rrggbbaa notation.
type AnimationMetadata struct {
	FrameCount      int                      `json:"frameCount"`
	Duration        float64                  `json:"duration"`
	FrameDurations  []float64                `json:"frameDurations"`
	LoopCount       *uint32                  `json:"loopCount,omitempty"`
	LoopMode        string                   `json:"loopMode,omitempty"`
	CanvasWidth     int                      `json:"canvasWidth"`
	CanvasHeight    int                      `json:"canvasHeight"`
	FrameOffsets    []FrameOffset            `json:"frameOffsets,omitempty"`
	DisposalMethods []string                 `json:"disposalMethods,omitempty"`
	BlendModes      []string                 `json:"blendModes,omitempty"`
	BackgroundColor string                   `json:"backgroundColor,omitempty"`
	FrameNames      []string                 `json:"frameNames,omitempty"`
	FrameMetadata   []AnimationFrameMetadata `json:"frameMetadata"`
}

// ParseFrameDuration returns an exact native tick count and ticks per
// second. Reject values that would require rounding or overflow.
func ParseFrameDuration(format, value string) (uint32, uint32, error) {
	bad := func() (uint32, uint32, error) {
		return 0, 0, fmt.Errorf("%w: frameDuration must fit %s timing units", ErrInvalidPatch, format)
	}
	var n, d uint64
	if seconds, ok := strings.CutSuffix(value, "s"); ok && !strings.HasSuffix(value, "ms") {
		a, b, frac := strings.Cut(seconds, "/")
		if !frac {
			b = "1"
		}
		num, e := strconv.ParseUint(a, 10, 32)
		den, e2 := strconv.ParseUint(b, 10, 32)
		if e != nil || e2 != nil || den == 0 {
			return bad()
		}
		n, d = num, den
	} else {
		ms, err := strconv.ParseUint(strings.TrimSuffix(value, "ms"), 10, 64)
		if err != nil || ms > math.MaxUint64/1000 {
			return bad()
		}
		n, d = ms, 1000
	}
	var hz, maxTicks uint64
	switch format {
	case "gif":
		hz, maxTicks = 100, math.MaxUint16
	case "ani", "iff":
		hz, maxTicks = 60, math.MaxUint32
	case "webp":
		hz, maxTicks = 1000, 1<<24-1
	case "png":
		x, y := n, d
		for y != 0 {
			x, y = y, x%y
		}
		n, d = n/x, d/x
		if n > math.MaxUint16 || d > math.MaxUint16 {
			return bad()
		}
		return uint32(n), uint32(d), nil
	default:
		return 0, 0, ErrUnsupported
	}
	if n*hz%d != 0 || n*hz/d > maxTicks || format == "iff" && n == 0 {
		return bad()
	}
	return uint32(n * hz / d), uint32(hz), nil
}

func validateTiming(format string, c Change) error {
	switch c.Field {
	case FrameDuration:
		_, _, err := ParseFrameDuration(format, c.Values[0])
		return err
	case LoopCount:
		n, err := strconv.ParseUint(c.Values[0], 10, 32)
		if err != nil || format == "gif" && n > 65536 || format == "webp" && n > 65535 || format == "png" && n > math.MaxInt32 {
			return fmt.Errorf("%w: invalid %s loopCount", ErrInvalidPatch, format)
		}
	}
	return nil
}
