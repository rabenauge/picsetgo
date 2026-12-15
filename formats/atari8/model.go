// Package atari8 decodes and encodes native Atari 8-bit graphics with
// explicit format, mode and display options. [Decoded] includes rendered
// pixels, indices and native data. [EncodeContext] packs the native image
// and register values. The separately registered Graphics 0 screen-dump
// decoder lives in [github.com/rabenauge/picsetgo/formats/atari8scr].
package atari8

import (
	"context"
	"errors"
	"image"
	"image/color"
	"strings"
	"unicode/utf8"
)

const MaxInputBytes = 64 << 20

type Profile struct {
	Hardware      string `json:"hardware,omitempty"`
	VideoStandard string `json:"videoStandard,omitempty"`
	PaletteID     string `json:"paletteId,omitempty"`
	Interlaced    *bool  `json:"interlaced,omitempty"`
}

// Native keeps absent (nil) and explicitly empty buffers distinct. Charset
// encoding writes Screen as the primary; Charset and Registers are companions.
type Native struct {
	Bitmap    []byte `json:"bitmap"`
	Charset   []byte `json:"charset"`
	Screen    []byte `json:"screen"`
	Registers []byte `json:"palette"`
	Stored    []byte `json:"stored"`
}
type Options struct {
	FormatID   string        `json:"formatId,omitempty"`
	ModeID     string        `json:"modeId,omitempty"`
	Filename   string        `json:"filename,omitempty"`
	Profile    *Profile      `json:"displayProfile,omitempty"`
	Palette    []color.NRGBA `json:"palette,omitempty"`
	Components Native        `json:"components"`
}
type Header struct {
	FormatID, ModeID, Kind              string
	Width, Height, AspectX, AspectY     int
	GlyphWidth, GlyphHeight, GlyphCount int
	PayloadBytes                        int64
}
type Warning struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}
type Decoded struct {
	Header
	Palette  []color.NRGBA
	Indices  []byte
	Pixels   *image.NRGBA
	Profile  Profile
	Native   Native
	Warnings []Warning
}
type ProbeResult struct {
	FormatID   string  `json:"formatId"`
	Confidence float64 `json:"confidence"`
	Reason     string  `json:"reason"`
}

func validContext(ctx context.Context) error {
	if ctx == nil {
		return errors.New("atari8: missing context")
	}
	return ctx.Err()
}
func validText(s string, n int) bool { return len(s) <= n && utf8.ValidString(s) }
func validateOptions(o Options) error {
	if !validText(o.FormatID, 64) || !validText(o.ModeID, 64) || !validText(o.Filename, 4096) {
		return errors.New("atari8: invalid or excessive source hint")
	}
	if o.Profile != nil {
		for _, s := range []string{o.Profile.Hardware, o.Profile.VideoStandard, o.Profile.PaletteID} {
			if !validText(s, 128) {
				return errors.New("atari8: invalid or excessive profile")
			}
		}
	}
	for _, b := range [][]byte{o.Components.Bitmap, o.Components.Charset, o.Components.Screen, o.Components.Registers, o.Components.Stored} {
		if len(b) > MaxInputBytes {
			return errors.New("atari8: excessive native component")
		}
	}
	return nil
}
func ownedProfile(p *Profile) Profile {
	if p == nil {
		return Profile{Hardware: "antic-gtia", VideoStandard: "pal", PaletteID: "atari8-canonical-pal"}
	}
	r := *p
	r.Hardware = strings.Clone(p.Hardware)
	r.VideoStandard = strings.Clone(p.VideoStandard)
	r.PaletteID = strings.Clone(p.PaletteID)
	if p.Interlaced != nil {
		v := *p.Interlaced
		r.Interlaced = &v
	}
	return r
}
func cloneBytes(ctx context.Context, b []byte) ([]byte, error) {
	if b == nil {
		return nil, nil
	}
	r := make([]byte, len(b))
	for at := 0; at < len(b); at += 64 << 10 {
		if e := ctx.Err(); e != nil {
			return nil, e
		}
		copy(r[at:min(len(b), at+(64<<10))], b[at:min(len(b), at+(64<<10))])
	}
	if e := ctx.Err(); e != nil {
		return nil, e
	}
	return r, nil
}
