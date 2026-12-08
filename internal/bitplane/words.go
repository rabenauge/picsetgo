package bitplane

import "encoding/binary"

// DecodeInterleaved decodes screen memory where each group of 16 pixels
// contains one big-endian word per plane.
func DecodeInterleaved(dst, src []byte, planes int) {
	for offset := 0; len(dst) > 0; offset += planes * 2 {
		left, right := Expand(src[offset]), Expand(src[offset+1])
		for plane := 1; plane < planes; plane++ {
			p := offset + plane*2
			left |= Expand(src[p]) << plane
			right |= Expand(src[p+1]) << plane
		}
		binary.LittleEndian.PutUint64(dst[:8], left)
		binary.LittleEndian.PutUint64(dst[8:16], right)
		dst = dst[16:]
	}
}

// DecodePlaneRows decodes the layout used by compressed DEGAS, where each
// row stores all words of one plane before the next plane starts.
func DecodePlaneRows(dst, src []byte, width, planes int) {
	planeBytes := width / 8
	rowBytes := planeBytes * planes
	for len(dst) > 0 {
		DecodeRow(dst[:width], src[:rowBytes], planeBytes, planes)
		dst, src = dst[width:], src[rowBytes:]
	}
}

// DecodeRow combines one to eight consecutive bitplane rows into palette indices.
// rowBytes includes any per-plane padding; dst contains only the visible pixels.
func DecodeRow(dst, row []byte, rowBytes, planes int) {
	for column := 0; len(dst) > 0; column++ {
		// Each byte lane accumulates the palette index of one pixel.
		var indices uint64
		for plane := range planes {
			indices |= Expand(row[plane*rowBytes+column]) << uint(plane)
		}
		if len(dst) < 8 {
			var last [8]byte
			binary.LittleEndian.PutUint64(last[:], indices)
			copy(dst, last[:])
			break
		}
		binary.LittleEndian.PutUint64(dst, indices)
		dst = dst[8:]
	}
}
