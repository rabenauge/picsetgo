package atarist

import (
	"context"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"path/filepath"
	"slices"
	"strings"

	"github.com/rabenauge/picsetgo/internal/bitplane"
)

// DecodeContext mirrors the actual indexed Atari ST consumers, including palette
// order, STE bit rotation, opaque fallback codes and inactive filename hints.
func DecodeContext(ctx context.Context, data []byte, o Options) (*Decoded, error) {
	h, e := InspectContext(ctx, data, o)
	if e != nil {
		return nil, e
	}
	d := &Decoded{Header: h, Components: map[string][]byte{}, Metadata: map[string]any{}, Warnings: []Warning{}, Preserved: []Section{}}
	var words []uint16
	if h.FormatID == "atari-st.raw-planar" {
		words = make([]uint16, len(o.Palette))
		for i, c := range o.Palette {
			words[i] = paletteWord(c, o.Profile != nil && o.Profile.Hardware == "ste")
		}
		d.Metadata["raw"] = 1
		d.Components["screen"] = slices.Clone(data)
	} else {
		words = make([]uint16, 16)
		start := 2
		if h.FormatID == "atari-st.neochrome" {
			start = 4
		}
		for i := range words {
			words[i] = binary.BigEndian.Uint16(data[start+i*2:])
		}
		d.Metadata["resolution"] = h.resolution
		if h.FormatID == "atari-st.neochrome" {
			d.Metadata["flag"] = int(binary.BigEndian.Uint16(data))
			var name strings.Builder
			for _, b := range data[36:48] {
				if b == 0 {
					break
				}
				name.WriteRune(rune(b))
			}
			d.Metadata["filename"] = name.String()
			d.Components["colorAnimation"] = slices.Clone(data[48:56])
			d.Components["screen"] = slices.Clone(data[128:])
		} else {
			compressed := 0
			if h.compressed {
				compressed = 1
			}
			d.Metadata["compressed"] = compressed
			d.Components["stored"] = slices.Clone(data[h.screenOffset:h.storedEnd])
			if h.footerBytes != 0 {
				d.Components["colorAnimation"] = slices.Clone(data[h.footerOffset : h.footerOffset+h.footerBytes])
			}
			if h.trailingOffset != 0 {
				tail := data[h.trailingOffset:]
				d.Preserved = append(d.Preserved, Section{ID: "degas.trailing", Data: slices.Clone(tail)})
				noun, suffix := "bytes", ""
				if len(tail) == 1 {
					noun = "byte"
				}
				if h.footerBytes != 0 {
					suffix = " and Elite footer"
				}
				d.Warnings = append(d.Warnings, Warning{Code: "UNKNOWN_TRAILING_DATA", Message: fmt.Sprintf("Preserved %d %s after the DEGAS image%s.", len(tail), noun, suffix), Details: map[string]any{"bytes": len(tail), "eliteFooterSeparated": h.footerBytes != 0}})
			}
		}
	}
	ste := o.Profile != nil && o.Profile.Hardware == "ste"
	if h.ModeID != "st-high" {
		for _, word := range words {
			ste = ste || word&0x888 != 0
		}
	}
	if h.ModeID == "st-high" {
		d.Palette = []color.NRGBA{{R: 255, G: 255, B: 255, A: 255}, {A: 255}}
		if h.FormatID != "atari-st.raw-planar" && words[0]&1 == 0 {
			d.Palette[0], d.Palette[1] = d.Palette[1], d.Palette[0]
		}
	} else {
		size := min(len(words), 1<<h.Planes)
		d.Palette = make([]color.NRGBA, size)
		for i, w := range words[:size] {
			d.Palette[i] = color.NRGBA{R: expand(w>>8, (w>>11)&1, ste), G: expand(w>>4, (w>>7)&1, ste), B: expand(w, (w>>3)&1, ste), A: 255}
		}
	}
	if o.Profile != nil {
		d.Profile = *o.Profile
		// Detection also considers STE palette bits. Report the hardware actually
		// used above so re-exporting this profile cannot quantize STE colors to ST.
		d.Profile.Hardware = "st"
		if ste {
			d.Profile.Hardware = "ste"
		}
		if d.Profile.VideoStandard == "" {
			d.Profile.VideoStandard = "pal"
		}
		if d.Profile.Interlaced != nil {
			v := *d.Profile.Interlaced
			d.Profile.Interlaced = &v
		}
	} else {
		hardware, upper := "st", "ST"
		if ste {
			hardware, upper = "ste", "STE"
		}
		d.Profile = Profile{Hardware: hardware, VideoStandard: "pal", PaletteID: hardware + "-hardware"}
		d.Warnings = append(d.Warnings, Warning{Code: "ASSUMED_DISPLAY_PROFILE", Message: "Inferred " + upper + " palette and assumed PAL"})
	}
	if h.FormatID == "atari-st.degas" || h.FormatID == "atari-st.degas-compressed" {
		if w := filenameWarning(o.Filename, h); w != nil {
			d.Warnings = append([]Warning{*w}, d.Warnings...)
		}
	}
	screen := data[h.screenOffset:h.storedEnd]
	if h.compressed {
		var planar [32000]byte
		if _, e = unpack(ctx, screen, planar[:]); e != nil {
			return nil, e
		}
		screen = make([]byte, 32000)
		planeRowBytes := h.Width / 8
		rowBytes := planeRowBytes * h.Planes
		for y := 0; y < h.Height; y++ {
			if e = ctx.Err(); e != nil {
				return nil, e
			}
			for group := 0; group < h.Width/16; group++ {
				for plane := 0; plane < h.Planes; plane++ {
					source := y*rowBytes + plane*planeRowBytes + group*2
					target := y*rowBytes + (group*h.Planes+plane)*2
					copy(screen[target:target+2], planar[source:source+2])
				}
			}
		}
		d.Components["screen"] = screen
	} else if _, ok := d.Components["screen"]; !ok {
		d.Components["screen"] = slices.Clone(screen[:32000])
	}
	d.Indices = make([]byte, h.Width*h.Height)
	d.Pixels = image.NewNRGBA(image.Rect(0, 0, h.Width, h.Height))
	// Raw screens can supply a partial palette. Missing entries render opaque black.
	var rgba [16]uint32
	for i := range rgba {
		c := color.NRGBA{A: 255}
		if i < len(d.Palette) {
			c = d.Palette[i]
		}
		rgba[i] = uint32(c.R)<<24 | uint32(c.G)<<16 | uint32(c.B)<<8 | uint32(c.A)
	}
	rowBytes := h.Width / 8 * h.Planes
	for y := 0; y < h.Height; y++ {
		if e = ctx.Err(); e != nil {
			return nil, e
		}
		indices := d.Indices[y*h.Width : (y+1)*h.Width]
		bitplane.DecodeInterleaved(indices, screen[y*rowBytes:(y+1)*rowBytes], h.Planes)
		pixels := d.Pixels.Pix[y*d.Pixels.Stride : (y+1)*d.Pixels.Stride]
		for _, code := range indices {
			binary.BigEndian.PutUint32(pixels, rgba[code])
			pixels = pixels[4:]
		}
	}
	if e = ctx.Err(); e != nil {
		return nil, e
	}
	return d, nil
}
func expand(main, extra uint16, ste bool) byte {
	if ste {
		return byte((((main & 7) << 1) | extra) * 17)
	}
	return byte(((main&7)*255 + 3) / 7)
}
func paletteWord(c color.NRGBA, ste bool) uint16 {
	if ste {
		r, g, b := (uint16(c.R)*15+127)/255, (uint16(c.G)*15+127)/255, (uint16(c.B)*15+127)/255
		return (r&1)<<11 | (r>>1)<<8 | (g&1)<<7 | (g>>1)<<4 | (b&1)<<3 | b>>1
	}
	return ((uint16(c.R)*7+127)/255)<<8 | ((uint16(c.G)*7+127)/255)<<4 | (uint16(c.B)*7+127)/255
}
func filenameWarning(name string, h Header) *Warning {
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(name), "."))
	if len(ext) != 3 || (ext[:2] != "pi" && ext[:2] != "pc") || ext[2] < '1' || ext[2] > '3' {
		return nil
	}
	expected := int(ext[2] - '1')
	actual := h.resolution & 0x7fff
	compressed := ext[:2] == "pc"
	if expected == actual && compressed == h.compressed {
		return nil
	}
	labels := []string{"ST Low 320x200x16", "ST Medium 640x200x4", "ST High 640x400x2"}
	family := func(v bool) string {
		if v {
			return "compressed PC"
		}
		return "uncompressed PI"
	}
	return &Warning{Code: "FILENAME_EXTENSION_MISMATCH", Message: fmt.Sprintf("Filename extension .%s indicates %s %s, but the file contains %s %s data.", strings.ToUpper(ext), labels[expected], family(compressed), labels[actual], family(h.compressed)), Details: map[string]any{"extension": ext, "expectedModeId": []string{"st-low", "st-medium", "st-high"}[expected], "actualModeId": h.ModeID, "expectedCompressed": compressed, "actualCompressed": h.compressed}}
}
