package iff

import "image/color"

// CAMG and CMAP are optional. Retain their presence and the number of
// declared registers separately from the palette used to render pixels.
type indexedChunkInfo struct {
	hasCAMG, hasCMAP bool
	cmapEntries      int
	ehbExtra         color.Palette // CMAP entries beyond the 32 hardware registers
}

func (c indexedChunkInfo) storedPalette(pal []color.NRGBA, planes int, ehb bool) []color.NRGBA {
	if len(c.ehbExtra) != 0 {
		stored := make([]color.NRGBA, c.cmapEntries)
		copy(stored, pal)
		for i := range c.ehbExtra {
			stored[32+i] = nrgbaAt(c.ehbExtra, i)
		}
		return stored
	}
	if len(pal) <= c.cmapEntries {
		return pal
	}
	// If the caller edited an implicit register, store the complete palette
	// so that reopening the file reproduces its new colors.
	var defaults color.Palette
	if c.cmapEntries == 0 {
		defaults = defaultPalette(1 << planes)
	} else if ehb {
		// ehbPalette fills a short CMAP with the 32-register gray ramp.
		defaults = defaultPalette(32)
	}
	for i := c.cmapEntries; i < len(pal); i++ {
		implicit := color.NRGBA{A: 255}
		if defaults != nil {
			implicit = nrgbaAt(defaults, i)
		}
		if pal[i] != implicit {
			return pal
		}
	}
	if !c.hasCMAP {
		return nil
	}
	return pal[:c.cmapEntries]
}
