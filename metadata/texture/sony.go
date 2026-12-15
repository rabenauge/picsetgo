package texture

import (
	"encoding/binary"
	"fmt"

	"github.com/rabenauge/picsetgo/metadata"
)

func (d *document) tim() error {
	b, err := d.read(0, 20)
	if err != nil {
		return err
	}
	if le.Uint32(b) != 16 {
		return errHeader
	}
	flags := le.Uint32(b[4:])
	mode := flags & 7
	t := &d.t
	t.Platform = "PlayStation"
	t.NativeFlags["flags"] = flags
	if flags&8 != 0 {
		size := le.Uint32(b[8:])
		entries := u16(b[16:]) * u16(b[18:])
		if size < 12 || entries == 0 || uint64(size) < 12+2*uint64(entries) {
			return errHeader
		}
		t.PaletteFormat, t.PaletteEntries = "RGB555/STP", entries
		if mode < 2 {
			perPalette := uint32(16) << (4 * mode)
			if u16(b[16:])%perPalette != 0 {
				return errHeader
			}
			t.PaletteCount = entries / perPalette
		}
		b, err = d.read(8+int64(size), 12)
		if err != nil {
			return err
		}
	} else {
		b = b[8:]
	}
	words := u16(b[8:])
	d.h = u16(b[10:])
	if le.Uint32(b) < 12 || uint64(le.Uint32(b)) < 12+2*uint64(words)*uint64(d.h) {
		return errHeader
	}
	t.VRAMPosition = &metadata.TexturePosition{X: u16(b[4:]), Y: u16(b[6:])}
	if mode > 3 {
		return fmt.Errorf("%w: TIM mode %d has no fixed pixel width", metadata.ErrUnsupported, mode)
	}
	t.TextureFormat = enum(mode, "INDEX4", "INDEX8", "RGB555/STP", "RGB24")
	t.BitsPerPixel = []uint32{4, 8, 16, 24}[mode]
	d.w = words * 16 / t.BitsPerPixel
	return nil
}

func (d *document) tim2() error {
	b, err := d.read(0, 16)
	if err != nil {
		return err
	}
	if string(b[:4]) != "TIM2" || b[5] > 1 {
		return errHeader
	}
	t := &d.t
	d.m.Variant = fmt.Sprintf("TIM2 v%d", b[4])
	t.Platform, t.TextureCount = "PlayStation 2", u16(b[6:])
	b, err = d.read(16<<(3*b[5]), 48)
	if err != nil {
		return err
	}
	if u16(b[12:]) < 48 || u16(b[12:]) > le.Uint32(b) {
		return errHeader
	}
	d.w, d.h = u16(b[20:]), u16(b[22:])
	t.MipmapCount = uint32(b[17])
	t.NativeFlags = map[string]uint32{"pictureFormat": uint32(b[16]), "clutType": uint32(b[18]), "imageType": uint32(b[19]), "gsRegs": le.Uint32(b[40:])}
	names := []string{"None", "RGB16", "RGB24", "RGB32", "INDEX4", "INDEX8"}
	id := b[19]
	if id > 0 && id < 6 {
		t.TextureFormat, t.BitsPerPixel = names[id], []uint32{0, 16, 24, 32, 4, 8}[id]
	} else {
		d.unknown(uint32(id))
	}
	if entries := u16(b[14:]); entries > 0 {
		t.PaletteEntries, t.PaletteFormat = entries, enum(uint32(b[18]&63), names[:4]...)
		if id == 4 || id == 5 {
			size := uint32(16) << (4 * (id - 4))
			if entries%size != 0 {
				return errHeader
			}
			t.PaletteCount = entries / size
		}
	}
	return nil
}

type gimBlock struct {
	kind            uint16
	next, data, end int64
}

func (d *document) gimBlock(order binary.ByteOrder, off, limit int64) (gimBlock, error) {
	var g gimBlock
	if limit-off < 16 {
		return g, errHeader
	}
	b, err := d.read(off, 16)
	if err != nil {
		return g, err
	}
	g.kind = order.Uint16(b)
	g.end = off + int64(order.Uint32(b[4:]))
	g.next = off + int64(order.Uint32(b[8:]))
	g.data = off + int64(order.Uint32(b[12:]))
	if g.end > limit || g.data < off+16 || g.data > g.end || g.next > g.end || ((g.kind == 2 || g.kind == 3) && g.next < off+16) {
		return g, errHeader
	}
	return g, nil
}

func (d *document) gim() error {
	b, err := d.read(0, 16)
	if err != nil {
		return err
	}
	var order binary.ByteOrder = le
	switch string(b[:8]) {
	case "MIG.00.1":
	case ".GIM1.00":
		order = be
		d.t.ByteOrder = "big"
	default:
		return errHeader
	}
	root, err := d.gimBlock(order, 16, 1<<33)
	if err != nil {
		return err
	}
	if root.kind != 2 {
		return errHeader
	}
	d.t.Platform = "PlayStation"
	d.t.TextureCount = 0
	blocks := 0
	for off := root.next; off < root.end; {
		blocks++
		if blocks > 16384 {
			return errHeader
		}
		pic, err := d.gimBlock(order, off, root.end)
		if err != nil {
			return err
		}
		off = pic.end
		if pic.kind != 3 {
			continue
		}
		d.t.TextureCount++
		if d.t.TextureCount > 1 {
			continue
		}
		for at := pic.next; at < pic.end; {
			blocks++
			if blocks > 16384 {
				return errHeader
			}
			child, err := d.gimBlock(order, at, pic.end)
			if err != nil {
				return err
			}
			at = child.end
			if child.kind != 4 && child.kind != 5 {
				continue
			}
			if child.end-child.data < 48 {
				return errHeader
			}
			s, err := d.read(child.data, 48)
			if err != nil {
				return err
			}
			word := func(n int) uint32 { return uint32(order.Uint16(s[n:])) }
			if word(0) < 48 || word(42) == 0 || word(46) == 0 {
				return errHeader
			}
			f := word(4)
			extended := f >= 0x108 && f <= 0x10a
			if extended {
				f -= 0x100
			}
			name := enum(f, "RGBA5650", "RGBA5551", "RGBA4444", "RGBA8888", "INDEX4", "INDEX8", "INDEX16", "INDEX32", "DXT1", "DXT3", "DXT5")
			t := &d.t
			if child.kind == 5 {
				t.PaletteFormat, t.PaletteCount, t.PaletteEntries = name, word(46), word(8)*word(10)
				continue
			}
			if d.w != 0 {
				continue
			}
			d.w, d.h = word(8), word(10)
			t.TextureFormat, t.MipmapCount, t.BitsPerPixel = name, word(42), word(12)
			t.NativeFlags = map[string]uint32{"pixelOrder": word(6), "imageFormat": word(4), "frames": word(46)}
			if f >= 8 && f <= 10 {
				d.block(name)
			}
			if extended {
				t.TextureFormat += "EXT"
			}
		}
	}
	return nil
}
