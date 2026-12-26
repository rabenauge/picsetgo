package nindecode

import (
	"errors"
	"fmt"
	"io"
	"math/bits"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/nintex"
	"github.com/rabenauge/picsetgo/internal/tegra"
)

type address func(int64, int64) int64

// layout bounds the entire set of addresses before allocating a raster.
func layout(key string, t nintex.Texture, level int) (address, int, error) {
	f := t.Format
	span := t.Levels[level].Size
	if key == "txtr" {
		return nil, int(span), nil
	}
	if f.Bytes == 0 {
		return nil, 0, fmt.Errorf("unsupported %s pixel format %#x", key, t.ID)
	}
	w, h := t.Dimensions(level)
	cols, rows := int64((w+f.Width-1)/f.Width), int64((h+f.Height-1)/f.Height)
	unit := int64(f.Bytes)
	var off address
	var n int64
	if key == "xtx" {
		s := tegra.BlockLayout(cols*unit, rows, level, t.Mode)
		off = s.Offset
		n = off((cols-1)*unit, rows-1) + unit
	} else {
		var err error
		off, n, err = gx2(t, cols, rows, unit, level)
		if err != nil {
			return nil, 0, err
		}
	}
	if n <= 0 || n > span || n > imagelimit.MaxBytes {
		return nil, 0, io.ErrUnexpectedEOF
	}
	return off, int(n), nil
}

func align(n, a int64) int64 { return (n + a - 1) & -a }
func pow2(n int64) int64     { return 1 << bits.Len64(uint64(n-1)) }

// GX2 addresses pixels or 4x4 BC blocks. The base GTX pitch is explicit.
// For lower levels the GPU rounds dimensions to powers of two and switches
// to micro tiles when a full macro tile no longer fits.
func gx2(t nintex.Texture, cols, rows, unit int64, level int) (address, int64, error) {
	mode, pitch := t.Mode, int64(t.Pitch)
	width, height := cols, rows
	if level > 0 && mode != 16 {
		width, height = pow2(cols), pow2(rows)
		pitch = 0
	}
	if level > 0 && mode == 16 {
		pitch = cols
	}
	if pitch != 0 && pitch < cols {
		return nil, 0, errors.New("GX2 pitch smaller than row")
	}
	switch mode {
	case 1, 16:
		if pitch == 0 {
			pitch = width
			if mode == 1 {
				pitch = align(width, max(64, 256/unit))
			}
		}
		stride := pitch * unit
		return func(x, y int64) int64 { return y*stride + x }, (rows-1)*stride + cols*unit, nil
	case 2, 4, 5, 6, 8, 9, 10:
	default:
		return nil, 0, fmt.Errorf("unsupported GX2 tile mode %d", mode)
	}
	aspect := int64(1) << (mode & 3)
	mw, mh := 32/aspect, 16*aspect
	minPitch := mw * max(1, 4/unit)
	if mode == 2 || level > 0 && (width < minPitch || height < mh) {
		if pitch == 0 {
			pitch = align(width, max(8, 32/unit))
		}
		if pitch%8 != 0 {
			return nil, 0, errors.New("unaligned GX2 micro tile pitch")
		}
		return func(col, y int64) int64 {
			x := col / unit
			return ((y/8*(pitch/8)+x/8)*64 + micro(x, y, unit)) * unit
		}, pitch * align(rows, 8) * unit, nil
	}
	if pitch == 0 {
		pitch = align(width, minPitch)
	}
	if pitch%minPitch != 0 {
		return nil, 0, errors.New("unaligned GX2 macro tile pitch")
	}
	// A group of eight 8x8 micro tiles is distributed over two pipes and
	// four banks. Address bits 8..10 select the pipe and bank.
	swizzle := int64(t.Swizzle >> 8 & 7)
	var swap int64
	if mode >= 8 && level == 0 {
		swap = min(1024/(unit*aspect), 512/unit)
		for swap >= 2*pitch {
			swap /= 2
		}
	}
	return func(col, y int64) int64 {
		x := col / unit
		tile := y/mh*(pitch/mw) + x/mw
		local := (tile*64 + micro(x, y, unit)) * unit
		pipe := (x>>3 ^ y>>3) & 1
		bank := (x>>3^y>>5)&1 | (x>>3^y>>3)&2
		if swap != 0 {
			bank ^= [4]int64{0, 1, 3, 2}[x/mw*mw/swap&3]
		}
		selector := (pipe | bank<<1) ^ swizzle
		return local&255 | selector<<8 | (local&^255)<<3
	}, pitch * align(rows, mh) * unit, nil
}

// The six low coordinate bits are interleaved by element size.
func micro(x, y, unit int64) int64 {
	x, y = x&7, y&7
	switch unit {
	case 1:
		return x | (y&2)<<2 | (y&1)<<4 | (y&4)<<3
	case 2:
		return x | y<<3
	case 4:
		return x&3 | (y&1)<<2 | (x&4)<<1 | (y&6)<<3
	case 8:
		return x&1 | (y&1)<<1 | (x&6)<<1 | (y&6)<<3
	default:
		return (y & 1) | x<<1 | (y&6)<<3
	}
}
