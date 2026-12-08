package atari8

import (
	"context"
	"encoding/binary"
	"errors"
	"image"
	"image/color"

	"github.com/rabenauge/picsetgo/internal/bitplane"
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
	var rgba [256]uint32
	for i, c := range d.Palette {
		rgba[i] = uint32(c.R) | uint32(c.G)<<8 | uint32(c.B)<<16 | uint32(c.A)<<24
	}
	for y := range d.Height {
		if e = ctx.Err(); e != nil {
			return nil, e
		}
		indices := d.Indices[y*d.Width:][:d.Width]
		row := d.Pixels.Pix[y*d.Pixels.Stride:][:d.Pixels.Stride]
		for x, index := range indices {
			binary.LittleEndian.PutUint32(row[x*4:], rgba[index])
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

func writeMulticolor(dst []byte, bits byte, colors []byte) {
	pixel := dst[:4]
	pixel[0], pixel[1], pixel[2], pixel[3] = colors[bits>>6], colors[(bits>>4)&3], colors[(bits>>2)&3], colors[bits&3]
}

func decodeBitmap(ctx context.Context, d *Decoded, m Mode) error {
	var colors [16]byte
	copy(colors[:], d.Native.Registers)
	background := colors[0]
	switch m.ID {
	case "gtia-9":
		for i := range colors {
			colors[i] = background&0xf0 | byte(i)
		}
	case "gtia-11":
		for i := range colors {
			colors[i] = byte(i<<4) | background&0x0f
		}
	}
	for y := range d.Height {
		if e := ctx.Err(); e != nil {
			return e
		}
		row := d.Native.Bitmap[y*m.BytesPerLine:][:m.BytesPerLine]
		dst := d.Indices[y*d.Width:][:d.Width]
		switch m.BitsPerPixel {
		case 1:
			for x, bits := range row {
				bitplane.PutMonoByte(dst[x*8:], bits, colors[0], colors[1])
			}
		case 2:
			for x, bits := range row {
				writeMulticolor(dst[x*4:], bits, colors[:4])
			}
		case 4:
			for x, bits := range row {
				pair := dst[x*2:][:2]
				pair[0], pair[1] = colors[bits>>4], colors[bits&15]
			}
		}
	}
	return nil
}
