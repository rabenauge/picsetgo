package textureinfo

import "fmt"

func DXGIName(id uint32, bc string) (string, uint32) {
	if bc != "" {
		suffix := [3]string{"TYPELESS", "UNORM", "UNORM_SRGB"}
		switch bc {
		case "BC4", "BC5":
			suffix[2] = "SNORM"
		case "BC6H":
			suffix[1], suffix[2] = "UF16", "SF16"
		}
		return bc + "_" + suffix[(id-70)%3], 0
	}
	if f, ok := dxgiFormats[id]; ok {
		return f.name, f.bits
	}
	return fmt.Sprintf("DXGI_FORMAT_%d", id), 0
}

var dxgiFormats = map[uint32]struct {
	name string
	bits uint32
}{
	0: {"UNKNOWN", 0}, 2: {"R32G32B32A32_FLOAT", 128}, 6: {"R32G32B32_FLOAT", 96}, 10: {"R16G16B16A16_FLOAT", 64}, 11: {"R16G16B16A16_UNORM", 64},
	16: {"R32G32_FLOAT", 64}, 24: {"R10G10B10A2_UNORM", 32}, 26: {"R11G11B10_FLOAT", 32},
	27: {"R8G8B8A8_TYPELESS", 32}, 28: {"R8G8B8A8_UNORM", 32}, 29: {"R8G8B8A8_UNORM_SRGB", 32}, 34: {"R16G16_FLOAT", 32}, 35: {"R16G16_UNORM", 32},
	41: {"R32_FLOAT", 32}, 49: {"R8G8_UNORM", 16}, 54: {"R16_FLOAT", 16}, 56: {"R16_UNORM", 16}, 61: {"R8_UNORM", 8}, 65: {"A8_UNORM", 8},
	85: {"B5G6R5_UNORM", 16}, 86: {"B5G5R5A1_UNORM", 16}, 87: {"B8G8R8A8_UNORM", 32}, 88: {"B8G8R8X8_UNORM", 32},
	91: {"B8G8R8A8_UNORM_SRGB", 32}, 93: {"B8G8R8X8_UNORM_SRGB", 32}, 115: {"B4G4R4A4_UNORM", 16},
}
