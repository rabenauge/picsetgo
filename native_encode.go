package picsetgo

import (
	"fmt"
	"image/color"
)

// C64EncodeOptions separates display RGB values from the VIC-II codes written
// to the file. A nil palette uses the decoder's default C64 display palette.
type C64EncodeOptions struct {
	DisplayPalette color.Palette
	Background     *uint8
}

// ILBMEncodeOptions selects indexed Amiga or 24-plane RGB output with binary alpha.
// With no target display profile, decoded indexed ILBM (including EHB) retains
// its mode, depth, palette and geometry. Decoded 24-bit ILBM retains 24-bit RGB.
// New indexed images default to OCS/PAL Lowres, up to 320x256 pixels,
// without compression.
// Extended profiles support Hires, SuperHires, EHB, interlace and overscan.
// With an extended profile, empty Hardware selects that mode's first hardware.
// Planes=24 selects direct 8-bit RGB per channel. Only Compression
// can be combined with this setting.
type ILBMEncodeOptions struct {
	// ModeID names an explicit formats/amigaplanar export profile.
	ModeID        string
	Interlaced    bool
	Planes        int           // 0 derives indexed depth; 24 selects direct RGB
	Palette       []color.NRGBA // optional ordered target; borrowed during Encode
	Hardware      string        // "ocs", "ecs" or "aga"
	VideoStandard string        // "pal" or "ntsc"
	Compression   string        // "none" or "byterun1"
}

// EncodeIssue identifies a failed native constraint. Coordinates use the
// source image's logical pixel grid; -1 denotes an image-wide issue.
type EncodeIssue struct {
	Code          string
	Message       string
	X, Y          int
	Width, Height int
}

// EncodeValidationError reports that exact native representation is impossible.
type EncodeValidationError struct{ Issues []EncodeIssue }

func (e *EncodeValidationError) Error() string {
	if len(e.Issues) == 0 {
		return "native export validation failed"
	}
	i := e.Issues[0]
	return fmt.Sprintf("%s at (%d,%d): %s", i.Code, i.X, i.Y, i.Message)
}
