package retro

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"

	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/streamio"
)

// AtariPatch selects either individual native words or the complete display
// palette, in the same order and notation as [metadata.RetroMetadata].
// ColorRegisters replaces full 16-bit words, including STE and reserved bits.
// Palette preserves those bits and requires exact opaque Atari ST colors.
type AtariPatch struct {
	ColorRegisters []metadata.ColorRegister `json:"colorRegisters,omitempty"`
	Palette        []string                 `json:"palette,omitempty"`
}

// RewriteAtari copies a DEGAS or NEOchrome file, changing only the requested
// palette words. It validates up to 1 MiB of input before writing. Packed
// screens, animation data and trailing bytes pass through unchanged.
// Atari 8-bit Graphics 0 dumps contain no stored palette or registers.
func RewriteAtari(ctx context.Context, format string, src io.Reader, dst io.Writer, patch AtariPatch) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	off := 2
	switch format {
	case "degas":
	case "neochrome":
		off = 4
	default:
		return fmt.Errorf("%w: Atari palette editing for %q", metadata.ErrUnsupported, format)
	}
	if src == nil || dst == nil {
		return fmt.Errorf("%w: missing Atari input or output", metadata.ErrInvalidPatch)
	}
	if (len(patch.ColorRegisters) == 0) == (len(patch.Palette) == 0) || len(patch.ColorRegisters) > 16 || len(patch.Palette) > 16 {
		return fmt.Errorf("%w: supply either 1..16 color registers or a complete Atari palette", metadata.ErrInvalidPatch)
	}
	data, err := io.ReadAll(io.LimitReader(streamio.WithContext(ctx, src), maxScreen+1))
	if err != nil {
		return err
	}
	key, err := Detect(bytes.NewReader(data), int64(len(data)), data)
	if err != nil {
		return err
	}
	if key != format {
		return fmt.Errorf("%w: invalid or oversized %s screen", metadata.ErrUnsupported, format)
	}
	words := data[off : off+32]
	var seen [16]bool
	for _, r := range patch.ColorRegisters {
		if r.Index >= 16 || r.Value > 0xffff || seen[r.Index] {
			return fmt.Errorf("%w: invalid or repeated Atari register %d with value %d", metadata.ErrInvalidPatch, r.Index, r.Value)
		}
		seen[r.Index] = true
		binary.BigEndian.PutUint16(words[2*r.Index:], uint16(r.Value))
	}
	if len(patch.Palette) > 0 {
		mode := binary.BigEndian.Uint16(data[off-2:]) & 3
		if err := setAtariPalette(words, patch.Palette, mode, format); err != nil {
			return err
		}
	}
	return streamio.Write(ctx, dst, data)
}

func setAtariPalette(words []byte, palette []string, mode uint16, format string) error {
	n := [3]int{16, 4, 2}[mode]
	if len(palette) != n {
		return fmt.Errorf("%w: this Atari mode requires %d palette entries", metadata.ErrInvalidPatch, n)
	}
	var colors [16]uint16
	for i, s := range palette {
		w, ok := stColor(s)
		if !ok {
			return fmt.Errorf("%w: entry %d must be an exact opaque Atari ST color in #rrggbbaa notation", metadata.ErrInvalidPatch, i)
		}
		colors[i] = w
	}
	be := binary.BigEndian
	if mode == 2 {
		// Only DEGAS can invert the monochrome display, using bit zero.
		if colors[0] == 0 && colors[1] == 0x777 {
			if format == "degas" {
				words[1] &^= 1
			}
		} else if format == "degas" && colors[0] == 0x777 && colors[1] == 0 {
			words[1] |= 1
		} else {
			return fmt.Errorf("%w: invalid monochrome %s palette", metadata.ErrInvalidPatch, format)
		}
		return nil
	}
	for i, w := range colors[:n] {
		dst := words[2*i:]
		be.PutUint16(dst, be.Uint16(dst)&^0x0777|w)
	}
	return nil
}

// Invert the registered ST decoders' floor(v * 255 / 7) expansion exactly.
func stColor(s string) (uint16, bool) {
	var rgba [4]byte
	if len(s) != 9 || s[0] != '#' {
		return 0, false
	}
	if _, err := hex.Decode(rgba[:], []byte(s[1:])); err != nil || rgba[3] != 255 {
		return 0, false
	}
	var word uint16
	for _, v := range rgba[:3] {
		c := (uint16(v)*7 + 127) / 255
		if c*255/7 != uint16(v) {
			return 0, false
		}
		word = word<<4 | c
	}
	return word, true
}
