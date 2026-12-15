package texture

import (
	"fmt"

	"github.com/rabenauge/picsetgo/internal/gxtexture"
	"github.com/rabenauge/picsetgo/metadata/internal/textureinfo"
)

func (d *document) gx(f gxtexture.PixelFormat) {
	textureinfo.GX(&d.t, f)
	if d.t.BitsPerPixel == 0 && d.t.GPUCompression == "" {
		d.unknown(uint32(f))
	}
}

func enum(id uint32, names ...string) string {
	if id < uint32(len(names)) {
		return names[id]
	}
	return fmt.Sprintf("%#x", id)
}

func (d *document) gxPalette(id, n uint32) {
	if n != 0 {
		d.t.PaletteCount, d.t.PaletteEntries, d.t.PaletteFormat = 1, n, gxtexture.PaletteFormat(id).String()
	}
}

func (d *document) bti() error {
	b, err := d.read(0, gxtexture.BTIHeaderSize)
	if err != nil {
		return err
	}
	h, err := gxtexture.ParseBTI(b)
	if err != nil {
		return err
	}
	d.w, d.h, d.t.MipmapCount = uint32(h.Width), uint32(h.Height), uint32(h.Mipmaps)
	d.gx(h.Format)
	d.gxPalette(uint32(h.PaletteFormat), uint32(h.PaletteEntries))
	textureinfo.GXSampler(&d.t, uint32(b[6]), uint32(b[7]), uint32(b[20]), uint32(b[21]))
	d.t.NativeFlags = map[string]uint32{"alpha": uint32(b[1]), "palette": uint32(b[8]), "mipmap": uint32(b[16])}
	return nil
}

func (d *document) tex0() error {
	b, err := d.read(0, 64)
	if err != nil {
		return err
	}
	version := be.Uint32(b[8:])
	if string(b[:4]) != "TEX0" || version < 1 || version > 3 {
		return errHeader
	}
	dim, offset := 28, 16
	if version == 2 {
		dim, offset = 32, 20
	}
	if start := be.Uint32(b[offset:]); start < 64 || start > be.Uint32(b[4:]) {
		return errHeader
	}
	d.w, d.h = big16(b[dim:]), big16(b[dim+2:])
	d.gx(gxtexture.PixelFormat(be.Uint32(b[dim+4:])))
	d.t.Platform = "Wii"
	d.t.MipmapCount = be.Uint32(b[dim+8:])
	d.m.Variant = fmt.Sprintf("TEX0 v%d", version)
	return nil
}

func (d *document) tpl() error {
	b, err := d.read(0, 12)
	if err != nil {
		return err
	}
	table := int64(be.Uint32(b[8:]))
	count := be.Uint32(b[4:])
	if string(b[:4]) != "\x00\x20\xaf\x30" || table < 12 || count == 0 {
		return errHeader
	}
	desc, err := d.read(table, 8)
	if err != nil {
		return err
	}
	start, pal := int64(be.Uint32(desc)), int64(be.Uint32(desc[4:]))
	if start < table+8*int64(count) || pal != 0 && pal < start+36 && start < pal+12 {
		return errHeader
	}
	b, err = d.read(start, 36)
	if err != nil {
		return err
	}
	d.t.TextureCount = count
	d.w, d.h = big16(b[2:]), big16(b)
	d.gx(gxtexture.PixelFormat(be.Uint32(b[4:])))
	d.t.MipmapCount = uint32(b[34]) + 1
	if b[33] > b[34] {
		return errHeader
	}
	textureinfo.GXSampler(&d.t, be.Uint32(b[12:]), be.Uint32(b[16:]), be.Uint32(b[20:]), be.Uint32(b[24:]))
	d.t.NativeFlags = map[string]uint32{"edgeLOD": uint32(b[32]), "unpacked": uint32(b[35])}
	if pal != 0 {
		if pal < table+8*int64(count) {
			return errHeader
		}
		p, err := d.read(pal, 12)
		if err != nil {
			return err
		}
		d.gxPalette(be.Uint32(p[4:]), big16(p))
	}
	return nil
}
