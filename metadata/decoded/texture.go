package decoded

import (
	"math"
	"math/bits"
	"strings"

	"github.com/rabenauge/picsetgo/internal/ddsfile"
	"github.com/rabenauge/picsetgo/internal/gxt"
	"github.com/rabenauge/picsetgo/internal/gxtexture"
	"github.com/rabenauge/picsetgo/internal/ktxformat"
	"github.com/rabenauge/picsetgo/internal/texturemobile"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/textureinfo"
)

// readTexture projects the decoder's retained fields. A selected mip level
// cannot establish the base dimensions of the original texture.
func readTexture(m *metadata.Metadata, fields map[string]any) {
	if len(fields) == 0 {
		return
	}
	number := func(key string) uint32 {
		switch v := fields[key].(type) {
		case int:
			if v >= 0 && uint64(v) <= math.MaxUint32 {
				return uint32(v)
			}
		case uint32:
			return v
		case uint16:
			return uint32(v)
		case byte:
			return uint32(v)
		}
		return 0
	}
	text := func(key string) string { s, _ := fields[key].(string); return s }
	t := &metadata.TextureMetadata{Type: "2D", TextureFormat: text("pixelFormat"), MipmapCount: number("mipmapCount"),
		TextureCount: max(1, number("textureCount"), number("pictureCount")), FaceCount: max(1, number("faceCount")), Depth: number("depth"),
		PaletteFormat: text("paletteFormat"), PaletteCount: number("paletteCount"), PaletteEntries: number("paletteEntries"),
		BitsPerPixel: max(number("bitDepth"), number("bitCount")), Swizzle: text("swizzle"), FourCC: text("fourCC")}
	t.SRGB, _ = fields["sRGB"].(bool)
	t.HasMipmaps, _ = fields["hasMipmaps"].(bool)
	if _, ok := fields["flags"]; ok {
		t.NativeFlags = map[string]uint32{"flags": number("flags")}
	}
	switch m.Format {
	case "gtx", "bflim", "xtx":
		t.Platform, t.ByteOrder = "Wii U", text("byteOrder")
		if m.Format == "xtx" {
			t.Platform = "Nintendo Switch"
		}
		t.NativeFlags = map[string]uint32{}
		for _, k := range []string{"formatID", "textureIndex", "version", "alignment", "tileMode", "bankSwizzle", "pitch", "blockHeightLog2"} {
			if fields[k] != nil {
				t.NativeFlags[k] = number(k)
			}
		}
	case "bclim", "ctpk":
		t.Name, t.Platform, t.ByteOrder = text("textureName"), "Nintendo 3DS", "little"
		t.NativeFlags = map[string]uint32{}
		for _, k := range []string{"version", "formatID", "textureIndex", "textureType", "timestamp", "alignment", "orientation"} {
			if fields[k] != nil {
				t.NativeFlags[k] = number(k)
			}
		}
		if t.TextureFormat == "ETC1A4" {
			textureinfo.Block(t, "ETC1A4", 4, 4, 16)
		}
	case "gxt":
		t.NativeFlags = map[string]uint32{}
		for _, k := range []string{"version", "textureIndex", "textureType", "formatID", "flags", "paletteIndex"} {
			if fields[k] != nil {
				t.NativeFlags[k] = number(k)
			}
		}
		textureinfo.GXT(t, gxt.PixelFormat(number("formatID")))
	case "gnf":
		t.Platform, t.ByteOrder = "PlayStation 4", "little"
		t.NativeFlags = map[string]uint32{}
		for _, k := range []string{"formatID", "numberFormat", "tileMode", "textureType", "pitch", "alignment", "version", "textureIndex"} {
			t.NativeFlags[k] = number(k)
		}
	case "bntx":
		t.Name, t.Platform, t.ByteOrder = text("textureName"), "Nintendo Switch", text("byteOrder")
		t.ArraySize = number("arraySize")
		t.IsArray = t.ArraySize > 1
		t.NativeFlags = map[string]uint32{}
		for _, k := range []string{"formatID", "tileMode", "layout", "textureType", "flags", "alignment", "version", "textureIndex"} {
			t.NativeFlags[k] = number(k)
		}
	case "tim":
		t.Platform = "PlayStation"
		if fields["vramX"] != nil && fields["vramY"] != nil {
			t.VRAMPosition = &metadata.TexturePosition{X: number("vramX"), Y: number("vramY")}
		}
	case "tim2":
		t.Platform = "PlayStation 2"
	case "gim":
		t.Platform = "PlayStation"
	case "xvr":
		t.Platform = "Xbox"
	case "vtf":
		t.TextureCount = max(1, number("frameCount"))
		t.SRGB = number("flags")&64 != 0
	case "gvr", "tpl", "tex0", "bti", "txtr":
		if m.Format == "txtr" {
			t.NativeFlags = map[string]uint32{"formatID": number("formatID")}
		}
		if f, err := gxtexture.ParsePixelFormat(t.TextureFormat); err == nil {
			textureinfo.GX(t, f)
		}
		if m.Format == "tex0" {
			t.Platform = "Wii"
		}
		if fields["wrapS"] != nil && fields["wrapT"] != nil && fields["minFilter"] != nil && fields["magFilter"] != nil {
			textureinfo.GXSampler(t, number("wrapS"), number("wrapT"), number("minFilter"), number("magFilter"))
		}
		if t.PaletteEntries != 0 {
			t.PaletteCount = 1
		}
	case "ktx1":
		t.GLInternalFormat, t.GLFormat = number("glInternalFormat"), number("glFormat")
		if t.GLInternalFormat != 0 {
			textureinfo.OpenGL(t)
		}
	case "ktx2":
		if fields["vkFormatValue"] != nil {
			id := number("vkFormatValue")
			t.VKFormat = &id
			if f, ok := ktxformat.Vulkan(id); ok {
				if f.Mobile != 0 {
					textureinfo.Mobile(t, f.Mobile)
				} else if f.PVFormat != 0 {
					textureinfo.Block(t, strings.SplitN(f.Name, "_", 2)[0], f.PVFormat.WordWidth(), 4, 8)
				} else if f.BC == "" {
					t.BitsPerPixel = uint32(f.Bytes) * 8
				}
				t.TextureFormat = f.Name
			}
		}
	case "dds":
		if fields["dxgiFormat"] != nil {
			id := number("dxgiFormat")
			t.DXGIFormat = &id
			t.ArraySize = number("arraySize")
			t.IsArray = t.ArraySize > 1
			family, _ := ddsfile.DXGIBlock(id)
			t.TextureFormat, t.BitsPerPixel = textureinfo.DXGIName(id, family)
		}
		if fields["alphaMode"] != nil {
			t.AlphaMode = ddsfile.AlphaMode(number("alphaMode"))
		}
		if t.TextureFormat == "" {
			t.TextureFormat = text("compression")
		}
	}
	if t.GPUCompression == "" {
		family, _, _ := strings.Cut(t.TextureFormat, "_")
		if bc, _ := ddsfile.LegacyBlock(family); bc != "" {
			family = bc
		}
		switch family {
		case "BC1", "BC2", "BC3", "BC4", "BC5", "BC6H", "BC7":
			textureinfo.BC(t, family)
		case "UASTC":
			textureinfo.Block(t, family, 4, 4, 16)
		case "ETC1S":
			t.GPUCompression = family
		case "ASTC", "ETC1", "ETC2", "EAC":
			for f := texturemobile.ETC1; f <= texturemobile.ASTC12x12; f++ {
				if f.String() == t.TextureFormat {
					textureinfo.Mobile(t, f)
					break
				}
			}
		}
	}
	if t.FaceCount >= 6 {
		t.Type = "cubemap"
	} else if t.Depth > 1 {
		t.Type = "3D"
	}
	w, h := number("baseWidth"), number("baseHeight")
	if number("mipmapLevel") == 0 && number("mipLevel") == 0 {
		w, h = number("width"), number("height")
	}
	if w != 0 && h != 0 && m.Format != "blp" && t.MipmapCount > 0 && t.MipmapCount <= uint32(bits.Len32(max(w, h, t.Depth))) {
		t.MipmapLevels = textureinfo.Levels(w, h, t.Depth, t.MipmapCount)
	}
	textureinfo.Storage(t)
	m.Texture = t
}
