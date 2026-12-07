package psd

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

// Read only the merged-transparency flags and layer count. Pixel channels,
// individual records and nested tagged blocks can all be skipped as a unit.
func readLayerSummary(c *cursor, h header) (count int, merged bool, err error) {
	if c.remaining() == 0 {
		return 0, false, nil
	}
	readCount := func(n int64) error {
		block, err := c.section(n)
		if err != nil {
			return err
		}
		if n == 0 {
			return nil
		}
		var b [2]byte
		if _, err := io.ReadFull(block, b[:]); err != nil {
			return err
		}
		v := int(int16(binary.BigEndian.Uint16(b[:])))
		if v < 0 {
			v = -v
			merged = true
		}
		// Bounds, channel count, blend info and extra-length fields alone
		// occupy at least 34 bytes per layer, before any channel data.
		if int64(v)*34 > block.remaining() {
			return errors.New("psd: layer count exceeds layer info size")
		}
		count = v
		return block.skip(block.remaining())
	}
	n, err := c.length(h.version == 2)
	if err != nil {
		return 0, false, err
	}
	if err = readCount(n); err != nil {
		return 0, false, err
	}
	// Some writers omit the global mask and align the layer section to four.
	if c.remaining() < 4 {
		return count, merged, layerPadding(c)
	}
	n, err = c.length(false)
	if err != nil {
		return 0, false, err
	}
	if err = c.skip(n); err != nil {
		return 0, false, err
	}
	for tags := 0; c.remaining() > 0; tags++ {
		if tags >= 65536 {
			return 0, false, errors.New("psd: too many global layer tags")
		}
		if c.remaining() < 4 {
			return count, merged, layerPadding(c)
		}
		var b [8]byte
		if _, err := io.ReadFull(c, b[:]); err != nil {
			return 0, false, err
		}
		if string(b[:4]) != "8BIM" && string(b[:4]) != "8B64" {
			return 0, false, fmt.Errorf("psd: invalid global layer tag signature %q", b[:4])
		}
		key := string(b[4:])
		wide := false
		if h.version == 2 {
			switch key {
			case "LMsk", "Lr16", "Lr32", "Layr", "Mt16", "Mt32", "Mtrn", "Alph", "FMsk", "lnk2", "FEid", "FXid", "FELS", "PxSD", "lnk3", "lnkE", "pths", "extd", "extn", "cinf", "artd":
				wide = true
			}
		}
		n, err = c.length(wide)
		if err != nil {
			return 0, false, err
		}
		switch {
		case key == "Layr" && h.depth == 8, key == "Lr16" && h.depth == 16, key == "Lr32" && h.depth == 32:
			err = readCount(n)
		default:
			if key == "Mtrn" && h.depth == 8 || key == "Mt16" && h.depth == 16 || key == "Mt32" && h.depth == 32 {
				merged = true
			}
			err = c.skip(n)
		}
		if err != nil {
			return 0, false, err
		}
		if err = c.skip((-n) & 3); err != nil {
			return 0, false, err
		}
	}
	return count, merged, nil
}

func layerPadding(c *cursor) error {
	var pad [3]byte
	if c.remaining() == 0 {
		return nil
	}
	if _, err := io.ReadFull(c, pad[:c.remaining()]); err != nil {
		return err
	}
	if pad != [3]byte{} {
		return errors.New("psd: invalid layer section padding")
	}
	return nil
}
