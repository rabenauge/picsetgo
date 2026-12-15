// Package vtfformat describes Valve PC ImageFormat codes without decoding pixels.
package vtfformat

var Formats = [...]struct {
	Name string
	Unit int // bytes per pixel or 4x4 block
	BC   string
}{
	0: {"RGBA8888", 4, ""}, 1: {"ABGR8888", 4, ""},
	2: {"RGB888", 3, ""}, 3: {"BGR888", 3, ""},
	4: {"RGB565", 2, ""}, 5: {"I8", 1, ""}, 6: {"IA88", 2, ""}, 8: {"A8", 1, ""},
	9: {"RGB888_BLUESCREEN", 3, ""}, 10: {"BGR888_BLUESCREEN", 3, ""},
	11: {"ARGB8888", 4, ""}, 12: {"BGRA8888", 4, ""},
	13: {"DXT1", 8, "DXT1"}, 14: {"DXT3", 16, "DXT3"}, 15: {"DXT5", 16, "DXT5"},
	16: {"BGRX8888", 4, ""}, 17: {"BGR565", 2, ""},
	18: {"BGRX5551", 2, ""}, 19: {"BGRA4444", 2, ""},
	20: {"DXT1_ONEBITALPHA", 8, "DXT1"}, 21: {"BGRA5551", 2, ""},
	34: {"ATI2N", 16, "BC5_UNORM"}, 35: {"ATI1N", 8, "BC4_UNORM"},
	37: {"ATI2N", 16, "BC5_UNORM"}, 38: {"ATI1N", 8, "BC4_UNORM"},
	66: {"BC6H_UF16", 16, "BC6H_UF16"}, 67: {"BC7", 16, "BC7"},
	69: {"R8", 1, ""}, 70: {"BC7", 16, "BC7"},
	71: {"BC6H_SF16", 16, "BC6H_SF16"}, 72: {"BC6H_UF16", 16, "BC6H_UF16"},
	73: {"BC5", 16, "BC5_UNORM"}, 74: {"BC4", 8, "BC4_UNORM"},
}
