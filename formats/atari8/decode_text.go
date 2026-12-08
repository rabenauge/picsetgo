package atari8

import (
	"context"

	"github.com/rabenauge/picsetgo/internal/bitplane"
)

func decodeText(ctx context.Context, d *Decoded, m Mode) error {
	columns, rows := d.Width/d.GlyphWidth, d.Height/d.GlyphHeight
	colored := m.ID == "antic-6-text" || m.ID == "antic-7-text"
	var colors [4]byte
	copy(colors[:], d.Native.Registers)
	altColors := colors
	altColors[3] = registerAt(d.Native.Registers, 4)
	background := colors[0]
	canInvert := m.ID == "antic-2-text" || m.ID == "antic-3-text"
	for cy := 0; cy < rows; cy++ {
		if e := ctx.Err(); e != nil {
			return e
		}
		for cx := 0; cx < columns; cx++ {
			position := cy*columns + cx
			if d.Native.Screen == nil && position >= d.GlyphCount {
				continue
			}
			code := byte(position)
			if d.Native.Screen != nil {
				code = d.Native.Screen[position]
			}
			glyph := int(code & 127)
			foreground := colors[1]
			if colored {
				glyph = int(code & 63)
				slot := 1 + int(code>>6)
				if slot < len(d.Native.Registers) {
					foreground = d.Native.Registers[slot]
				}
			}
			inverse := canInvert && code&128 != 0
			glyphColors := colors[:]
			if code&128 != 0 {
				glyphColors = altColors[:]
			}
			for py := 0; py < d.GlyphHeight; py++ {
				sourceRow := py * 8 / d.GlyphHeight
				if m.ID == "antic-3-text" {
					shift := 0
					if glyph >= 96 {
						shift = 2
					}
					sourceRow = min(7, max(0, py-shift))
				}
				bits := d.Native.Charset[glyph*8+sourceRow]
				offset := (cy*d.GlyphHeight+py)*d.Width + cx*d.GlyphWidth
				if m.BitsPerPixel == 2 {
					writeMulticolor(d.Indices[offset:], bits, glyphColors)
				} else {
					if inverse {
						bits = ^bits
					}
					bitplane.PutMonoByte(d.Indices[offset:], bits, background, foreground)
				}
			}
		}
	}
	return nil
}
