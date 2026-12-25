package gnf

import (
	"errors"
	"fmt"
	"math/bits"

	native "github.com/rabenauge/picsetgo/internal/gnf"
)

type surface struct {
	width, height, pitch, rows int
	start, size                int64
}

func padded(n int, pad bool) int {
	if pad {
		return 1 << bits.Len(uint(n-1))
	}
	return n
}

// Surfaces are mip-major. A padded cube reserves eight slices per level.
func layout(t native.Texture, f native.Format) ([]surface, int64, error) {
	if f.Bytes == 0 {
		return nil, 0, fmt.Errorf("unsupported GNF data/number format %d/%d", t.ID, t.Number)
	}
	if f.HDR && t.Channels[3] != 1 && t.Channels[3] != 5 {
		return nil, 0, errors.New("unsupported GNF BC6H alpha selector")
	}
	if t.TileMode != native.Thin1D && !(t.TileMode == 8 && t.Levels == 1 && t.Faces == 1) {
		return nil, 0, fmt.Errorf("unsupported GNF tile mode %d for this texture", t.TileMode)
	}
	levels := make([]surface, t.Levels)
	var size int64
	for i := range levels {
		s := &levels[i]
		s.width, s.height = max(1, t.Width>>i), max(1, t.Height>>i)
		s.pitch = (max(1, t.Pitch>>i) + f.Block - 1) / f.Block
		s.rows = (max(1, padded(t.Height, t.Pad)>>i) + f.Block - 1) / f.Block
		if t.TileMode == native.Thin1D {
			s.pitch = (s.pitch + 7) &^ 7
			s.rows = (s.rows + 7) &^ 7
		}
		if i == 0 && s.pitch*f.Block != t.Pitch || s.pitch*f.Block < s.width {
			return nil, 0, errors.New("invalid GNF surface pitch")
		}
		s.start = t.Offset + size
		s.size = int64(s.pitch) * int64(s.rows) * int64(f.Bytes)
		size += s.size * int64(padded(t.Faces, t.Pad))
	}
	return levels, size, nil
}

// A thin microtile stores 8×8 pixels or BC blocks in Morton order.
func morton(x, y int) int {
	spread := [8]int{0, 1, 4, 5, 16, 17, 20, 21}
	return spread[x&7] | spread[y&7]<<1
}
