package texture

import (
	"context"
	"io"
	"strings"

	"github.com/rabenauge/picsetgo/internal/nintex"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/textureinfo"
)

// GTXAdapter selects a zero-based Wii U texture.
type GTXAdapter struct{ Index int }

func (GTXAdapter) ForEntry(i int) metadata.CapabilityProvider { return GTXAdapter{Index: i} }
func (GTXAdapter) Capabilities() metadata.Capabilities        { return Adapter{Format: "gtx"}.Capabilities() }
func (a GTXAdapter) Read(ctx context.Context, r io.Reader) (*metadata.Metadata, error) {
	return Adapter{Format: "gtx"}.read(ctx, r, a.Index)
}

// XTXAdapter selects a zero-based Tegra X1 texture.
type XTXAdapter struct{ Index int }

func (XTXAdapter) ForEntry(i int) metadata.CapabilityProvider { return XTXAdapter{Index: i} }
func (XTXAdapter) Capabilities() metadata.Capabilities        { return Adapter{Format: "xtx"}.Capabilities() }
func (a XTXAdapter) Read(ctx context.Context, r io.Reader) (*metadata.Metadata, error) {
	return Adapter{Format: "xtx"}.read(ctx, r, a.Index)
}

func (d *document) nintendo() error {
	r := d.src
	if src, ok := d.at.(io.Reader); ok {
		r = src
	}
	key := d.m.Format
	ts, err := nintex.Open(key, r)
	if err != nil {
		return err
	}
	if d.index < 0 || d.index >= len(ts) {
		return errHeader
	}
	tex := ts[d.index]
	d.w, d.h = uint32(tex.Width), uint32(tex.Height)
	t := &d.t
	t.TextureCount, t.MipmapCount = uint32(len(ts)), uint32(len(tex.Levels))
	if key == "txtr" {
		d.gx(tex.GX)
		d.gxPalette(uint32(tex.Palette), uint32(tex.Entries))
		t.NativeFlags["formatID"] = tex.ID
		return nil
	}
	t.Platform, t.ByteOrder, t.Swizzle = "Wii U", tex.ByteOrder(), tex.ChannelOrder()
	if key == "xtx" {
		t.Platform = "Nintendo Switch"
	}
	t.NativeFlags = tex.Flags(key, d.index)
	f := tex.Format
	t.TextureFormat, t.SRGB = f.Name, f.SRGB
	switch {
	case f.Bytes == 0:
		d.unknown(tex.ID)
	case f.ASTC != 0:
		textureinfo.Mobile(t, f.ASTC)
	case f.Width == 1:
		t.BitsPerPixel = uint32(8 * f.Bytes)
	default:
		family, _, _ := strings.Cut(f.Name, "_")
		textureinfo.BC(t, family)
	}
	return nil
}
