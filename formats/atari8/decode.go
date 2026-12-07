package atari8

import (
	"context"
	"errors"
	"image"
	"image/color"
)

type decodePlan struct {
	header                                     Header
	mode                                       Mode
	bitmap, charset, screen, registers, stored []byte
	picType, picOffset                         int
}

func preflight(ctx context.Context, data []byte, o Options) (decodePlan, error) {
	var p decodePlan
	if e := validContext(ctx); e != nil {
		return p, e
	}
	if len(data) > MaxInputBytes {
		return p, errors.New("atari8: primary exceeds 64 MiB")
	}
	if e := validateOptions(o); e != nil {
		return p, e
	}
	id := o.FormatID
	if id == "" {
		candidates := Probe(data, o.Filename)
		best := -1
		ambiguous := false
		for i, c := range candidates {
			if best < 0 || c.Confidence > candidates[best].Confidence {
				best = i
				ambiguous = false
			} else if c.Confidence == candidates[best].Confidence {
				ambiguous = true
			}
		}
		if best < 0 {
			return p, errors.New("atari8: no native format recognized")
		}
		if ambiguous {
			return p, errors.New("atari8: ambiguous format; select an explicit format hint")
		}
		id = candidates[best].FormatID
	}
	f, ok := findFormat(id)
	if !ok {
		return p, errors.New("atari8: unknown format")
	}
	modeID := o.ModeID
	if f.ID != "atari8.raw" {
		modeID = f.ModeID
	}
	m, e := ModeInfo(f.ID, modeID)
	if e != nil {
		return p, e
	}
	p.mode = m
	p.picType = -1
	p.header = Header{FormatID: f.ID, ModeID: m.ID, Kind: "raster", Width: m.Width, Height: m.Height, AspectX: m.AspectX, AspectY: m.AspectY}
	if o.Components.Registers != nil {
		p.registers = o.Components.Registers[:min(len(o.Components.Registers), m.RegisterCount)]
	} else {
		p.registers = defaultRegisters(m.RegisterCount)
	}
	if m.Storage == "text" {
		p.header.Kind = "charset"
		p.charset = data
		if o.Components.Charset != nil {
			p.charset = o.Components.Charset
		}
		small := m.ID == "antic-6-text" || m.ID == "antic-7-text"
		needed := 1024
		p.header.GlyphCount = 128
		if small {
			needed = 512
			p.header.GlyphCount = 64
		}
		if len(p.charset) < needed {
			return p, errors.New("atari8: charset is truncated")
		}
		p.header.GlyphWidth = 8
		if m.BitsPerPixel == 2 {
			p.header.GlyphWidth = 4
		}
		p.header.GlyphHeight = m.ScanLinesPerRow
		columns, rows := 16, (p.header.GlyphCount+15)/16
		if o.Components.Screen != nil {
			rows = 192 / m.ScanLinesPerRow
			if m.ID == "antic-3-text" {
				rows = 20
			}
			columns = m.BytesPerLine
			n := columns * rows
			if len(o.Components.Screen) < n {
				return p, errors.New("atari8: screen memory is truncated")
			}
			p.screen = o.Components.Screen[:n]
		}
		p.header.Width = columns * p.header.GlyphWidth
		p.header.Height = rows * p.header.GlyphHeight
	} else if f.ID == "atari8.pic" {
		p.picOffset, p.picType, e = picPreflight(ctx, data)
		if e != nil {
			return p, e
		}
		p.registers = data[13:17]
		p.stored = data
		if p.picType == 0 {
			p.bitmap = data[p.picOffset : p.picOffset+7680]
		}
	} else {
		n := m.BytesPerLine * m.Height
		if len(data) < n {
			return p, errors.New("atari8: bitmap is truncated")
		}
		p.bitmap = data[:n]
		if f.ID == "atari8.gr9" {
			p.registers = []byte{0}
			if len(data) > 7680 {
				p.registers[0] = data[7680]
			}
		}
		if f.ID == "atari8.mic" && len(data) >= 7684 {
			p.registers = data[7680:7684]
		}
	}
	nativeBitmap := len(p.bitmap)
	if p.picType > 0 {
		nativeBitmap = 7680
	}
	// Includes conservative room for metadata and temporary PIC stripe storage.
	p.header.PayloadBytes = int64(p.header.Width*p.header.Height)*5 + 256*4 + int64(nativeBitmap+len(p.charset)+len(p.screen)+len(p.registers)+len(p.stored)) + (64 << 10)
	return p, ctx.Err()
}
func defaultRegisters(count int) []byte {
	if count == 2 {
		return []byte{0, 14}
	}
	r := []byte{0, 40, 136, 202, 14, 72, 104, 184, 216}
	return r[:count]
}
func HeaderContext(ctx context.Context, data []byte, o Options) (Header, error) {
	p, e := preflight(ctx, data, o)
	if e != nil {
		return Header{}, e
	}
	return p.header, nil
}
func DecodeContext(ctx context.Context, data []byte, o Options) (*Decoded, error) {
	p, e := preflight(ctx, data, o)
	if e != nil {
		return nil, e
	}
	d := &Decoded{Header: p.header, Profile: ownedProfile(o.Profile)}
	if len(o.Palette) == 256 {
		d.Palette = append([]color.NRGBA(nil), o.Palette...)
	} else {
		d.Palette = CanonicalPalette(d.Profile.VideoStandard)
	}
	if o.Profile == nil {
		d.Warnings = []Warning{{Code: "ASSUMED_DISPLAY_PROFILE", Message: "Used the canonical Atari 8-bit PAL profile"}}
	}
	if p.picType > 0 {
		d.Native.Bitmap, e = expandPic(ctx, p.stored, p.picOffset, p.picType)
	} else {
		d.Native.Bitmap, e = cloneBytes(ctx, p.bitmap)
	}
	if e != nil {
		return nil, e
	}
	if d.Native.Charset, e = cloneBytes(ctx, p.charset); e != nil {
		return nil, e
	}
	if d.Native.Screen, e = cloneBytes(ctx, p.screen); e != nil {
		return nil, e
	}
	if d.Native.Registers, e = cloneBytes(ctx, p.registers); e != nil {
		return nil, e
	}
	if d.Native.Stored, e = cloneBytes(ctx, p.stored); e != nil {
		return nil, e
	}
	d.Indices = make([]byte, d.Width*d.Height)
	if d.Kind == "charset" {
		e = decodeText(ctx, d, p.mode)
	} else {
		e = decodeBitmap(ctx, d, p.mode)
	}
	if e != nil {
		return nil, e
	}
	d.Pixels = image.NewNRGBA(image.Rect(0, 0, d.Width, d.Height))
	for y := 0; y < d.Height; y++ {
		if e = ctx.Err(); e != nil {
			return nil, e
		}
		for x := 0; x < d.Width; x++ {
			at := y*d.Width + x
			c := d.Palette[d.Indices[at]]
			q := d.Pixels.Pix[at*4 : at*4+4]
			q[0], q[1], q[2], q[3] = c.R, c.G, c.B, c.A
		}
	}
	if e = ctx.Err(); e != nil {
		return nil, e
	}
	return d, nil
}
func registerAt(registers []byte, index int) byte {
	if index < 0 || index >= len(registers) {
		return 0
	}
	return registers[index]
}
func decodeBitmap(ctx context.Context, d *Decoded, m Mode) error {
	for y := 0; y < d.Height; y++ {
		if e := ctx.Err(); e != nil {
			return e
		}
		for xb := 0; xb < m.BytesPerLine; xb++ {
			v := d.Native.Bitmap[y*m.BytesPerLine+xb]
			if m.Storage == "gtia" {
				for n := 0; n < 2; n++ {
					nibble := int((v >> uint(4-n*4)) & 15)
					code := registerAt(d.Native.Registers, nibble)
					if m.ID == "gtia-9" {
						code = registerAt(d.Native.Registers, 0)&240 | byte(nibble)
					}
					if m.ID == "gtia-11" {
						code = byte(nibble<<4) | registerAt(d.Native.Registers, 0)&15
					}
					d.Indices[y*d.Width+xb*2+n] = code
				}
			} else {
				pixels := 8 / m.BitsPerPixel
				mask := byte((1 << uint(m.BitsPerPixel)) - 1)
				for x := 0; x < pixels; x++ {
					slot := int((v >> uint((pixels-x-1)*m.BitsPerPixel)) & mask)
					d.Indices[y*d.Width+xb*pixels+x] = registerAt(d.Native.Registers, slot)
				}
			}
		}
	}
	return nil
}
