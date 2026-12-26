package bntx

import (
	"io"

	native "github.com/rabenauge/picsetgo/internal/bntx"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/tegra"
	"github.com/rabenauge/picsetgo/internal/texturebc"
)

// FloatImage retains native BC6H half-float RGB samples.
type FloatImage = texturebc.FloatImage

func surfaceLayout(t native.Texture, f native.Format, w, h, level int, span int64) (tegra.Layout, int, error) {
	row := int64((w+f.Width-1)/f.Width) * int64(f.Bytes)
	rows := int64((h + f.Height - 1) / f.Height)
	var s tegra.Layout
	if t.TileMode == 1 {
		s.Pitch = (row + 31) &^ 31
		if span == row*rows {
			s.Pitch = row
		}
	} else {
		s = tegra.BlockLayout(row, rows, level, t.Layout&7)
	}
	// The address increases along either axis. Each unit divides a 16-byte
	// sector, so the bottom-right unit ends at the last byte we need.
	n := s.Offset(row-int64(f.Bytes), rows-1) + int64(f.Bytes)
	if n > span || n > imagelimit.MaxBytes {
		return s, 0, io.ErrUnexpectedEOF
	}
	return s, int(n), nil
}
