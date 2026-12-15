package textureinfo

import (
	"fmt"

	"github.com/rabenauge/picsetgo/internal/gxtexture"
	"github.com/rabenauge/picsetgo/metadata"
)

func GX(t *metadata.TextureMetadata, f gxtexture.PixelFormat) {
	t.ByteOrder, t.Platform, t.TextureFormat = "big", "GameCube/Wii", f.String()
	w, h, n := f.Layout()
	if n == 0 {
		return
	}
	if f == gxtexture.CMPR {
		// CMPR tiles hold four 4x4 compressed blocks.
		BC(t, "BC1")
	} else {
		t.BitsPerPixel = uint32(n * 8 / (w * h))
	}
}

func enum(id uint32, names ...string) string {
	if id < uint32(len(names)) {
		return names[id]
	}
	return fmt.Sprintf("%#x", id)
}

func GXSampler(x *metadata.TextureMetadata, s, t, min, mag uint32) {
	wrap := []string{"Clamp", "Repeat", "Mirror"}
	filter := []string{"Nearest", "Linear", "NearestMipmapNearest", "LinearMipmapNearest", "NearestMipmapLinear", "LinearMipmapLinear"}
	x.WrapMode = map[string]string{"s": enum(s, wrap...), "t": enum(t, wrap...)}
	x.FilterMode = map[string]string{"min": enum(min, filter...), "mag": enum(mag, filter...)}
}
