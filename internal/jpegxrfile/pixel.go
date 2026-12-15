package jpegxrfile

// T.832 Table 23 OUTPUT_BITDEPTH codes.
const (
	Depth1White = 0
	Depth8      = 1
	Depth16     = 2
	Depth16F    = 4
	Depth32F    = 7
)

// PixelLayout is shared by the decoder and metadata inspector.
type PixelLayout struct {
	Name                             string
	Depth                            int
	Gray, CMYK, Alpha, Premultiplied bool
}

func (p PixelLayout) ColorModel() string {
	switch {
	case p.Gray:
		return "Gray"
	case p.CMYK:
		return "CMYK"
	case p.Name != "":
		return "RGB"
	default:
		return ""
	}
}

func LookupPixelFormat(guid [16]byte) (PixelLayout, bool) {
	// T.832 Table A.6 uses the WIC GUID byte order as stored in the file.
	const wicPrefix = "\x24\xc3\xdd\x6f\x03\x4e\xfe\x4b\xb1\x85\x3d\x77\x76\x8d\xc9"
	if string(guid[:15]) == wicPrefix {
		switch guid[15] {
		case 0x05:
			return PixelLayout{Name: "BlackWhite", Depth: Depth1White, Gray: true}, true
		case 0x08:
			return PixelLayout{Name: "8bppGray", Depth: Depth8, Gray: true}, true
		case 0x0b:
			return PixelLayout{Name: "16bppGray", Depth: Depth16, Gray: true}, true
		case 0x0c:
			return PixelLayout{Name: "24bppBGR", Depth: Depth8}, true
		case 0x0d:
			return PixelLayout{Name: "24bppRGB", Depth: Depth8}, true
		case 0x0e:
			return PixelLayout{Name: "32bppBGR", Depth: Depth8}, true
		case 0x0f:
			return PixelLayout{Name: "32bppBGRA", Depth: Depth8, Alpha: true}, true
		case 0x10:
			return PixelLayout{Name: "32bppPBGRA", Depth: Depth8, Alpha: true, Premultiplied: true}, true
		case 0x11:
			return PixelLayout{Name: "32bppGrayFloat", Depth: Depth32F, Gray: true}, true
		case 0x15:
			return PixelLayout{Name: "48bppRGB", Depth: Depth16}, true
		case 0x16:
			return PixelLayout{Name: "64bppRGBA", Depth: Depth16, Alpha: true}, true
		case 0x17:
			return PixelLayout{Name: "64bppPRGBA", Depth: Depth16, Alpha: true, Premultiplied: true}, true
		case 0x19:
			return PixelLayout{Name: "128bppRGBAFloat", Depth: Depth32F, Alpha: true}, true
		case 0x1a:
			return PixelLayout{Name: "128bppPRGBAFloat", Depth: Depth32F, Alpha: true, Premultiplied: true}, true
		case 0x1b:
			return PixelLayout{Name: "128bppRGBFloat", Depth: Depth32F}, true
		case 0x1c:
			return PixelLayout{Name: "32bppCMYK", Depth: Depth8, CMYK: true}, true
		case 0x3a:
			return PixelLayout{Name: "64bppRGBAHalf", Depth: Depth16F, Alpha: true}, true
		case 0x3b:
			return PixelLayout{Name: "48bppRGBHalf", Depth: Depth16F}, true
		case 0x3e:
			return PixelLayout{Name: "16bppGrayHalf", Depth: Depth16F, Gray: true}, true
		case 0x42:
			return PixelLayout{Name: "64bppRGBHalf", Depth: Depth16F}, true
		}
	}
	// The Windows Imaging Component also defines these non-sequential GUIDs.
	switch string(guid[:]) {
	case "\x95\x6b\x8c\xd9\xfe\x3e\xd6\x47\xbb\x25\xeb\x17\x48\xab\x0c\xf1":
		return PixelLayout{Name: "32bppRGB", Depth: Depth8}, true
	case "\x2d\xad\xc7\xf5\x8d\x6a\xdd\x43\xa7\xa8\xa2\x99\x35\x26\x1a\xe9":
		return PixelLayout{Name: "32bppRGBA", Depth: Depth8, Alpha: true}, true
	case "\x50\xa6\xc4\x3c\x27\xa5\x37\x4d\xa9\x16\x31\x42\xc7\xeb\xed\xba":
		return PixelLayout{Name: "32bppPRGBA", Depth: Depth8, Alpha: true, Premultiplied: true}, true
	case "\x8f\xd7\xfe\xe3\xdb\xe8\xcf\x4a\x84\xc1\xe9\x7f\x61\x36\xb3\x27":
		return PixelLayout{Name: "96bppRGBFloat", Depth: Depth32F}, true
	default:
		return PixelLayout{}, false
	}
}
