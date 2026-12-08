// Package c64raw decodes explicitly described C64 bitmap and character memory.
// Headerless files are not registered for guessed format detection. Options,
// components and input bytes are immutable synchronous borrows for each call.
package c64raw

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"slices"
	"strings"

	"github.com/rabenauge/picsetgo/internal/bitplane"
)

// Options supplies the information absent from raw graphics memory. Nil Palette
// uses DefaultPalette; supplied palette entries retain their positions and alpha.
// Components may contain screen, colorRam, background, backgrounds, border, charset.
// A present empty character screen renders a blank screen; absent renders a sheet.
type Options struct {
	ModeID, VideoStandard string
	Palette               []color.NRGBA
	Components            map[string][]byte
}
type Header struct {
	ModeID, VideoStandard, Kind                 string
	Width, Height, GlyphCount, AspectX, AspectY int
	ScreenPresent, HasBorder                    bool
	BorderColorCode                             byte
	InputBytes, PayloadBytes                    int64
}
type Decoded struct {
	Header   Header
	Pixels   *image.NRGBA
	Indices  []byte
	Palette  []color.NRGBA
	Warnings []string
}

// DefaultPalette returns an independent canonical PAL-oriented display palette;
// native VIC-II color codes are positions, not nearest-color guesses.
func DefaultPalette() []color.NRGBA {
	return []color.NRGBA{
		{R: 0, G: 0, B: 0, A: 255}, {R: 255, G: 255, B: 255, A: 255}, {R: 129, G: 51, B: 56, A: 255}, {R: 117, G: 206, B: 200, A: 255},
		{R: 142, G: 60, B: 151, A: 255}, {R: 86, G: 172, B: 77, A: 255}, {R: 46, G: 44, B: 155, A: 255}, {R: 237, G: 241, B: 113, A: 255},
		{R: 142, G: 80, B: 41, A: 255}, {R: 85, G: 56, B: 0, A: 255}, {R: 196, G: 108, B: 113, A: 255}, {R: 74, G: 74, B: 74, A: 255},
		{R: 123, G: 123, B: 123, A: 255}, {R: 169, G: 255, B: 159, A: 255}, {R: 112, G: 109, B: 235, A: 255}, {R: 178, G: 178, B: 178, A: 255},
	}
}
func knownComponent(id string) bool {
	switch id {
	case "screen", "colorRam", "background", "backgrounds", "border", "charset":
		return true
	}
	return false
}

// Inspect validates all sizes and options before allocating any raster buffers.
// The aggregate input limit includes supplied unused/trailing component bytes.
func Inspect(length int, o Options) (Header, error) {
	h := Header{ModeID: o.ModeID, VideoStandard: o.VideoStandard, Kind: "raster", Width: 320, Height: 200, AspectX: 1, AspectY: 1}
	if length < 0 || length > 64<<20 || len(o.Components) > 6 {
		return Header{}, errors.New("c64 raw: invalid or oversized input")
	}
	h.InputBytes = int64(length)
	for id, data := range o.Components {
		if !knownComponent(id) || int64(len(data)) > 64<<20-h.InputBytes {
			return Header{}, errors.New("c64 raw: unknown or oversized component")
		}
		h.InputBytes += int64(len(data))
	}
	if o.Palette != nil && (len(o.Palette) < 1 || len(o.Palette) > 256) {
		return Header{}, errors.New("c64 raw: palette requires 1..256 entries")
	}
	if h.VideoStandard == "" {
		h.VideoStandard = "pal"
	}
	if h.VideoStandard != "pal" && h.VideoStandard != "ntsc" {
		return Header{}, errors.New("c64 raw: unknown video standard")
	}
	switch h.ModeID {
	case "hires-bitmap", "multicolor-bitmap":
		screen, present := o.Components["screen"]
		if !present {
			return Header{}, errors.New("c64 raw: screen memory required")
		}
		if length < 8000 || len(screen) < 1000 {
			return Header{}, errors.New("c64 raw: bitmap requires 8000 bitmap and 1000 screen bytes")
		}
		if h.ModeID == "multicolor-bitmap" {
			ram, present := o.Components["colorRam"]
			if !present || len(ram) < 1000 {
				return Header{}, errors.New("c64 raw: multicolor bitmap requires 1000 color RAM bytes")
			}
			h.Width = 160
			h.AspectX = 2
		}
		if border, present := o.Components["border"]; present {
			if len(border) != 1 {
				return Header{}, errors.New("c64 raw: border component requires exactly one byte")
			}
			h.HasBorder = true
			h.BorderColorCode = border[0] & 15
		}
	case "standard-char", "multicolor-char", "extended-background-char":
		h.Kind = "charset"
		n := length
		if charset, present := o.Components["charset"]; present {
			n = len(charset)
		}
		if n < 512 {
			return Header{}, errors.New("c64 raw: charset requires at least 64 glyphs")
		}
		h.GlyphCount = min(256, n/8)
		_, h.ScreenPresent = o.Components["screen"]
		if h.ScreenPresent {
			h.Width = 320
			h.Height = 200
		} else {
			h.Width = 128
			h.Height = (h.GlyphCount + 15) / 16 * 8
		}
		if h.ModeID == "multicolor-char" {
			h.Width /= 2
			h.AspectX = 2
		}
	default:
		return Header{}, fmt.Errorf("c64 raw: unknown mode %q", h.ModeID)
	}
	h.PayloadBytes = int64(h.Width*h.Height)*5 + 4096
	h.ModeID = strings.Clone(h.ModeID)
	h.VideoStandard = strings.Clone(h.VideoStandard)
	return h, nil
}
func componentByte(data []byte, i int, fallback byte) byte {
	if i >= 0 && i < len(data) {
		return data[i]
	}
	return fallback
}

// DecodeContext owns all returned arrays; no source or options storage is retained.
// Out-of-palette codes render opaque black without altering the native index.
func DecodeContext(ctx context.Context, data []byte, o Options) (*Decoded, error) {
	if ctx == nil {
		return nil, errors.New("c64 raw: nil context")
	}
	if e := ctx.Err(); e != nil {
		return nil, e
	}
	h, e := Inspect(len(data), o)
	if e != nil {
		return nil, e
	}
	palette := slices.Clone(o.Palette)
	if o.Palette == nil {
		palette = DefaultPalette()
	}
	d := &Decoded{Header: h, Pixels: image.NewNRGBA(image.Rect(0, 0, h.Width, h.Height)), Indices: make([]byte, h.Width*h.Height), Palette: palette}
	if o.VideoStandard == "" {
		d.Warnings = []string{"ASSUMED_DISPLAY_PROFILE: Used the canonical C64 PAL display profile"}
	}
	screen := o.Components["screen"]
	ram := o.Components["colorRam"]
	background := componentByte(o.Components["background"], 0, 0)
	backgrounds := o.Components["backgrounds"]
	if h.Kind == "raster" {
		for cell := 0; cell < 1000; cell++ {
			if e = ctx.Err(); e != nil {
				return nil, e
			}
			cx, cy := cell%40, cell/40
			sc := screen[cell]
			glyph := data[cell*8:][:8]
			if h.ModeID == "hires-bitmap" {
				for row, bits := range glyph {
					dst := d.Indices[(cy*8+row)*320+cx*8:]
					bitplane.PutMonoByte(dst, bits, sc&15, sc>>4)
				}
			} else {
				colors := [4]byte{background & 15, sc >> 4, sc & 15, ram[cell] & 15}
				for row, bits := range glyph {
					putMulticolorByte(d.Indices[(cy*8+row)*160+cx*4:], bits, colors)
				}
			}
		}
	} else {
		charset := data
		if override, present := o.Components["charset"]; present {
			charset = override
		}
		cells := h.GlyphCount
		columns := 16
		if h.ScreenPresent {
			cells = min(1000, len(screen))
			columns = 40
		}
		for cell := 0; cell < cells; cell++ {
			if e = ctx.Err(); e != nil {
				return nil, e
			}
			code := byte(cell)
			foreground := byte(1)
			if h.ScreenPresent {
				code = screen[cell]
				foreground = componentByte(ram, cell, 1)
			}
			glyph := int(code)
			bg := background
			if h.ModeID == "extended-background-char" {
				glyph &= 63
				bg = componentByte(backgrounds, int(code>>6), 0)
			}
			start := (cell / columns) * 8 * h.Width
			if h.ModeID == "multicolor-char" {
				start += (cell % columns) * 4
				colors := [4]byte{bg, componentByte(backgrounds, 0, 0), componentByte(backgrounds, 1, 0), foreground & 7}
				for row := range 8 {
					bits := componentByte(charset, glyph*8+row, 0)
					putMulticolorByte(d.Indices[start+row*h.Width:], bits, colors)
				}
			} else {
				start += (cell % columns) * 8
				for row := range 8 {
					bits := componentByte(charset, glyph*8+row, 0)
					bitplane.PutMonoByte(d.Indices[start+row*h.Width:], bits, bg, foreground&15)
				}
			}
		}
	}
	var rgba [256]uint32
	for i, c := range palette {
		rgba[i] = uint32(c.R) | uint32(c.G)<<8 | uint32(c.B)<<16 | uint32(c.A)<<24
	}
	for i := len(palette); i < len(rgba); i++ {
		rgba[i] = 0xff000000
	}
	for y := range h.Height {
		if e = ctx.Err(); e != nil {
			return nil, e
		}
		dst := d.Pixels.Pix[y*d.Pixels.Stride:][:d.Pixels.Stride]
		for _, code := range d.Indices[y*h.Width:][:h.Width] {
			binary.LittleEndian.PutUint32(dst, rgba[code])
			dst = dst[4:]
		}
	}
	if e = ctx.Err(); e != nil {
		return nil, e
	}
	return d, nil
}

func putMulticolorByte(dst []byte, bits byte, colors [4]byte) {
	dst[0], dst[1], dst[2], dst[3] = colors[bits>>6], colors[(bits>>4)&3], colors[(bits>>2)&3], colors[bits&3]
}
