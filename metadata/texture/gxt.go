package texture

import (
	"context"
	"io"

	"github.com/rabenauge/picsetgo/internal/gxt"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/textureinfo"
)

// GXTAdapter reads the descriptor of one zero-based PlayStation Vita texture.
type GXTAdapter struct{ Index int }

func (GXTAdapter) ForEntry(index int) metadata.CapabilityProvider { return GXTAdapter{Index: index} }
func (GXTAdapter) Capabilities() metadata.Capabilities            { return Adapter{Format: "gxt"}.Capabilities() }
func (a GXTAdapter) Read(ctx context.Context, src io.Reader) (*metadata.Metadata, error) {
	return Adapter{Format: "gxt"}.read(ctx, src, a.Index)
}

func (d *document) gxt() error {
	dir, err := gxt.Open(d.read)
	if err != nil {
		return err
	}
	tex, err := dir.ReadTexture(d.read, d.index)
	if err != nil {
		return err
	}
	d.w, d.h = uint32(tex.Width), uint32(tex.Height)
	t := &d.t
	t.TextureCount, t.MipmapCount = uint32(dir.Count), uint32(tex.Levels)
	t.NativeFlags = map[string]uint32{
		"version": gxt.Version, "textureIndex": uint32(d.index), "textureType": tex.Layout,
		"formatID": tex.ID, "flags": tex.Flags,
	}
	if tex.Colors != 0 {
		t.NativeFlags["paletteIndex"] = tex.PaletteIndex
		t.PaletteCount = tex.PaletteCount
	}
	textureinfo.GXT(t, tex.Format)
	if tex.Bits == 0 {
		d.unknown(tex.ID)
	}
	return nil
}
