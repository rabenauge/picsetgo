package metadata

import "fmt"

// Preview and playback changes are independent of skipped normalized fields.
// Keep the diagnostics bounded even for animations with many rounded delays.
func conversionWarnings(src, dst *Metadata, opts ConversionOptions) []string {
	var warnings []string
	if len(src.Previews) > len(dst.Previews) && (opts.Policy == PolicyPreserve || opts.Policy == PolicyStrict && len(opts.Fields) == 0) {
		warnings = append(warnings, fmt.Sprintf("embedded preview count changed from %d to %d", len(src.Previews), len(dst.Previews)))
	}
	a, b := src.Animation, dst.Animation
	if a == nil {
		return warnings
	}
	if b == nil {
		warnings = append(warnings, fmt.Sprintf("animation reduced to a still image (source had %d frames)", a.FrameCount))
	} else {
		if a.FrameCount != b.FrameCount {
			warnings = append(warnings, fmt.Sprintf("animation frame count changed from %d to %d", a.FrameCount, b.FrameCount))
		}
		first, changed := -1, 0
		for i := range min(len(a.FrameDurations), len(b.FrameDurations)) {
			if a.FrameDurations[i] != b.FrameDurations[i] {
				if changed == 0 {
					first = i
				}
				changed++
			}
		}
		if changed > 0 {
			warnings = append(warnings, fmt.Sprintf("frame duration changed for %d frames (first at frame[%d], %.8g ms to %.8g ms)",
				changed, first, a.FrameDurations[first], b.FrameDurations[first]))
		}
	}
	if from, to := plays(a), plays(b); b == nil && from != "unspecified" {
		warnings = append(warnings, fmt.Sprintf("loop count omitted (source was %s)", from))
	} else if from != to {
		warnings = append(warnings, fmt.Sprintf("loop count changed from %s to %s", from, to))
	}
	return warnings
}

// Counts are total plays. ANI expresses infinite playback through LoopMode.
func plays(a *AnimationMetadata) string {
	if a != nil {
		if a.LoopCount != nil {
			if *a.LoopCount == 0 {
				return "infinite"
			}
			return fmt.Sprint(*a.LoopCount)
		}
		switch a.LoopMode {
		case "infinite":
			return "infinite"
		case "once":
			return "1"
		}
	}
	return "unspecified"
}
