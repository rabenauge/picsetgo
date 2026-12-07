package atarist

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"image/color"
	"io"
	"sync"

	"github.com/rabenauge/picsetgo/internal/nativeexport"
)

func nativePaletteWord(c color.NRGBA, ste bool) uint16 {
	if ste {
		r, g, b := (int(c.R)*15+127)/255, (int(c.G)*15+127)/255, (int(c.B)*15+127)/255
		return uint16((r&1)<<11 | (r>>1)<<8 | (g&1)<<7 | (g>>1)<<4 | (b&1)<<3 | b>>1)
	}
	return uint16((int(c.R)*7+127)/255<<8 | (int(c.G)*7+127)/255<<4 | (int(c.B)*7+127)/255)
}

// Each writer borrows one workspace until its final synchronous Write returns.
// Only compressed exports need the optional 32,800-byte PackBits buffer.
type encodeScratch struct {
	screen [32000]byte
	header [128]byte
	packed []byte
}

var encodePool = sync.Pool{New: func() any { return new(encodeScratch) }}

func encodePlanarContext(ctx context.Context, r Raster, m Mode, out []byte) error {
	at := 0
	for y := 0; y < m.Height; y++ {
		if e := ctx.Err(); e != nil {
			return e
		}
		for x, index := range r.Indices[y*m.Width : (y+1)*m.Width] {
			if int(index) >= m.MaxColors {
				return fmt.Errorf("atarist: pixel (%d,%d) index %d exceeds the %d-color mode", x, y, index, m.MaxColors)
			}
		}
		for group := 0; group < m.Width/16; group++ {
			for plane := 0; plane < m.Planes; plane++ {
				var word uint16
				for x := 0; x < 16; x++ {
					if r.Indices[y*m.Width+group*16+x]&(1<<plane) != 0 {
						word |= 0x8000 >> x
					}
				}
				binary.BigEndian.PutUint16(out[at:at+2], word)
				at += 2
			}
		}
	}
	return ctx.Err()
}
func atariWriteContext(ctx context.Context, w io.Writer, data []byte) error {
	for len(data) > 0 {
		if e := ctx.Err(); e != nil {
			return e
		}
		part := data[:min(len(data), 32<<10)]
		n, e := w.Write(part)
		if e != nil {
			return e
		}
		if n != len(part) {
			return io.ErrShortWrite
		}
		data = data[len(part):]
	}
	return ctx.Err()
}

// EncodeContext writes PI/PC/NEO/RAW bytes without modifying native inputs.
// It validates the complete input shape/sections before any writer output. Long
// scans and bounded output chunks poll cancellation. Headered formats round the
// first sixteen palette entries to ST/STE hardware words; missing entries become
// black. Palette alpha is not stored. RAW contains only interleaved screen bytes.
func EncodeContext(ctx context.Context, w io.Writer, r Raster, format string, o EncodeOptions) ([]Warning, error) {
	if ctx == nil || nativeexport.NilWriter(w) {
		return nil, errors.New("atarist: encoding needs context and writer")
	}
	if e := ctx.Err(); e != nil {
		return nil, e
	}
	m, e := resolveTarget(Target{FormatID: format, ModeID: r.ModeID, Profile: r.Profile})
	if e != nil {
		return nil, e
	}
	if r.ModeID == "" || r.Width != m.Width || r.Height != m.Height || len(r.Indices) != m.Width*m.Height {
		return nil, errors.New("atarist: native indices and dimensions must match the selected mode")
	}
	if len(r.Palette) > 256 || len(r.Preserved) > 256 {
		return nil, errors.New("atarist: excessive palette or preserved section count")
	}
	var total, unknown int64
	degas := m.FormatID == "atari-st.degas" || m.FormatID == "atari-st.degas-compressed"
	for _, section := range r.Preserved {
		if e = ctx.Err(); e != nil {
			return nil, e
		}
		if int64(len(section.Data)) > (64<<20)-total {
			return nil, errors.New("atarist: preserved sections exceed 64 MiB")
		}
		total += int64(len(section.Data))
		if degas {
			if section.ID != "degas.trailing" {
				return nil, fmt.Errorf("atarist: unsupported preserved section %q for DEGAS output", section.ID)
			}
			unknown += int64(len(section.Data))
		}
	}
	if degas && r.ColorAnimation != nil && len(r.ColorAnimation) != 32 {
		return nil, errors.New("atarist: DEGAS Elite colorAnimation must be exactly 32 bytes")
	}
	if m.FormatID == "atari-st.neochrome" && len(r.ColorAnimation) > 8 {
		return nil, errors.New("atarist: NEOchrome colorAnimation must fit its 8-byte header field")
	}
	scratch := encodePool.Get().(*encodeScratch)
	defer encodePool.Put(scratch)
	payload := scratch.screen[:]
	if e = encodePlanarContext(ctx, r, m, payload); e != nil {
		return nil, e
	}
	if m.FormatID == "atari-st.degas-compressed" {
		if scratch.packed == nil {
			// Each of the 800 independent 40-byte blocks adds at most one byte.
			scratch.packed = make([]byte, 0, 32800)
		}
		payload, e = packNativePC(ctx, scratch.packed[:0], payload, m)
		if e != nil {
			return nil, e
		}
	}
	var header []byte
	switch m.FormatID {
	case "atari-st.degas", "atari-st.degas-compressed":
		header = scratch.header[:34]
		resolution := uint16(m.Planes / 2)
		// Resolution IDs run in the opposite order from bit depth.
		if m.ModeID == "st-low" {
			resolution = 0
		} else if m.ModeID == "st-medium" {
			resolution = 1
		} else {
			resolution = 2
		}
		if m.FormatID == "atari-st.degas-compressed" {
			resolution |= 0x8000
		}
		binary.BigEndian.PutUint16(header, resolution)
		for i := 0; i < 16; i++ {
			var c color.NRGBA
			if i < len(r.Palette) {
				c = r.Palette[i]
			}
			binary.BigEndian.PutUint16(header[2+i*2:], nativePaletteWord(c, m.Profile.Hardware == "ste"))
		}
	case "atari-st.neochrome":
		header = scratch.header[:128]
		clear(header)
		for i := 0; i < 16; i++ {
			var c color.NRGBA
			if i < len(r.Palette) {
				c = r.Palette[i]
			}
			binary.BigEndian.PutUint16(header[4+i*2:], nativePaletteWord(c, m.Profile.Hardware == "ste"))
		}
		copy(header[48:56], r.ColorAnimation)
	}
	keep := m.FormatID == "atari-st.degas-compressed" && o.PreserveUnknown
	size := int64(len(header) + len(payload))
	if degas {
		size += int64(len(r.ColorAnimation))
	}
	if keep {
		size += unknown
	}
	if size > 64<<20 {
		return nil, errors.New("atarist: encoded output exceeds 64 MiB")
	}
	warnings := []Warning{}
	if unknown > 0 && !keep {
		noun := "bytes"
		if unknown == 1 {
			noun = "byte"
		}
		warnings = append(warnings, Warning{Code: "UNKNOWN_DATA_OMITTED", Message: fmt.Sprintf("Omitted %d preserved trailing %s from DEGAS output.", unknown, noun), Details: map[string]any{"bytes": unknown}})
	}
	if e = atariWriteContext(ctx, w, header); e != nil {
		return nil, e
	}
	if e = atariWriteContext(ctx, w, payload); e != nil {
		return nil, e
	}
	if degas {
		if e = atariWriteContext(ctx, w, r.ColorAnimation); e != nil {
			return nil, e
		}
	}
	if keep {
		for _, section := range r.Preserved {
			if e = atariWriteContext(ctx, w, section.Data); e != nil {
				return nil, e
			}
		}
	}
	return warnings, ctx.Err()
}
