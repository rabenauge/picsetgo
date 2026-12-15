// Package ktxformat shares GL and Vulkan format definitions between the
// pixel codecs and the standalone header inspectors.
package ktxformat

import (
	"github.com/rabenauge/picsetgo/internal/pvrtc"
	"github.com/rabenauge/picsetgo/internal/texturemobile"
)

type Format struct {
	Name, BC       string
	Base, TypeSize uint32
	Bytes          int
	SRGB, BGR      bool
	PVFormat       pvrtc.Format
	Mobile         texturemobile.Format
}

// Internal format determines the stored channels and transfer function.
// Uncompressed BGR and BGRA inputs use the RGB and RGBA internal formats.
var internalFormats = map[uint32]Format{
	0x1903: {Name: "RED", Base: 0x1903, Bytes: 1},
	0x8229: {Name: "R8", Base: 0x1903, Bytes: 1},
	0x8227: {Name: "RG", Base: 0x8227, Bytes: 2},
	0x822b: {Name: "RG8", Base: 0x8227, Bytes: 2},
	0x1906: {Name: "ALPHA", Base: 0x1906, Bytes: 1},
	0x803c: {Name: "ALPHA8", Base: 0x1906, Bytes: 1},
	0x1909: {Name: "LUMINANCE", Base: 0x1909, Bytes: 1},
	0x8040: {Name: "LUMINANCE8", Base: 0x1909, Bytes: 1},
	0x190a: {Name: "LUMINANCE_ALPHA", Base: 0x190a, Bytes: 2},
	0x8045: {Name: "LUMINANCE8_ALPHA8", Base: 0x190a, Bytes: 2},
	0x1907: {Name: "RGB", Base: 0x1907, Bytes: 3},
	0x8051: {Name: "RGB8", Base: 0x1907, Bytes: 3},
	0x1908: {Name: "RGBA", Base: 0x1908, Bytes: 4},
	0x8058: {Name: "RGBA8", Base: 0x1908, Bytes: 4},
	0x8c40: {Name: "SRGB", Base: 0x1907, Bytes: 3, SRGB: true},
	0x8c41: {Name: "SRGB8", Base: 0x1907, Bytes: 3, SRGB: true},
	0x8c42: {Name: "SRGB_ALPHA", Base: 0x1908, Bytes: 4, SRGB: true},
	0x8c43: {Name: "SRGB8_ALPHA8", Base: 0x1908, Bytes: 4, SRGB: true},
	0x83f0: {Base: 0x1907, Bytes: 8, BC: "DXT1"},
	0x8c4c: {Base: 0x1907, Bytes: 8, BC: "DXT1", SRGB: true},
	0x83f1: {Base: 0x1908, Bytes: 8, BC: "DXT1"},
	0x8c4d: {Base: 0x1908, Bytes: 8, BC: "DXT1", SRGB: true},
	0x83f2: {Base: 0x1908, Bytes: 16, BC: "DXT3"},
	0x8c4e: {Base: 0x1908, Bytes: 16, BC: "DXT3", SRGB: true},
	0x83f3: {Base: 0x1908, Bytes: 16, BC: "DXT5"},
	0x8c4f: {Base: 0x1908, Bytes: 16, BC: "DXT5", SRGB: true},
	0x8dbb: {Base: 0x1903, Bytes: 8, BC: "BC4_UNORM"},
	0x8dbc: {Base: 0x1903, Bytes: 8, BC: "BC4_SNORM"},
	0x8dbd: {Base: 0x8227, Bytes: 16, BC: "BC5_UNORM"},
	0x8dbe: {Base: 0x8227, Bytes: 16, BC: "BC5_SNORM"},
	0x8c70: {Base: 0x1909, Bytes: 8, BC: "BC4_UNORM"}, // LATC1
	0x8c71: {Base: 0x1909, Bytes: 8, BC: "BC4_SNORM"},
	0x8c72: {Base: 0x190a, Bytes: 16, BC: "BC5_UNORM"}, // LATC2
	0x8837: {Base: 0x190a, Bytes: 16, BC: "BC5_UNORM"}, // LUMINANCE_ALPHA_3DC_ATI
	0x8c73: {Base: 0x190a, Bytes: 16, BC: "BC5_SNORM"},
	0x87f9: {Base: 0x1907, Bytes: 8, BC: "BC4_UNORM"},  // 3DC_X_AMD
	0x87fa: {Base: 0x1907, Bytes: 16, BC: "BC5_UNORM"}, // 3DC_XY_AMD
	0x8e8c: {Base: 0x1908, Bytes: 16, BC: "BC7"},
	0x8e8d: {Base: 0x1908, Bytes: 16, BC: "BC7", SRGB: true},
	0x8e8e: {Base: 0x1907, Bytes: 16, BC: "BC6H_SF16"},
	0x8e8f: {Base: 0x1907, Bytes: 16, BC: "BC6H_UF16"},
	// ETC1, ETC2 and EAC.
	0x8d64: {Base: 0x1907, Bytes: 8, Mobile: texturemobile.ETC1},
	0x9270: {Base: 0x1903, Bytes: 8, Mobile: texturemobile.EACR},
	0x9271: {Base: 0x1903, Bytes: 8, Mobile: texturemobile.EACRSigned},
	0x9272: {Base: 0x8227, Bytes: 16, Mobile: texturemobile.EACRG},
	0x9273: {Base: 0x8227, Bytes: 16, Mobile: texturemobile.EACRGSigned},
	0x9274: {Base: 0x1907, Bytes: 8, Mobile: texturemobile.ETC2RGB},
	0x9275: {Base: 0x1907, Bytes: 8, Mobile: texturemobile.ETC2RGB, SRGB: true},
	0x9276: {Base: 0x1908, Bytes: 8, Mobile: texturemobile.ETC2A1},
	0x9277: {Base: 0x1908, Bytes: 8, Mobile: texturemobile.ETC2A1, SRGB: true},
	0x9278: {Base: 0x1908, Bytes: 16, Mobile: texturemobile.ETC2RGBA},
	0x9279: {Base: 0x1908, Bytes: 16, Mobile: texturemobile.ETC2RGBA, SRGB: true},
	// IMG_texture_compression_pvrtc and EXT_pvrtc_sRGB.
	0x8c00: {Base: 0x1907, Bytes: 8, PVFormat: pvrtc.V1_4BPP},
	0x8c01: {Base: 0x1907, Bytes: 8, PVFormat: pvrtc.V1_2BPP},
	0x8c02: {Base: 0x1908, Bytes: 8, PVFormat: pvrtc.V1_4BPP},
	0x8c03: {Base: 0x1908, Bytes: 8, PVFormat: pvrtc.V1_2BPP},
	0x8a54: {Base: 0x1907, Bytes: 8, SRGB: true, PVFormat: pvrtc.V1_2BPP},
	0x8a55: {Base: 0x1907, Bytes: 8, SRGB: true, PVFormat: pvrtc.V1_4BPP},
	0x8a56: {Base: 0x1908, Bytes: 8, SRGB: true, PVFormat: pvrtc.V1_2BPP},
	0x8a57: {Base: 0x1908, Bytes: 8, SRGB: true, PVFormat: pvrtc.V1_4BPP},
	0x9137: {Base: 0x1908, Bytes: 8, PVFormat: pvrtc.V2_2BPP},
	0x9138: {Base: 0x1908, Bytes: 8, PVFormat: pvrtc.V2_4BPP},
	0x93f0: {Base: 0x1908, Bytes: 8, SRGB: true, PVFormat: pvrtc.V2_2BPP},
	0x93f1: {Base: 0x1908, Bytes: 8, SRGB: true, PVFormat: pvrtc.V2_4BPP},
}

func init() {
	// KHR_texture_compression_astc_ldr uses one consecutive range per transfer function.
	for format := texturemobile.ASTC4x4; format <= texturemobile.ASTC12x12; format++ {
		offset := uint32(format - texturemobile.ASTC4x4)
		internalFormats[0x93b0+offset] = Format{Base: 0x1908, Bytes: 16, Mobile: format}
		internalFormats[0x93d0+offset] = Format{Base: 0x1908, Bytes: 16, Mobile: format, SRGB: true}
	}
}

func GL(id uint32) (Format, bool) { f, ok := internalFormats[id]; return f, ok }
