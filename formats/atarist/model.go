// Package atarist inspects, decodes, analyzes, converts and encodes native
// Atari ST/STE DEGAS, NEOchrome and RAW planar screen formats.
// Legacy degas/neochrome decoder defaults remain independent. Input/options are
// borrowed synchronously; Decoded owns every returned array.
package atarist

import (
	"image"
	"image/color"
)

type Profile struct {
	Hardware      string `json:"hardware,omitempty"`
	VideoStandard string `json:"videoStandard,omitempty"`
	PaletteID     string `json:"paletteId,omitempty"`
	Interlaced    *bool  `json:"interlaced,omitempty"`
}
type Options struct {
	FormatID string        `json:"formatId,omitempty"`
	ModeID   string        `json:"modeId,omitempty"`
	Filename string        `json:"filename,omitempty"`
	Palette  []color.NRGBA `json:"palette,omitempty"`
	Profile  *Profile      `json:"displayProfile,omitempty"`
}
type Header struct {
	FormatID, ModeID                                                               string
	Width, Height, Planes, AspectX, AspectY                                        int
	PayloadBytes                                                                   int64
	resolution, screenOffset, storedEnd, footerOffset, footerBytes, trailingOffset int
	compressed                                                                     bool
}
type Warning struct {
	Code    string         `json:"code"`
	Message string         `json:"message"`
	Details map[string]any `json:"details,omitempty"`
}
type Section struct {
	ID   string `json:"id"`
	Data []byte `json:"data"`
}
type Decoded struct {
	Header
	Pixels     *image.NRGBA
	Indices    []byte
	Palette    []color.NRGBA
	Profile    Profile
	Components map[string][]byte
	Metadata   map[string]any
	Warnings   []Warning
	Preserved  []Section
}

func modeHeader(mode string) (Header, bool) {
	h := Header{ModeID: mode, AspectX: 1, AspectY: 1}
	switch mode {
	case "st-low":
		h.Width, h.Height, h.Planes = 320, 200, 4
	case "st-medium":
		h.Width, h.Height, h.Planes, h.AspectY = 640, 200, 2, 2
	case "st-high":
		h.Width, h.Height, h.Planes = 640, 400, 1
	default:
		return Header{}, false
	}
	return h, true
}
func modeAt(i int) (Header, bool) {
	if i < 0 || i > 2 {
		return Header{}, false
	}
	return modeHeader([]string{"st-low", "st-medium", "st-high"}[i])
}
