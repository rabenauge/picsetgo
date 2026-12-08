// Adapted into Go from the Basis Universal transcoder, copyright 2019–2026
// Binomial LLC, under Apache-2.0. See LICENSE and NOTICE.
package basiscodec

import (
	"fmt"
	"image"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/texturemobile/astcblock"
)

// DecodeUASTC decodes one image of raw 4x4 UASTC LDR blocks to straight RGBA.
func DecodeUASTC(w, h int, blocks []byte) (*image.NRGBA, error) {
	if err := imagelimit.Dimensions(w, h); err != nil {
		return nil, err
	}
	need := ((w + 3) / 4) * ((h + 3) / 4) * 16
	if len(blocks) != need {
		return nil, fmt.Errorf("UASTC payload has %d bytes, want %d", len(blocks), need)
	}

	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y += 4 {
		for x := 0; x < w; x += 4 {
			if err := WriteUASTCBlock(img, x, y, blocks[:16]); err != nil {
				return nil, err
			}
			blocks = blocks[16:]
		}
	}
	return img, nil
}

// WriteUASTCBlock decodes a 16-byte block at pixel (x,y), cropping at the
// destination's right and bottom edges. The pixel origin must be inside img.
func WriteUASTCBlock(img *image.NRGBA, x, y int, block []byte) error {
	if !image.Pt(x, y).In(img.Rect) {
		return fmt.Errorf("UASTC block at pixel (%d,%d) outside image %v", x, y, img.Rect)
	}
	bx, by := (x-img.Rect.Min.X)/4, (y-img.Rect.Min.Y)/4
	if len(block) != 16 {
		return fmt.Errorf("UASTC block (%d,%d): got %d bytes, want 16", bx, by, len(block))
	}
	var pixels [64]byte
	if err := decodeUASTCBlock(block, &pixels); err != nil {
		return fmt.Errorf("UASTC block (%d,%d): %w", bx, by, err)
	}
	rowBytes := 4 * min(4, img.Rect.Max.X-x)
	for dy := range min(4, img.Rect.Max.Y-y) {
		copy(img.Pix[img.PixOffset(x, y+dy):], pixels[dy*16:dy*16+rowBytes])
	}
	return nil
}

type uastcMode struct {
	code, codeBits, hintBits                       int
	subsets, planes, components                    int
	weightBits, endpointRange, endpointBits, radix int
}

var uastcModes = [...]uastcMode{
	// code, bits, hints, subsets, planes, components, weight bits, endpoint range, endpoint bits, radix
	{0x01, 4, 15, 1, 1, 3, 4, 19, 6, 3}, // 0
	{0x35, 6, 15, 1, 1, 3, 2, 20, 8, 0}, // 1
	{0x1d, 5, 15, 2, 1, 3, 3, 8, 4, 0},  // 2
	{0x03, 5, 15, 3, 1, 3, 2, 7, 2, 3},  // 3
	{0x13, 5, 15, 2, 1, 3, 2, 12, 3, 5}, // 4
	{0x0b, 5, 15, 1, 1, 3, 3, 20, 8, 0}, // 5
	{0x1b, 5, 15, 1, 2, 3, 2, 18, 5, 5}, // 6
	{0x07, 5, 15, 2, 1, 3, 2, 12, 3, 5}, // 7
	{0x17, 5, 0, 0, 0, 4, 0, 0, 1, 0},   // 8
	{0x0f, 5, 23, 2, 1, 4, 2, 8, 4, 0},  // 9
	{0x02, 3, 17, 1, 1, 4, 4, 13, 4, 3}, // 10
	{0x00, 2, 17, 1, 2, 4, 2, 13, 4, 3}, // 11
	{0x06, 3, 17, 1, 1, 4, 3, 19, 6, 3}, // 12
	{0x1f, 5, 23, 1, 2, 4, 1, 20, 8, 0}, // 13
	{0x0d, 5, 23, 1, 1, 4, 2, 20, 8, 0}, // 14
	{0x05, 7, 23, 1, 1, 2, 4, 20, 8, 0}, // 15
	{0x15, 6, 23, 2, 1, 2, 2, 20, 8, 0}, // 16
	{0x25, 6, 23, 1, 2, 2, 2, 20, 8, 0}, // 17
	{0x09, 4, 15, 1, 1, 3, 5, 11, 5, 0}, // 18
}

// UASTC stores an index into a fixed set of ASTC partition patterns. Each
// uint32 below packs the sixteen subset indices in raster order, two bits each.
var uastcPartitions2 = [...]uint32{
	0x50505050, 0x40404040, 0x01010101, 0x54505040, 0x05151555, 0x55545450,
	0x00010515, 0x01051555, 0x50400000, 0x00000105, 0x55544000, 0x01155555,
	0x00000115, 0x00005555, 0x55555500, 0x00555555, 0x55551501, 0x40545555,
	0x00405054, 0x00004050, 0x15050100, 0x50545555, 0x15050501, 0x00404050,
	0x50545455, 0x14141414, 0x55000055, 0x11111111, 0x00550055, 0x05145041,
}

var uastcPartitions3 = [...]uint32{
	0xa5a50000, 0xaa005555, 0xaa000055, 0x0000aa55, 0x25252525, 0x94949494,
	0x58585858, 0x56560202, 0x92929292, 0x55aa0055, 0xa05050a0,
}

// Mode 7 has its own set of two-subset patterns.
var uastcMode7Partitions = [...]uint32{
	0x00005500, 0x10101010, 0x00010505, 0x50504000, 0x55005555, 0x04040404,
	0x55555040, 0x50505054, 0x05500005, 0x00005454, 0x15150000, 0x05000005,
	0x00005054, 0x55554000, 0x14555555, 0x01050505, 0x01015555, 0x01051450,
	0x00005455,
}

// A seven-bit prefix uniquely identifies the mode. Unassigned entries select
// the reserved extension code.
var uastcPrefix = func() [128]int8 {
	var lookup [128]int8
	for i := range lookup {
		lookup[i] = -1
	}
	for i, mode := range uastcModes {
		for prefix := mode.code; prefix < len(lookup); prefix += 1 << mode.codeBits {
			lookup[prefix] = int8(i)
		}
	}
	return lookup
}()

type uastcBits struct {
	data [17]byte // The extra zero byte pads the final two-byte read.
	pos  int
}

// All fields are at most eight bits and their offsets follow the mode layout.
func (b *uastcBits) read(n int) int {
	i := b.pos / 8
	word := int(b.data[i]) | int(b.data[i+1])<<8
	v := word >> (b.pos % 8) & ((1 << n) - 1)
	b.pos += n
	return v
}

func decodeUASTCBlock(src []byte, dst *[64]byte) error {
	index := int(uastcPrefix[src[0]&127])
	if index < 0 {
		return fmt.Errorf("reserved mode")
	}
	mode := uastcModes[index]
	var b uastcBits
	copy(b.data[:], src)
	b.pos = mode.codeBits + mode.hintBits
	if index == 8 {
		for c := range 4 {
			dst[c] = byte(b.read(8))
		}
		for i := 1; i < 16; i++ {
			copy(dst[4*i:], dst[:4])
		}
		return nil
	}

	var partition uint32
	if mode.subsets > 1 {
		patterns := uastcPartitions2[:]
		patternBits := 5
		if mode.subsets == 3 {
			patterns = uastcPartitions3[:]
			patternBits = 4
		} else if index == 7 {
			patterns = uastcMode7Partitions[:]
		}
		pattern := b.read(patternBits)
		if pattern >= len(patterns) {
			return fmt.Errorf("invalid partition %d in mode %d", pattern, index)
		}
		partition = patterns[pattern]
	}

	dualChannel := -1
	if mode.planes == 2 {
		dualChannel = 3 // Mode 17 always uses the second plane for alpha.
		if index != 17 {
			dualChannel = b.read(2)
		}
	}

	endpoints := readUASTCEndpoints(&b, mode)
	weights := uastcWeights[mode.weightBits]
	var seen [3]bool
	for i := range 16 {
		subset := partition & 3
		partition >>= 2
		n := mode.weightBits
		if !seen[subset] { // The first weight of each subset omits its high bit.
			n--
			seen[subset] = true
		}
		first := weights[b.read(n)]
		second := first
		if mode.planes == 2 {
			second = weights[b.read(n)]
		}
		for c, ep := range endpoints[subset] {
			w := first
			if c == dualChannel {
				w = second
			}
			// Basis RGBA32 uses ASTC linear interpolation on replicated 16-bit endpoints.
			dst[i*4+c] = byte((257*(int(ep[0])*(64-w)+int(ep[1])*w) + 32) >> 14)
		}
	}
	return nil
}

var uastcWeights = [...][]int{
	nil,
	{0, 64},
	{0, 21, 43, 64},
	{0, 9, 18, 27, 37, 46, 55, 64},
	{0, 4, 8, 12, 17, 21, 25, 29, 35, 39, 43, 47, 52, 56, 60, 64},
	{0, 2, 4, 6, 8, 10, 12, 14, 16, 18, 20, 22, 24, 26, 28, 30, 34, 36, 38, 40, 42, 44, 46, 48, 50, 52, 54, 56, 58, 60, 62, 64},
}

func readUASTCEndpoints(b *uastcBits, mode uastcMode) (endpoints [3][4][2]byte) {
	count := 2 * mode.components * mode.subsets
	var digits [24]int
	if mode.radix != 0 {
		// The high digits precede the low bits. Each group holds five trits
		// in eight bits or three quints in seven bits, with a shorter final group.
		widths := []int{0, 2, 4, 5, 7, 8}
		if mode.radix == 5 {
			widths = []int{0, 3, 5, 7}
		}
		for i := 0; i < count; {
			group := min(len(widths)-1, count-i)
			packed := b.read(widths[group])
			for j := range group {
				digits[i+j] = packed % mode.radix
				packed /= mode.radix
			}
			i += group
		}
	}
	i := 0
	for s := range mode.subsets {
		for c := range mode.components {
			for side := range 2 {
				value := b.read(mode.endpointBits) | digits[i]<<mode.endpointBits
				endpoints[s][c][side] = astcblock.UnquantizeEndpoint(mode.endpointRange, byte(value))
				i++
			}
		}
		switch mode.components {
		case 2: // Luminance-alpha.
			endpoints[s][3] = endpoints[s][1]
			endpoints[s][1] = endpoints[s][0]
			endpoints[s][2] = endpoints[s][0]
		case 3:
			endpoints[s][3] = [2]byte{255, 255}
		}
	}
	return endpoints
}
