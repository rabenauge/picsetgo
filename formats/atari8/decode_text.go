package atari8

import "context"

func decodeText(ctx context.Context, d *Decoded, m Mode) error {
	columns, rows := d.Width/d.GlyphWidth, d.Height/d.GlyphHeight
	colored := m.ID == "antic-6-text" || m.ID == "antic-7-text"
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
			foreground := registerAt(d.Native.Registers, 1)
			if colored {
				glyph = int(code & 63)
				slot := 1 + int(code>>6)
				if slot < len(d.Native.Registers) {
					foreground = d.Native.Registers[slot]
				}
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
				for px := 0; px < d.GlyphWidth; px++ {
					var color byte
					if m.BitsPerPixel == 2 {
						value := int((bits >> uint(6-px*2)) & 3)
						if value == 3 && code&128 != 0 {
							color = registerAt(d.Native.Registers, 4)
						} else {
							color = registerAt(d.Native.Registers, value)
						}
					} else {
						set := bits&(128>>uint(px)) != 0
						inverse := (m.ID == "antic-2-text" || m.ID == "antic-3-text") && code&128 != 0
						color = registerAt(d.Native.Registers, 0)
						if set != inverse {
							color = foreground
						}
					}
					d.Indices[(cy*d.GlyphHeight+py)*d.Width+cx*d.GlyphWidth+px] = color
				}
			}
		}
	}
	return nil
}
