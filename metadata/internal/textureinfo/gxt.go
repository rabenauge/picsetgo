package textureinfo

import (
	"strings"

	"github.com/rabenauge/picsetgo/internal/gxt"
	"github.com/rabenauge/picsetgo/metadata"
)

// GXT normalizes the GXM format for both header and decoded metadata.
func GXT(t *metadata.TextureMetadata, f gxt.Format) {
	t.Platform, t.ByteOrder, t.Swizzle = "PlayStation Vita", "little", f.Channels
	t.TextureFormat, t.BitsPerPixel = f.Name, uint32(f.Bits)
	if f.Colors != 0 {
		t.PaletteFormat = f.Channels + "8888"
		t.PaletteEntries = t.PaletteCount * uint32(f.Colors)
	}
	if f.PV != 0 {
		family, _, _ := strings.Cut(f.Name, "_")
		Block(t, family, f.PV.WordWidth(), 4, 8)
	} else if f.BlockBytes != 0 {
		family, _, _ := strings.Cut(f.Name, "_")
		Block(t, family, 4, 4, f.BlockBytes)
	}
}
