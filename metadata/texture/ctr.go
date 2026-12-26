package texture

import (
	"context"
	"fmt"
	"io"

	"github.com/rabenauge/picsetgo/internal/ctrtexture"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/textureinfo"
)

// CTPKAdapter selects a zero-based texture, independent of the mip level.
type CTPKAdapter struct{ Index int }

func (CTPKAdapter) ForEntry(index int) metadata.CapabilityProvider { return CTPKAdapter{Index: index} }
func (CTPKAdapter) Capabilities() metadata.Capabilities {
	return Adapter{Format: "ctpk"}.Capabilities()
}
func (a CTPKAdapter) Read(ctx context.Context, src io.Reader) (*metadata.Metadata, error) {
	return Adapter{Format: "ctpk"}.read(ctx, src, a.Index)
}

func (d *document) ctr() error {
	var tex ctrtexture.Texture
	var err error
	if d.m.Format == "ctpk" {
		dir, e := ctrtexture.OpenCTPK(d.read)
		if e != nil {
			return e
		}
		tex, err = dir.Texture(d.index)
	} else {
		r, _ := d.at.(io.Reader)
		s, e := imagelimit.InputSection(r)
		if e != nil {
			return e
		}
		if s != nil {
			tex, err = ctrtexture.FooterAt(s, s.Size())
		} else {
			tex, err = ctrtexture.ReadFooter(d.src)
		}
	}
	if err != nil {
		return err
	}
	d.w, d.h = uint32(tex.Width), uint32(tex.Height)
	t := &d.t
	t.Name, t.Platform, t.Swizzle = tex.Name, "Nintendo 3DS", ctrtexture.Swizzle
	t.TextureCount, t.MipmapCount = uint32(tex.Count), uint32(tex.Levels)
	t.TextureFormat, t.BitsPerPixel = tex.Format.String(), uint32(tex.Format.Bits())
	t.NativeFlags = map[string]uint32{"formatID": tex.ID, "version": tex.Version, "textureIndex": uint32(tex.Index)}
	if d.m.Format == "ctpk" {
		t.NativeFlags["textureType"] = uint32(tex.Type)
		t.NativeFlags["timestamp"] = tex.Timestamp
	} else {
		t.NativeFlags["alignment"] = uint32(tex.Alignment)
		t.NativeFlags["orientation"] = uint32(tex.Orientation)
	}
	if t.BitsPerPixel == 0 {
		d.unknown(tex.ID)
	} else if tex.Format == ctrtexture.ETC1 || tex.Format == ctrtexture.ETC1A4 {
		textureinfo.Block(t, t.TextureFormat, 4, 4, tex.Format.Bits()*2)
	}
	if tex.Orientation != 0 {
		d.m.Warnings = append(d.m.Warnings, fmt.Sprintf("unsupported BCLIM orientation %d", tex.Orientation))
	}
	return nil
}
