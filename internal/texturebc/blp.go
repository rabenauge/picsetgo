package texturebc

// BLPEncoding interprets the BLP2 preferred block encoding and alpha depth.
func BLPEncoding(preferred, depth byte) string {
	switch preferred {
	case 0:
		return "DXT1"
	case 1:
		return "DXT3"
	case 7:
		return "DXT5"
	case 11:
		return "BC5"
	case 8: // Unspecified preferred pixel format.
		switch depth {
		case 0, 1:
			return "DXT1"
		case 4:
			return "DXT3"
		case 8:
			return "DXT5"
		}
	}
	return ""
}
