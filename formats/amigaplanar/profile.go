// Package amigaplanar validates and streams indexed Amiga plane rows. Exact
// preparation preserves register roles; explicit conversion separately creates
// owned quantized rasters. HAM rendering is outside this package.
package amigaplanar

import (
	"errors"
	"fmt"
)

const MaxPixels = 16 << 20
const MaxBytes = 64 << 20

// MaxPreservedChunks bounds extra static IFF sections. An encoded ILBM adds
// BMHD, CMAP, CAMG and BODY; consumers reserve room for all four even if an input
// omits one. Import/export is thus a bounded fixed point without dropping data.
const MaxPreservedChunks = 1024
const MaxILBMChunks = MaxPreservedChunks + 4

var ErrInvalid = errors.New("invalid Amiga planar input")

func invalid(reason string) error { return fmt.Errorf("%w: %s", ErrInvalid, reason) }

// Profile selects a supported indexed display interpretation. Empty ModeID,
// Hardware and VideoStandard select OCS Lowres, the mode's first hardware and PAL.
type Profile struct {
	ModeID, Hardware, VideoStandard string
	Interlaced                      bool
}

// Mode describes display metadata and storage limits. Validate additionally fills
// Planes/RowBytes/HasMask/EncodedBytes for the supplied raster. Nominal page sizes
// do not limit valid overscan image geometry.
type Mode struct {
	Profile
	MaxPlanes, MaxColors, StoredColors, ComponentBits int
	AspectX, AspectY, PageWidth, PageHeight           int
	Planes, RowBytes                                  int
	HasMask                                           bool
	EncodedBytes                                      int64
}

func ResolveProfile(profile Profile) (Mode, error) {
	if profile.ModeID == "" {
		profile.ModeID = "ocs-indexed"
	}
	m := Mode{Profile: profile, AspectX: 44, PageWidth: 320, ComponentBits: 4}
	hardware := "ocs"
	switch profile.ModeID {
	case "ocs-indexed":
		m.MaxPlanes, m.MaxColors, m.StoredColors = 5, 32, 32
	case "ocs-hires-indexed":
		m.MaxPlanes, m.MaxColors, m.StoredColors = 4, 16, 16
		m.AspectX, m.PageWidth = 22, 640
	case "ocs-ehb":
		m.MaxPlanes, m.MaxColors, m.StoredColors = 6, 64, 32
	case "ecs-superhires-indexed":
		m.MaxPlanes, m.MaxColors, m.StoredColors, m.ComponentBits = 2, 4, 4, 2
		m.AspectX, m.PageWidth = 11, 1280
		hardware = "ecs"
	case "aga-indexed", "aga-hires-indexed", "aga-superhires-indexed":
		m.MaxPlanes, m.MaxColors, m.StoredColors, m.ComponentBits = 8, 256, 256, 8
		hardware = "aga"
		if profile.ModeID == "aga-hires-indexed" {
			m.AspectX, m.PageWidth = 22, 640
		}
		if profile.ModeID == "aga-superhires-indexed" {
			m.AspectX, m.PageWidth = 11, 1280
		}
	default:
		return Mode{}, invalid("unsupported indexed display mode")
	}
	if m.Hardware == "" {
		m.Hardware = hardware
	}
	if m.Hardware != hardware && !(hardware == "ocs" && m.Hardware == "ecs") {
		return Mode{}, invalid("hardware does not support selected mode")
	}
	if m.VideoStandard == "" {
		m.VideoStandard = "pal"
	}
	switch m.VideoStandard {
	case "pal":
		m.AspectY, m.PageHeight = 44, 256
	case "ntsc":
		m.AspectY, m.PageHeight = 52, 200
	default:
		return Mode{}, invalid("video standard must be PAL or NTSC")
	}
	if m.Interlaced {
		m.AspectY /= 2
		m.PageHeight *= 2
	}
	return m, nil
}
