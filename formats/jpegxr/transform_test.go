package jpegxr

import (
	"strings"
	"testing"
)

func TestInversePlaneReference(t *testing.T) {
	// Digests of raster-order samples from jxrlib with the same dequantized
	// inputs. The four-by-four macroblock grid puts interior overlap, tile
	// edges, and image corners into the same vectors.
	tests := []struct {
		name         string
		wide, high   int
		overlap      int
		scaled, hard bool
		legacy       bool
		want         uint64
	}{
		{"gray", 4, 4, 0, false, false, false, 0x13c9ef816bd9deaf},
		{"gray-sample-overlap", 4, 4, 1, false, false, false, 0x9c34f7512d33a212},
		{"gray-both-overlaps", 4, 4, 2, false, false, false, 0x48347e5fd53289d5},
		{"gray-hard-tiles", 4, 4, 2, false, true, false, 0x24b934c6e7579a50},
		{"chroma-420", 2, 2, 0, false, false, false, 0x334332ddf64a8e8f},
		{"chroma-420-scaled", 2, 2, 0, true, false, false, 0x316bb449e1ef17d5},
		{"chroma-420-sample-overlap", 2, 2, 1, false, false, false, 0x10ff54299c9ca461},
		{"chroma-420-both-overlaps", 2, 2, 2, false, false, false, 0x92a730eaf34f236d},
		{"chroma-420-hard-tiles", 2, 2, 2, true, true, false, 0x42bbed0e93bc08fb},
		{"chroma-422", 2, 4, 0, false, false, false, 0xde4f966907941a78},
		{"chroma-422-scaled", 2, 4, 0, true, false, false, 0x2dc891815110a802},
		{"chroma-422-sample-overlap", 2, 4, 1, false, false, false, 0x4a3e06f32cad5b28},
		{"chroma-422-both-overlaps", 2, 4, 2, false, false, false, 0x9e46ab71e3ab9a30},
		{"chroma-422-hard-tiles", 2, 4, 2, true, true, false, 0x3bc08b8906b4781f},
		{"gray-legacy", 4, 4, 0, false, false, true, 0x13c9ef816bd9deaf},
		{"gray-legacy-both-overlaps", 4, 4, 2, false, false, true, 0x490c4f7aec2e2bb1},
		{"chroma-420-legacy-both-overlaps", 2, 2, 2, true, false, true, 0x94128460331940db},
		{"chroma-422-legacy-both-overlaps", 2, 4, 2, true, false, true, 0xa167f9c8008f8b4a},
		{"gray-legacy-varying-quantization", 4, 4, 2, false, false, true, 0x5d942acb1b995dc5},
		{"chroma-420-legacy-varying-quantization", 2, 2, 2, true, false, true, 0xcedfe702f0825f3d},
		{"chroma-422-legacy-varying-quantization", 2, 4, 2, true, false, true, 0xe1462cbfc13fbbae},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			const mbWidth, mbHeight = 4, 4
			stride := tt.wide * tt.high * 16
			blocks := make([]int64, mbWidth*mbHeight*stride)
			for b := range mbWidth * mbHeight {
				for k := range stride {
					blocks[b*stride+k] = int64((b*31+k*17+(k*b)%193)%299 - 149)
				}
			}
			tiles := []int{0, 2, 4}
			var legacyHP []int64
			if strings.HasSuffix(tt.name, "-varying-quantization") {
				legacyHP = make([]int64, mbWidth*mbHeight)
				for i := range legacyHP {
					legacyHP[i] = int64((23*(i%mbWidth)+47*(i/mbWidth))%29 + 10)
				}
			}
			inversePlane(blocks, mbWidth, mbHeight, tt.wide, tt.high, tt.overlap, tt.scaled, tt.wide == 2, tt.hard, tt.legacy, tiles, tiles, legacyHP)

			width, height := 4*tt.wide, 4*tt.high
			hash := uint64(0x1234567890123456)
			for y := 0; y < mbHeight*height; y++ {
				for x := 0; x < mbWidth*width; x++ {
					sample := nativeSample(blocks, mbWidth, tt.wide, tt.high, x, y)
					hash = (hash ^ uint64(sample)) * 1099511628211
				}
			}
			if hash != tt.want {
				t.Fatalf("inverse transform digest = %#016x, want %#016x", hash, tt.want)
			}
		})
	}
}
