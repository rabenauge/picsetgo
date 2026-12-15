package ktx

import (
	"fmt"
	"strings"

	"github.com/rabenauge/picsetgo/internal/ktxformat"
	"github.com/rabenauge/picsetgo/metadata/internal/textureinfo"
)

func (d *document) describeFormat() {
	t := &d.texture
	t.TextureCount, t.IsArray = 1, t.ArraySize != 0
	if d.version == Version1 {
		textureinfo.OpenGL(t)
	} else {
		// The DFD owns the block dimensions, including vendor and multi-plane formats.
		b := d.prefix[d.dfdStart:]
		t.NativeFlags = map[string]uint32{"colorModel": uint32(b[12]), "transferFunction": uint32(b[14]), "flags": uint32(b[15])}
		t.SRGB = b[14] == 2
		if b[15]&1 != 0 {
			t.AlphaMode = "Premultiplied"
		}
		if f, ok := ktxformat.Vulkan(*t.VKFormat); ok {
			t.TextureFormat = f.Name
			t.SRGB = t.SRGB || f.SRGB
			if f.BC != "" || f.Mobile != 0 || f.PVFormat != 0 {
				t.GPUCompression, _, _ = strings.Cut(f.Name, "_")
			}
		} else if *t.VKFormat == 0 && (b[12] == 163 || b[12] == 166) {
			t.TextureFormat = map[byte]string{163: "ETC1S", 166: "UASTC"}[b[12]]
			t.GPUCompression = t.TextureFormat
		} else {
			t.TextureFormat = fmt.Sprintf("VK_FORMAT_%d", *t.VKFormat)
		}
	}
	textureinfo.Storage(t)
}
