package texture

import (
	"context"
	"io"
	"strings"

	"github.com/rabenauge/picsetgo/internal/bntx"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/textureinfo"
)

// BNTXAdapter selects a zero-based texture in the Switch texture table.
type BNTXAdapter struct{ Index int }

func (a BNTXAdapter) ForEntry(index int) metadata.CapabilityProvider {
	return BNTXAdapter{Index: index}
}

func (BNTXAdapter) Capabilities() metadata.Capabilities {
	return Adapter{Format: "bntx"}.Capabilities()
}

func (a BNTXAdapter) Read(ctx context.Context, src io.Reader) (*metadata.Metadata, error) {
	return Adapter{Format: "bntx"}.read(ctx, src, a.Index)
}

func (d *document) bntx() error {
	dir, err := bntx.Open(d.read)
	if err != nil {
		return err
	}
	tex, err := dir.Texture(d.index)
	if err != nil {
		return err
	}
	d.w, d.h = uint32(tex.Width), uint32(tex.Height)
	t := &d.t
	t.Name, t.Platform, t.ByteOrder = tex.Name, "Nintendo Switch", dir.ByteOrder
	size, faces := tex.Array()
	t.ArraySize, t.FaceCount, t.IsArray = uint32(size), uint32(faces), size > 1
	if tex.Depth > 1 {
		t.Depth = uint32(tex.Depth)
	}
	t.TextureCount, t.MipmapCount = uint32(dir.Count), uint32(len(tex.Offsets))
	t.Swizzle = tex.Swizzle
	t.NativeFlags = map[string]uint32{
		"formatID": tex.ID, "tileMode": uint32(tex.TileMode), "layout": tex.Layout,
		"textureType": tex.Type, "flags": tex.Flags, "alignment": tex.Alignment,
		"version": dir.Version, "textureIndex": uint32(d.index),
	}
	f := bntx.PixelFormat(tex.ID)
	t.TextureFormat, t.SRGB = f.Name, f.SRGB
	switch {
	case f.Bytes == 0:
		d.unknown(tex.ID)
	case f.ASTC != 0:
		textureinfo.Mobile(t, f.ASTC)
	case f.Width == 1:
		t.BitsPerPixel = uint32(f.Bytes * 8)
	default:
		family, _, _ := strings.Cut(f.Name, "_")
		textureinfo.BC(t, family)
	}
	return nil
}
