package ktxformat

import (
	"github.com/rabenauge/picsetgo/internal/pvrtc"
	"github.com/rabenauge/picsetgo/internal/texturemobile"
)

var vulkanFormats = map[uint32]Format{
	9:          {Name: "R8_UNORM", Bytes: 1},
	15:         {Name: "R8_SRGB", Bytes: 1, SRGB: true},
	16:         {Name: "R8G8_UNORM", Bytes: 2},
	22:         {Name: "R8G8_SRGB", Bytes: 2, SRGB: true},
	23:         {Name: "R8G8B8_UNORM", Bytes: 3},
	29:         {Name: "R8G8B8_SRGB", Bytes: 3, SRGB: true},
	30:         {Name: "B8G8R8_UNORM", Bytes: 3, BGR: true},
	36:         {Name: "B8G8R8_SRGB", Bytes: 3, BGR: true, SRGB: true},
	37:         {Name: "R8G8B8A8_UNORM", Bytes: 4},
	43:         {Name: "R8G8B8A8_SRGB", Bytes: 4, SRGB: true},
	44:         {Name: "B8G8R8A8_UNORM", Bytes: 4, BGR: true},
	50:         {Name: "B8G8R8A8_SRGB", Bytes: 4, BGR: true, SRGB: true},
	51:         {Name: "A8B8G8R8_UNORM_PACK32", Bytes: 4, TypeSize: 4},
	57:         {Name: "A8B8G8R8_SRGB_PACK32", Bytes: 4, TypeSize: 4, SRGB: true},
	131:        {Name: "BC1_RGB_UNORM_BLOCK", Bytes: 8, BC: "DXT1"},
	132:        {Name: "BC1_RGB_SRGB_BLOCK", Bytes: 8, BC: "DXT1", SRGB: true},
	133:        {Name: "BC1_RGBA_UNORM_BLOCK", Bytes: 8, BC: "DXT1"},
	134:        {Name: "BC1_RGBA_SRGB_BLOCK", Bytes: 8, BC: "DXT1", SRGB: true},
	135:        {Name: "BC2_UNORM_BLOCK", Bytes: 16, BC: "DXT3"},
	136:        {Name: "BC2_SRGB_BLOCK", Bytes: 16, BC: "DXT3", SRGB: true},
	137:        {Name: "BC3_UNORM_BLOCK", Bytes: 16, BC: "DXT5"},
	138:        {Name: "BC3_SRGB_BLOCK", Bytes: 16, BC: "DXT5", SRGB: true},
	139:        {Name: "BC4_UNORM_BLOCK", Bytes: 8, BC: "BC4_UNORM"},
	140:        {Name: "BC4_SNORM_BLOCK", Bytes: 8, BC: "BC4_SNORM"},
	141:        {Name: "BC5_UNORM_BLOCK", Bytes: 16, BC: "BC5_UNORM"},
	142:        {Name: "BC5_SNORM_BLOCK", Bytes: 16, BC: "BC5_SNORM"},
	143:        {Name: "BC6H_UFLOAT_BLOCK", Bytes: 16, BC: "BC6H_UF16"},
	144:        {Name: "BC6H_SFLOAT_BLOCK", Bytes: 16, BC: "BC6H_SF16"},
	145:        {Name: "BC7_UNORM_BLOCK", Bytes: 16, BC: "BC7"},
	146:        {Name: "BC7_SRGB_BLOCK", Bytes: 16, BC: "BC7", SRGB: true},
	147:        {Name: "ETC2_R8G8B8_UNORM_BLOCK", Bytes: 8, Mobile: texturemobile.ETC2RGB},
	148:        {Name: "ETC2_R8G8B8_SRGB_BLOCK", Bytes: 8, Mobile: texturemobile.ETC2RGB, SRGB: true},
	149:        {Name: "ETC2_R8G8B8A1_UNORM_BLOCK", Bytes: 8, Mobile: texturemobile.ETC2A1},
	150:        {Name: "ETC2_R8G8B8A1_SRGB_BLOCK", Bytes: 8, Mobile: texturemobile.ETC2A1, SRGB: true},
	151:        {Name: "ETC2_R8G8B8A8_UNORM_BLOCK", Bytes: 16, Mobile: texturemobile.ETC2RGBA},
	152:        {Name: "ETC2_R8G8B8A8_SRGB_BLOCK", Bytes: 16, Mobile: texturemobile.ETC2RGBA, SRGB: true},
	153:        {Name: "EAC_R11_UNORM_BLOCK", Bytes: 8, Mobile: texturemobile.EACR},
	154:        {Name: "EAC_R11_SNORM_BLOCK", Bytes: 8, Mobile: texturemobile.EACRSigned},
	155:        {Name: "EAC_R11G11_UNORM_BLOCK", Bytes: 16, Mobile: texturemobile.EACRG},
	156:        {Name: "EAC_R11G11_SNORM_BLOCK", Bytes: 16, Mobile: texturemobile.EACRGSigned},
	1000054000: {Name: "PVRTC1_2BPP_UNORM_BLOCK_IMG", Bytes: 8, PVFormat: pvrtc.V1_2BPP},
	1000054001: {Name: "PVRTC1_4BPP_UNORM_BLOCK_IMG", Bytes: 8, PVFormat: pvrtc.V1_4BPP},
	1000054002: {Name: "PVRTC2_2BPP_UNORM_BLOCK_IMG", Bytes: 8, PVFormat: pvrtc.V2_2BPP},
	1000054003: {Name: "PVRTC2_4BPP_UNORM_BLOCK_IMG", Bytes: 8, PVFormat: pvrtc.V2_4BPP},
	1000054004: {Name: "PVRTC1_2BPP_SRGB_BLOCK_IMG", Bytes: 8, SRGB: true, PVFormat: pvrtc.V1_2BPP},
	1000054005: {Name: "PVRTC1_4BPP_SRGB_BLOCK_IMG", Bytes: 8, SRGB: true, PVFormat: pvrtc.V1_4BPP},
	1000054006: {Name: "PVRTC2_2BPP_SRGB_BLOCK_IMG", Bytes: 8, SRGB: true, PVFormat: pvrtc.V2_2BPP},
	1000054007: {Name: "PVRTC2_4BPP_SRGB_BLOCK_IMG", Bytes: 8, SRGB: true, PVFormat: pvrtc.V2_4BPP},
}

func init() {
	// Vulkan assigns consecutive UNORM/SRGB pairs to the LDR ASTC footprints.
	for format := texturemobile.ASTC4x4; format <= texturemobile.ASTC12x12; format++ {
		id := 157 + 2*uint32(format-texturemobile.ASTC4x4)
		_, _, size := format.BlockSize()
		prefix := format.String() + "_"
		vulkanFormats[id] = Format{Name: prefix + "UNORM_BLOCK", Bytes: size, Mobile: format}
		vulkanFormats[id+1] = Format{Name: prefix + "SRGB_BLOCK", Bytes: size, Mobile: format, SRGB: true}
	}
}

func Vulkan(id uint32) (Format, bool) { f, ok := vulkanFormats[id]; return f, ok }
