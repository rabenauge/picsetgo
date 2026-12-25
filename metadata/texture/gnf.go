package texture

import (
	"context"
	"io"
	"strings"

	"github.com/rabenauge/picsetgo/internal/gnf"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/textureinfo"
)

// GNFAdapter selects a zero-based PS4 texture descriptor.
type GNFAdapter struct{ Index int }

func (a GNFAdapter) ForEntry(index int) metadata.CapabilityProvider { return GNFAdapter{Index: index} }
func (GNFAdapter) Capabilities() metadata.Capabilities              { return Adapter{Format: "gnf"}.Capabilities() }
func (a GNFAdapter) Read(ctx context.Context, src io.Reader) (*metadata.Metadata, error) {
	return Adapter{Format: "gnf"}.read(ctx, src, a.Index)
}

func (d *document) gnf() error {
	dir, err := gnf.Open(d.read)
	if err != nil {
		return err
	}
	tex, err := dir.Texture(d.index)
	if err != nil {
		return err
	}
	d.w, d.h = uint32(tex.Width), uint32(tex.Height)
	t := &d.t
	t.Platform, t.Swizzle = "PlayStation 4", tex.Swizzle
	t.TextureCount, t.MipmapCount, t.FaceCount = uint32(dir.Count), uint32(tex.Levels), uint32(tex.Faces)
	t.NativeFlags = map[string]uint32{
		"version": 2, "alignment": dir.Alignment, "textureIndex": uint32(d.index), "textureType": tex.Type,
		"formatID": tex.ID, "numberFormat": tex.Number, "tileMode": tex.TileMode, "pitch": uint32(tex.Pitch),
	}
	f := tex.Format()
	t.TextureFormat, t.SRGB = f.Name, f.SRGB
	switch f.Block {
	case 0:
		d.unknown(tex.ID)
	case 1:
		t.BitsPerPixel = uint32(f.Bytes * 8)
	default:
		family, _, _ := strings.Cut(f.Name, "_")
		textureinfo.BC(t, family)
	}
	return nil
}
