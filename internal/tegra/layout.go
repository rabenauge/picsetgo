// Package tegra maps Nintendo Switch texture coordinates to Tegra X1 memory.
package tegra

type Layout struct {
	Pitch, GOBs, BlockHeight int64
}

func BlockLayout(row, rows int64, level int, heightLog2 uint32) Layout {
	s := Layout{GOBs: (row + 63) / 64, BlockHeight: 1 << heightLog2}
	// Small mips use progressively shorter stacks of 64-byte x 8-row GOBs.
	for level > 0 && s.BlockHeight > 1 && rows <= s.BlockHeight*4 {
		s.BlockHeight /= 2
	}
	return s
}

// Offset maps byte column x and block row y to a Tegra X1 surface address.
func (s Layout) Offset(x, y int64) int64 {
	if s.Pitch != 0 {
		return y*s.Pitch + x
	}
	stack := y/(8*s.BlockHeight)*s.GOBs + x/64
	gob := stack*s.BlockHeight + (y/8)%s.BlockHeight
	return gob*512 + GOBOffset(x, y)
}

func GOBOffset(x, y int64) int64 {
	return x%64/32*256 + y%8/2*64 + x%32/16*32 + y%2*16 + x%16
}
