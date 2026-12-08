// Package texturemobile decodes the 2D ETC, EAC and ASTC block formats used
// in PKM, ASTC, KTX and PowerVR textures.
package texturemobile

import (
	"fmt"
	"image"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

type Format uint8

const (
	_ Format = iota
	ETC1
	ETC2RGB
	ETC2A1
	ETC2RGBA
	EACR
	EACRSigned
	EACRG
	EACRGSigned
	// ASTC footprints are ordered as in the GL, Vulkan and PVR enumerations.
	ASTC4x4
	ASTC5x4
	ASTC5x5
	ASTC6x5
	ASTC6x6
	ASTC8x5
	ASTC8x6
	ASTC8x8
	ASTC10x5
	ASTC10x6
	ASTC10x8
	ASTC10x10
	ASTC12x10
	ASTC12x12
)

var footprints = [...][2]int{
	{4, 4}, {5, 4}, {5, 5}, {6, 5}, {6, 6}, {8, 5}, {8, 6}, {8, 8}, {10, 5}, {10, 6}, {10, 8}, {10, 10}, {12, 10}, {12, 12},
}

func ASTCFootprint(w, h int) Format {
	for i, size := range footprints {
		if size == [2]int{w, h} {
			return ASTC4x4 + Format(i)
		}
	}
	return 0
}

func (f Format) String() string {
	if f >= ASTC4x4 && f <= ASTC12x12 {
		size := footprints[f-ASTC4x4]
		return fmt.Sprintf("ASTC_%dx%d", size[0], size[1])
	}
	names := [...]string{"unknown", "ETC1", "ETC2_RGB", "ETC2_RGB_A1", "ETC2_RGBA", "EAC_R11", "EAC_R11_SNORM", "EAC_RG11", "EAC_RG11_SNORM"}
	if int(f) >= len(names) {
		return "unknown"
	}
	return names[f]
}

// BlockSize returns the dimensions in texels and the number of encoded bytes.
func (f Format) BlockSize() (int, int, int) {
	switch {
	case f >= ASTC4x4 && f <= ASTC12x12:
		size := footprints[f-ASTC4x4]
		return size[0], size[1], 16
	case f == ETC2RGBA || f == EACRG || f == EACRGSigned:
		return 4, 4, 16
	case f >= ETC1 && f <= EACRGSigned:
		return 4, 4, 8
	default:
		return 0, 0, 0
	}
}

// DataSize is the payload size for a level with validated dimensions.
func (f Format) DataSize(w, h int) int {
	bw, bh, n := f.BlockSize()
	if n == 0 {
		return 0
	}
	return ((w + bw - 1) / bw) * ((h + bh - 1) / bh) * n
}

// DecodeETCBlock writes sixteen row-major pixels from one complete ETC/EAC block.
func (f Format) DecodeETCBlock(src []byte, dst *[16][4]byte) { decodeETC(f, src, dst) }

func (f Format) Decode(src []byte, w, h int, srgb bool) (*image.NRGBA, error) {
	if err := imagelimit.Dimensions(w, h); err != nil {
		return nil, err
	}
	bw, bh, n := f.BlockSize()
	if n == 0 {
		return nil, fmt.Errorf("unknown texture block format %d", f)
	}
	if need := f.DataSize(w, h); len(src) != need {
		return nil, fmt.Errorf("invalid %s payload size: got %d bytes, want %d", f, len(src), need)
	}
	if f >= ASTC4x4 {
		return decodeASTC(src, w, h, bw, bh, srgb)
	}
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	var block [16][4]byte
	for y := 0; y < h; y += 4 {
		for x := 0; x < w; x += 4 {
			decodeETC(f, src[:n], &block)
			src = src[n:]
			for dy := range min(4, h-y) {
				dst := out.Pix[(y+dy)*out.Stride+4*x:]
				for dx := range min(4, w-x) {
					copy(dst[4*dx:], block[dy*4+dx][:])
				}
			}
		}
	}
	return out, nil
}
