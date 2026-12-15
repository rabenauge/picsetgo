package textureinfo

import (
	"fmt"
	"strings"

	"github.com/rabenauge/picsetgo/internal/ktxformat"
	"github.com/rabenauge/picsetgo/metadata"
)

func OpenGL(t *metadata.TextureMetadata) {
	id := t.GLInternalFormat
	if id >= 0x8b90 && id <= 0x8b99 {
		idx := id - 0x8b90
		t.PaletteFormat = []string{"RGB8", "RGBA8", "RGB565", "RGBA4", "RGB5_A1"}[idx%5]
		t.BitsPerPixel = 4 + 4*(idx/5)
		t.PaletteCount, t.PaletteEntries = 1, 1<<t.BitsPerPixel
		t.TextureFormat = fmt.Sprintf("PALETTE%d_%s_OES", t.BitsPerPixel, t.PaletteFormat)
		return
	}
	f, _ := ktxformat.GL(id)
	t.SRGB = f.SRGB
	switch {
	case f.BC != "":
		bc, _, _ := strings.Cut(f.BC, "_")
		if strings.HasPrefix(bc, "DXT") {
			bc = map[string]string{"DXT1": "BC1", "DXT3": "BC2", "DXT5": "BC3"}[bc]
		}
		BC(t, bc)
		t.TextureFormat = f.BC
	case f.Mobile != 0:
		Mobile(t, f.Mobile)
	case f.PVFormat != 0:
		version := 1
		if f.PVFormat.IsV2() {
			version = 2
		}
		PVRTC(t, version, f.PVFormat.BitsPerPixel())
	default:
		t.TextureFormat = f.Name
		if t.TextureFormat == "" {
			switch id {
			case 0x8d62:
				t.TextureFormat = "RGB565"
			case 0x8056:
				t.TextureFormat = "RGBA4"
			case 0x8057:
				t.TextureFormat = "RGB5_A1"
			default:
				t.TextureFormat = fmt.Sprintf("GL_%#x", id)
			}
		}
		switch t.GLType {
		case 0x1400, 0x1401, 0x1402, 0x1403, 0x1404, 0x1405, 0x1406, 0x140b:
			channels := map[uint32]uint32{0x1903: 1, 0x1906: 1, 0x1909: 1, 0x190a: 2, 0x8227: 2, 0x1907: 3, 0x80e0: 3, 0x1908: 4, 0x80e1: 4}
			t.BitsPerPixel = channels[t.GLFormat] * 8 * t.TypeSize
		case 0x8363, 0x8033, 0x8034:
			t.BitsPerPixel = 16
		}
	}
}
