package metadata

import (
	"errors"
	"math/bits"
)

// ErrNoPreview indicates that no eligible stored representation was found.
var ErrNoPreview = errors.New("no matching embedded preview")

// SelectPreview returns the index of the smallest image covering both target
// dimensions, or the largest fallback. Zero dimensions and the empty type are
// wildcards. Equal areas retain file order. Unknown sizes and known invalid
// entries are skipped. Selection uses stored dimensions before orientation.
func SelectPreview(list []PreviewInfo, kind PreviewType, width, height int) (int, error) {
	if width < 0 || height < 0 {
		return -1, errors.New("negative preview size")
	}
	best := -1
	var high, area uint64
	var covers bool
	for i, p := range list {
		if p.Type == "" || kind != "" && p.Type != kind || p.Valid != nil && !*p.Valid || p.Width <= 0 || p.Height <= 0 {
			continue
		}
		fit := p.Width >= width && p.Height >= height
		hi, a := bits.Mul64(uint64(p.Width), uint64(p.Height))
		smaller := hi < high || hi == high && a < area
		larger := hi > high || hi == high && a > area
		if best < 0 || fit && (!covers || smaller) || !fit && !covers && larger {
			best, high, area, covers = i, hi, a, fit
		}
	}
	if best < 0 {
		return -1, ErrNoPreview
	}
	return best, nil
}
