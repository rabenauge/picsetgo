package atarist

import (
	"errors"
	"image/color"
	"unicode/utf8"
)

// Target selects a native Atari display/output combination. An empty FormatID
// selects "atari-st.degas"; other formats are "atari-st.degas-compressed",
// "atari-st.neochrome" and "atari-st.raw-planar".
type Target struct {
	FormatID string  `json:"formatId"`
	ModeID   string  `json:"modeId"`
	Profile  Profile `json:"profile"`
}
type Mode struct {
	FormatID, ModeID                                                  string
	Width, Height, Planes, AspectX, AspectY, MaxColors, ComponentBits int
	Profile                                                           Profile
}

// Raster borrows exact native codes, ordered colors and optional source sections.
// Width/Height and index length must match ModeID. No input array is adopted.
type Raster struct {
	ModeID         string        `json:"modeId"`
	Width          int           `json:"width"`
	Height         int           `json:"height"`
	Palette        []color.NRGBA `json:"palette"`
	Indices        []byte        `json:"indices"`
	Profile        Profile       `json:"profile"`
	ColorAnimation []byte        `json:"colorAnimation"`
	Preserved      []Section     `json:"preserved"`
}
type EncodeOptions struct {
	// PreserveUnknown retains degas.trailing sections for compressed DEGAS.
	// Uncompressed DEGAS always omits them and returns an omission warning.
	PreserveUnknown bool `json:"preserveUnknown"`
}

func ResolveTarget(t Target) (Mode, error) {
	m, err := resolveTarget(t)
	if err == nil {
		m.Profile.Interlaced = new(bool)
	}
	return m, err
}

func resolveTarget(t Target) (Mode, error) {
	if t.FormatID == "" {
		t.FormatID = "atari-st.degas"
	}
	if t.ModeID == "" {
		t.ModeID = "st-low"
	}
	switch t.FormatID {
	case "atari-st.degas", "atari-st.degas-compressed", "atari-st.neochrome", "atari-st.raw-planar":
	default:
		return Mode{}, errors.New("atarist: unsupported export format")
	}
	h, ok := modeHeader(t.ModeID)
	if !ok {
		return Mode{}, errors.New("atarist: unsupported export mode")
	}
	if t.FormatID == "atari-st.neochrome" && h.ModeID != "st-low" {
		return Mode{}, errors.New("atarist: NEOchrome supports ST Low only")
	}
	p := t.Profile
	for _, text := range []string{p.Hardware, p.VideoStandard, p.PaletteID} {
		if len(text) > 128 || !utf8.ValidString(text) {
			return Mode{}, errors.New("atarist: invalid export profile text")
		}
	}
	if p.Hardware == "" {
		p.Hardware = "st"
	}
	if p.VideoStandard == "" {
		p.VideoStandard = "pal"
	}
	if p.Hardware != "st" && p.Hardware != "ste" {
		return Mode{}, errors.New("atarist: export hardware must be ST or STE")
	}
	if p.VideoStandard != "pal" && p.VideoStandard != "ntsc" || h.ModeID == "st-high" && p.VideoStandard != "pal" {
		return Mode{}, errors.New("atarist: unsupported export video standard")
	}
	if p.Interlaced != nil && *p.Interlaced {
		return Mode{}, errors.New("atarist: interlaced export is not supported")
	}
	bits := 3
	if p.Hardware == "ste" {
		bits = 4
	}
	if h.ModeID == "st-high" {
		bits = 0
	}
	return Mode{FormatID: t.FormatID, ModeID: h.ModeID, Width: h.Width, Height: h.Height, Planes: h.Planes, AspectX: h.AspectX, AspectY: h.AspectY, MaxColors: 1 << h.Planes, ComponentBits: bits, Profile: p}, nil
}

// EncodingBytes bounds screen, planar transpose, PackBits and small header work.
// Caller-owned source sections and the writer's storage are separate allowances.
func EncodingBytes() int64 { return 128 << 10 }
