package dds

import (
	"encoding/binary"
	"image"
)

// Legacy luminance uses the red mask to describe a gray value and an
// optional separate alpha mask. DDPF_ALPHA describes a standalone alpha plane.
func (h textureHeader) channelFormat(flags uint32) string {
	switch {
	case flags&ddpfAlpha != 0:
		if h.bitsPerPixel == 8 && h.masks == [4]uint32{0, 0, 0, 0xff} {
			return "A8"
		}
	case h.masks[3] == 0 && flags&ddpfAlphaPixels != 0:
		return ""
	case h.bitsPerPixel == 8:
		switch h.masks {
		case [4]uint32{0xff}:
			return "L8"
		case [4]uint32{0xff000000, 0xff000000, 0xff000000, 0}:
			// Pillow 11.1 writes L8 bytes but repeats a 32-bit mask.
			return "L8"
		case [4]uint32{0xf, 0, 0, 0xf0}:
			return "A4L4"
		}
	case h.bitsPerPixel == 16:
		switch h.masks {
		case [4]uint32{0xffff}:
			return "L16"
		case [4]uint32{0xff, 0, 0, 0xff00}:
			return "A8L8"
		case [4]uint32{0xff, 0xff, 0xff, 0xff000000}:
			// Its LA writer likewise stores consecutive luminance/alpha bytes.
			return "A8L8"
		}
	}
	return ""
}

func (h textureHeader) decodeChannels(src *surfaceData, mip mipSurface) (image.Image, error) {
	rect := image.Rect(0, 0, mip.Width, mip.Height)
	var img image.Image
	err := readTexelRows(src, mip, h.bitsPerPixel/8, func(start int, pixels []byte) {
		if img == nil {
			switch h.legacyChannel {
			case "L8":
				img = image.NewGray(rect)
			case "L16":
				img = image.NewGray16(rect)
			default:
				img = image.NewNRGBA(rect)
			}
		}
		switch out := img.(type) {
		case *image.Gray:
			copy(out.Pix[start:], pixels)
		case *image.Gray16:
			dst := out.Pix[2*start:]
			for i := 0; i < len(pixels); i += 2 {
				binary.BigEndian.PutUint16(dst[i:], binary.LittleEndian.Uint16(pixels[i:]))
			}
		case *image.NRGBA:
			dst := out.Pix[4*start:]
			for len(pixels) > 0 {
				var gray, alpha byte
				switch h.legacyChannel {
				case "A8":
					alpha = pixels[0]
				case "A4L4":
					gray, alpha = (pixels[0]&15)*17, (pixels[0]>>4)*17
				case "A8L8":
					gray, alpha = pixels[0], pixels[1]
				}
				dst[0], dst[1], dst[2], dst[3] = gray, gray, gray, alpha
				pixels = pixels[h.bitsPerPixel/8:]
				dst = dst[4:]
			}
		}
	})
	return img, err
}
