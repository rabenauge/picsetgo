package iff

import (
	"context"
	"encoding/hex"
	"fmt"
	"io"
	"strings"

	"github.com/rabenauge/picsetgo/metadata"
)

// PalettePatch changes either a complete stored CMAP or selected RGB
// registers. Frame selects a zero-based direct ILBM child of an ANIM.
// A nil Frame selects the outer FORM.
type PalettePatch struct {
	Frame          *int                     `json:"frame,omitempty"`
	Palette        []string                 `json:"palette,omitempty"`        // #rrggbb or #rrggbbff
	ColorRegisters []metadata.ColorRegister `json:"colorRegisters,omitempty"` // packed 0xRRGGBB
}

// RewritePalette updates only the selected CMAP triples in ILBM, ACBM,
// PBM or ANIM. It preserves all chunk lengths, original padding, bitplanes,
// frame deltas and scanline overrides. Use a separate destination stream.
func RewritePalette(ctx context.Context, src io.Reader, dst io.Writer, patch PalettePatch) error {
	if src == nil || dst == nil {
		return fmt.Errorf("%w: missing palette input or output", metadata.ErrInvalidPatch)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if (len(patch.Palette) == 0) == (len(patch.ColorRegisters) == 0) || max(len(patch.Palette), len(patch.ColorRegisters)) > 256 {
		return fmt.Errorf("%w: supply either a palette or color registers (1..256 entries)", metadata.ErrInvalidPatch)
	}
	d, err := parse(ctx, src)
	if err != nil {
		return err
	}
	g := &d.root
	switch string(g.header[8:12]) {
	case "ILBM", "ACBM", "PBM ", "ANIM":
	default:
		return fmt.Errorf("%w: palette edits require indexed IFF", metadata.ErrUnsupported)
	}
	if patch.Frame != nil {
		i := *patch.Frame
		if i < 0 || i >= len(d.frames) {
			return fmt.Errorf("%w: IFF frame %d out of range", metadata.ErrInvalidPatch, i)
		}
		g = d.frames[i]
	}
	var cmap []byte
	for _, c := range g.chunks {
		switch c.id() {
		case "BMHD":
			if planes := c.data()[8]; planes == 0 || planes > 8 {
				return fmt.Errorf("%w: non-indexed bitmap", metadata.ErrUnsupported)
			}
		case "CMAP":
			if cmap != nil {
				return fmt.Errorf("%w: multiple CMAP chunks in selected scope", metadata.ErrUnsupported)
			}
			cmap = c.data()
		}
	}
	if len(cmap) == 0 || len(cmap) > 3*256 {
		return fmt.Errorf("%w: expected an existing CMAP with 1..256 colors", metadata.ErrUnsupported)
	}
	if len(patch.Palette) > 0 && len(patch.Palette) != len(cmap)/3 {
		return fmt.Errorf("%w: expected %d CMAP colors", metadata.ErrInvalidPatch, len(cmap)/3)
	}
	for i, s := range patch.Palette {
		if len(s) == 9 && strings.EqualFold(s[7:], "ff") {
			s = s[:7]
		}
		if len(s) != 7 || s[0] != '#' {
			return fmt.Errorf("%w: expected opaque RGB color at index %d", metadata.ErrInvalidPatch, i)
		}
		if _, err := hex.Decode(cmap[i*3:], []byte(s[1:])); err != nil {
			return fmt.Errorf("%w: invalid RGB at index %d", metadata.ErrInvalidPatch, i)
		}
	}
	var changed [256]bool
	for _, r := range patch.ColorRegisters {
		if int(r.Index) >= len(cmap)/3 || r.Value > 0xffffff || changed[r.Index] {
			return fmt.Errorf("%w: invalid or repeated CMAP register %d", metadata.ErrInvalidPatch, r.Index)
		}
		changed[r.Index] = true
		rgb := cmap[int(r.Index)*3:]
		rgb[0], rgb[1], rgb[2] = byte(r.Value>>16), byte(r.Value>>8), byte(r.Value)
	}
	return d.root.write(ctx, dst)
}
