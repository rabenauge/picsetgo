package ddsfile

// DXGIBlock describes the standard BC family and its 4x4 block size.
func DXGIBlock(format uint32) (string, uint16) {
	switch format {
	case 70, 71, 72:
		return "BC1", 8
	case 73, 74, 75:
		return "BC2", 16
	case 76, 77, 78:
		return "BC3", 16
	case 79, 80, 81:
		return "BC4", 8
	case 82, 83, 84:
		return "BC5", 16
	case 94, 95, 96:
		return "BC6H", 16
	case 97, 98, 99:
		return "BC7", 16
	default:
		return "", 0
	}
}

// LegacyBlock describes recognized DDS block-compressed FourCC values.
func LegacyBlock(code string) (string, uint16) {
	switch code {
	case "DXT1":
		return "BC1", 8
	case "DXT2", "DXT3":
		return "BC2", 16
	case "DXT4", "DXT5":
		return "BC3", 16
	case "ATI1", "BC4U", "BC4S":
		return "BC4", 8
	case "ATI2", "BC5U", "BC5S", "A2XY":
		return "BC5", 16
	case "BC6H":
		return "BC6H", 16
	case "BC7L", "BC7\x00":
		return "BC7", 16
	default:
		if _, ok := DXT5Swizzle(code); ok {
			return "BC3", 16
		}
		return "", 0
	}
}

// Entries select logical R, G and B from the stored BC3 channels.
// Index 4 supplies zero for the missing blue channel of two-component maps.
var dxt5Channels = map[string][3]int{
	"xGBR": {3, 1, 2}, "RXGB": {3, 1, 2},
	"RxBG": {0, 3, 2}, "GRXB": {0, 3, 2},
	"RBxG": {0, 3, 1},
	"xRBG": {1, 3, 2}, "GXRB": {1, 3, 2},
	"RGxB": {0, 1, 3}, "BRGX": {0, 1, 3},
	"xGxR": {3, 1, 4}, "A2D5": {3, 1, 4},
}

func DXT5Swizzle(code string) ([3]int, bool) {
	channels, ok := dxt5Channels[code]
	return channels, ok
}

// SRGBPair returns the two typed DXGI codes for the same storage layout.
// Typeless and integer formats are deliberately not aliases for UNORM.
func SRGBPair(format uint32) (linear, srgb uint32, ok bool) {
	switch format {
	case 28, 29:
		return 28, 29, true // RGBA8
	case 71, 72:
		return 71, 72, true // BC1
	case 74, 75:
		return 74, 75, true // BC2
	case 77, 78:
		return 77, 78, true // BC3
	case 87, 91:
		return 87, 91, true // BGRA8
	case 88, 93:
		return 88, 93, true // BGRX8
	case 98, 99:
		return 98, 99, true // BC7
	}
	return 0, 0, false
}

func DXGISRGB(format uint32) bool {
	_, srgb, ok := SRGBPair(format)
	return ok && format == srgb
}

// AlphaMode reports the named alpha mode in a DX10 miscellaneous flags word.
func AlphaMode(flags uint32) string {
	switch flags & 7 {
	case 0:
		return "Unknown"
	case 1:
		return "Straight"
	case 2:
		return "Premultiplied"
	case 3:
		return "Opaque"
	case 4:
		return "Custom"
	default:
		return ""
	}
}
