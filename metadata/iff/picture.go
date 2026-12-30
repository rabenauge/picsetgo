package iff

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"

	"github.com/rabenauge/picsetgo/metadata"
)

func recordPictureComponent(m *metadata.Metadata, c chunk) {
	id := c.id()
	component := metadata.NativeComponent{Name: id, Offset: new(int64(c.offset)), Size: new(int64(len(c.data())))}
	switch id {
	case "RBOD", "IDAT":
	case "RGHD", "RCOL", "RSCM", "RFLG", "IHDR", "IPAR", "PLTE", "YUVS":
		component.NativeIndex = new(len(m.Native))
		m.Native = append(m.Native, metadata.NativeBlock{Standard: "IFF", Name: id, Data: bytes.Clone(c.data())})
	default:
		return
	}
	if m.Retro == nil {
		m.Retro = &metadata.RetroMetadata{}
	}
	m.Retro.NativeComponents = append(m.Retro.NativeComponents, component)
}

func readPicture(ctx context.Context, m *metadata.Metadata, g *group) error {
	id := "RGHD"
	if m.Variant == "IMAG" {
		id = "IHDR"
		if len(g.chunks) == 0 || g.chunks[0].id() != id {
			return errors.New("iff: expected initial IMAG IHDR")
		}
	}
	var header []byte
	for _, c := range g.chunks {
		if err := ctx.Err(); err != nil {
			return err
		}
		if c.id() == id {
			if header != nil {
				return fmt.Errorf("iff: duplicate %s", id)
			}
			header = c.data()
		}
	}
	if id == "RGHD" {
		return readRGFX(m, header)
	}
	return readIMAG(m, header)
}

func readRGFX(m *metadata.Metadata, h []byte) error {
	if len(h) < 52 {
		return errors.New("iff: missing or truncated RGHD")
	}
	word := func(off int) uint32 { return binary.BigEndian.Uint32(h[off:]) }
	m.Width, m.Height = int(int32(word(8))), int(int32(word(12)))
	if m.Width <= 0 || m.Height <= 0 || word(28) > 128 {
		return errors.New("iff: invalid RGFX dimensions or pixel width")
	}
	r, t := m.Retro, m.Technical
	r.Platform = "Amiga"
	r.NativeWidth, r.NativeHeight = m.Width, m.Height
	r.PageWidth, r.PageHeight = max(0, int(int32(word(16)))), max(0, int(int32(word(20))))
	for _, b := range m.Native {
		switch b.Name {
		case "RCOL":
			if len(b.Data) < 8+3*256 || len(r.Palette) > 0 {
				return errors.New("iff: short or duplicate RGFX palette")
			}
			readPalette(m, b.Data[8:8+3*256])
			if index := binary.BigEndian.Uint32(b.Data[4:]); binary.BigEndian.Uint32(b.Data) != 0 && index < 256 {
				r.TransparentIndex = new(uint16(index))
				t.HasAlpha = new(true)
			}
		case "RSCM":
			if len(b.Data) >= 12 {
				r.ModeID = new(binary.BigEndian.Uint32(b.Data))
			}
		}
	}
	t.BitsPerPixel = int(word(28))
	t.Compression = map[uint32]string{0: "None", 1: "XPK", 2: "ZIP"}[word(36)]
	if x, y := word(40), word(44); x > 0 && y > 0 {
		t.PixelAspectRatio = new(float64(y) / float64(x))
	}
	switch word(48) & 0x3fffffff {
	case 0, 1:
		t.ColorModel = "Indexed"
		if word(48)&0x3fffffff == 0 && word(24) <= 8 {
			r.Bitplanes = int(word(24))
		}
	case 2, 4, 0x10, 0x20, 0x40, 0x80, 0x100, 0x200:
		t.ColorModel = "RGB"
		t.HasAlpha = new(word(48)&0xc0000000 != 0)
		if *t.HasAlpha {
			t.ColorModel = "RGBA"
		}
	}
	return nil
}

func readIMAG(m *metadata.Metadata, h []byte) error {
	if len(h) < 14 {
		return errors.New("iff: truncated CD-i IHDR")
	}
	be := binary.BigEndian
	m.Width, m.Height = int(be.Uint16(h)), int(be.Uint16(h[4:]))
	model := be.Uint16(h[6:])
	if model != 10 && (m.Width == 0 || m.Height == 0) {
		return errors.New("iff: invalid CD-i dimensions")
	}
	r, t := m.Retro, m.Technical
	r.Platform = "CD-i"
	r.NativeWidth, r.NativeHeight = m.Width, m.Height
	t.BitsPerPixel = int(be.Uint16(h[8:]))
	t.ColorModel = map[uint16]string{1: "RGB888", 2: "RGB555", 3: "DYUV", 4: "CLUT8", 5: "CLUT7", 6: "CLUT4", 7: "CLUT3", 8: "CLUT7", 9: "CLUT3", 10: "Palette"}[model]
	if model == 8 || model == 9 {
		t.Compression = "RLE"
	}
	for _, b := range m.Native {
		if b.Name == "IPAR" && len(b.Data) >= 22 {
			r.PageWidth, r.PageHeight = int(be.Uint16(b.Data[8:])), int(be.Uint16(b.Data[10:]))
			r.Hotspot = &metadata.FrameOffset{X: int(be.Uint16(b.Data[12:])), Y: int(be.Uint16(b.Data[14:]))}
			if x, y := be.Uint16(b.Data[4:]), be.Uint16(b.Data[6:]); x > 0 && y > 0 {
				t.PixelAspectRatio = new(float64(y) / float64(x))
			}
		}
		if b.Name != "PLTE" {
			continue
		}
		if len(b.Data) < 4 || len(r.Palette) > 0 {
			return errors.New("iff: short or duplicate CD-i palette")
		}
		start, count := int(be.Uint16(b.Data)), int(be.Uint16(b.Data[2:]))
		if start+count > 1<<16 || len(b.Data) != 4+count*3 {
			return errors.New("iff: invalid CD-i palette bounds")
		}
		readPalette(m, b.Data[4:])
		for i := range r.ColorRegisters {
			r.ColorRegisters[i].Index += uint16(start)
		}
	}
	return nil
}
