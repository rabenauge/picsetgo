// Package hdr reads the static HDR metadata shared by PNG and ISO BMFF.
package hdr

import (
	"encoding/binary"
	"fmt"

	"github.com/rabenauge/picsetgo/metadata"
)

// Read uses the original, case-sensitive chunk or property identifier.
// PNG uses RGB order and fixed-point light levels. HEIF uses GBR and
// integer light levels. The mastering luminance scale is common to both.
func Read(h *metadata.HDRMetadata, kind string, b []byte) error {
	be := binary.BigEndian
	switch kind {
	case "mDCV", "mdcv":
		if len(b) != 24 || h.MasteringDisplay != nil {
			return fmt.Errorf("invalid or duplicate %s", kind)
		}
		point := func(i int) metadata.Chromaticity {
			return metadata.Chromaticity{X: float64(be.Uint16(b[i:])) / 50000, Y: float64(be.Uint16(b[i+2:])) / 50000}
		}
		r, g, blue := point(0), point(4), point(8)
		if kind == "mdcv" {
			r, g, blue = blue, r, g
		}
		h.MasteringDisplay = &metadata.MasteringDisplay{
			Chromaticities: metadata.Chromaticities{Red: r, Green: g, Blue: blue},
			WhitePoint:     point(12), MaxLuminance: float64(be.Uint32(b[16:])) / 10000, MinLuminance: float64(be.Uint32(b[20:])) / 10000,
		}
	case "cLLI", "clli":
		var cll, fall float64
		switch {
		case kind == "cLLI" && len(b) == 8:
			cll, fall = float64(be.Uint32(b))/10000, float64(be.Uint32(b[4:]))/10000
		case kind == "clli" && len(b) == 4:
			cll, fall = float64(be.Uint16(b)), float64(be.Uint16(b[2:]))
		default:
			return fmt.Errorf("invalid %s", kind)
		}
		// Zero denotes an unknown light level.
		if cll != 0 {
			h.MaxCLL = &cll
		}
		if fall != 0 {
			h.MaxFALL = &fall
		}
	default:
		return fmt.Errorf("unexpected HDR property %q", kind)
	}
	return nil
}
