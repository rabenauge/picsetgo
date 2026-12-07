package zxspectrum

import (
	"context"
	"errors"
	"image"
	"image/color"
	"strings"
	"unicode/utf8"
)

const (
	FormatID      = "zx-spectrum.scr"
	ModeID        = "spectrum-screen"
	Width         = width
	Height        = height
	BitmapSize    = bitmapSize
	AttributeSize = attributeSize
	ScreenSize    = screenSize
)

// Profile describes source provenance. An explicitly supplied profile is retained
// as given; it is not a request to emulate different ULA color generation.
type Profile struct {
	Hardware      string `json:"hardware,omitempty"`
	VideoStandard string `json:"videoStandard,omitempty"`
	PaletteID     string `json:"paletteId,omitempty"`
	Interlaced    *bool  `json:"interlaced,omitempty"`
}
type Options struct {
	Filename string   `json:"filename,omitempty"`
	Profile  *Profile `json:"displayProfile,omitempty"`
}
type Header struct {
	FormatID, ModeID string
	Width, Height    int
	PayloadBytes     int64
}
type Warning struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// Decoded owns each result buffer independently. Pixels show the first FLASH
// phase; Bitmap/Attributes retain FLASH and duplicate black register choices.
type Decoded struct {
	Header
	Palette            []color.NRGBA
	Indices            []byte
	Pixels             *image.NRGBA
	Bitmap, Attributes []byte
	Profile            Profile
	FlashCells         int
	Warnings           []Warning
}
type ProbeResult struct {
	FormatID   string  `json:"formatId"`
	Confidence float64 `json:"confidence"`
	Reason     string  `json:"reason"`
}

// Probe mirrors the Spectrum layout heuristic. This headerless format has no
// signature; callers must prioritize signed containers over a size-only match.
func Probe(data []byte, filename string) *ProbeResult {
	if len(data) != screenSize {
		return nil
	}
	confidence := 0.7
	if dot := strings.LastIndexByte(filename, '.'); dot >= 0 && strings.ToLower(filename[dot+1:]) == "scr" {
		confidence = 0.9
	}
	return &ProbeResult{FormatID: FormatID, Confidence: confidence, Reason: "6912-byte Spectrum screen layout"}
}

// CanonicalPalette returns an independently owned copy of the Original editor's
// 205/255 fixed colors. The registered legacy Decoder keeps its 215/255 palette.
func CanonicalPalette() []color.NRGBA {
	palette := make([]color.NRGBA, 16)
	for i := range palette {
		level := byte(205)
		if i >= 8 {
			level = 255
		}
		c := color.NRGBA{A: 255}
		if i&1 != 0 {
			c.B = level
		}
		if i&2 != 0 {
			c.R = level
		}
		if i&4 != 0 {
			c.G = level
		}
		palette[i] = c
	}
	return palette
}
func validateContext(ctx context.Context) error {
	if ctx == nil {
		return errors.New("zxspectrum: missing context")
	}
	return ctx.Err()
}
func validateProfile(p *Profile) error {
	if p != nil {
		for _, s := range []string{p.Hardware, p.VideoStandard, p.PaletteID} {
			if len(s) > 128 || !utf8.ValidString(s) {
				return errors.New("zxspectrum: invalid or excessive profile string")
			}
		}
	}
	return nil
}
func ownedProfile(p *Profile) Profile {
	if p == nil {
		return Profile{Hardware: "ula-48", VideoStandard: "pal", PaletteID: "spectrum-canonical"}
	}
	copy := *p
	// A <=128-byte substring can otherwise pin a caller's arbitrarily large
	// backing string, outside the decoder's fixed owned-payload allowance.
	copy.Hardware = strings.Clone(p.Hardware)
	copy.VideoStandard = strings.Clone(p.VideoStandard)
	copy.PaletteID = strings.Clone(p.PaletteID)
	if p.Interlaced != nil {
		flag := *p.Interlaced
		copy.Interlaced = &flag
	}
	return copy
}
