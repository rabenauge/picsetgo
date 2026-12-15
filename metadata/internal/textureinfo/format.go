package textureinfo

import (
	"fmt"
	"strings"

	"github.com/rabenauge/picsetgo/internal/texturemobile"
	"github.com/rabenauge/picsetgo/metadata"
)

// Storage derives the nominal rate without rounding fractional block sizes.
func Storage(t *metadata.TextureMetadata) {
	t.HasMipmaps = t.HasMipmaps || t.MipmapCount > 1
	if t.BytesPerBlock == 0 {
		return
	}
	t.BitsPerBlock = uint32(t.BytesPerBlock) * 8
	n := uint64(t.BlockWidth) * uint64(t.BlockHeight) * uint64(max(1, t.BlockDepth))
	if n == 0 || t.BitsPerPixel != 0 {
		return
	}
	if uint64(t.BitsPerBlock)%n == 0 {
		t.BitsPerPixel = uint32(uint64(t.BitsPerBlock) / n)
	} else {
		t.BitsPerPixelExact = float64(t.BitsPerBlock) / float64(n)
	}
}

func Block(t *metadata.TextureMetadata, family string, w, h, n int) {
	t.GPUCompression = family
	t.BlockWidth, t.BlockHeight, t.BlockDepth, t.BytesPerBlock = uint16(w), uint16(h), 1, uint16(n)
}

func BC(t *metadata.TextureMetadata, family string) {
	n := 16
	if family == "BC1" || family == "BC4" {
		n = 8
	}
	Block(t, family, 4, 4, n)
}

func Mobile(t *metadata.TextureMetadata, f texturemobile.Format) {
	t.TextureFormat = f.String()
	family, _, _ := strings.Cut(t.TextureFormat, "_")
	w, h, n := f.BlockSize()
	Block(t, family, w, h, n)
}

func PVRTC(t *metadata.TextureMetadata, version, rate int) {
	family := fmt.Sprintf("PVRTC%d", version)
	t.TextureFormat = fmt.Sprintf("%s_%dBPP", family, rate)
	Block(t, family, 16/rate, 4, 8)
}
