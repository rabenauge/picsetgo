package bntx

import "github.com/rabenauge/picsetgo/internal/texturemobile"

// Format describes one native pixel or compressed block.
type Format struct {
	Name, BC             string
	ASTC                 texturemobile.Format
	Width, Height, Bytes int
	SRGB, HDR, Signed    bool
}

func PixelFormat(id uint32) Format {
	code, typ := id>>8, byte(id)
	color := typ == 1 || typ == 6
	f := Format{Width: 4, Height: 4, Bytes: 16, SRGB: typ == 6}
	switch {
	case code >= 0x2d && code <= 0x3a && color:
		f.ASTC = texturemobile.ASTC4x4 + texturemobile.Format(code-0x2d)
		f.Name = f.ASTC.String()
		f.Width, f.Height, f.Bytes = f.ASTC.BlockSize()
	case code >= 0x1a && code <= 0x1c && color:
		f.BC = []string{"DXT1", "DXT3", "DXT5"}[code-0x1a]
		f.Name = []string{"BC1_UNORM", "BC2_UNORM", "BC3_UNORM"}[code-0x1a]
		if code == 0x1a {
			f.Bytes = 8
		}
	case (code == 0x1d || code == 0x1e) && (typ == 1 || typ == 2):
		f.Name = "BC5"
		if code == 0x1d {
			f.Name, f.Bytes = "BC4", 8
		}
		if typ == 2 {
			f.Name += "_SNORM"
		} else {
			f.Name += "_UNORM"
		}
		f.BC = f.Name
	case code == 0x1f && (typ == 10 || typ == 5 || typ == 1 || typ == 2):
		f.HDR, f.Signed = true, typ == 5 || typ == 2
		f.Name = "BC6H_UF16"
		if f.Signed {
			f.Name = "BC6H_SF16"
		}
	case code == 0x20 && color:
		f.Name, f.BC = "BC7_UNORM", "BC7"
	case id == 0x0201 || id == 0x0901 || (code == 0x0b || code == 0x0c) && color:
		f.Width, f.Height = 1, 1
		switch code {
		case 2:
			f.Name, f.Bytes = "R8_UNORM", 1
		case 9:
			f.Name, f.Bytes = "RG8_UNORM", 2
		case 11:
			f.Name, f.Bytes = "RGBA8_UNORM", 4
		case 12:
			f.Name, f.Bytes = "BGRA8_UNORM", 4
		}
	default:
		return Format{}
	}
	return f
}
