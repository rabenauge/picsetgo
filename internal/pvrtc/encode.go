package pvrtc

import "encoding/binary"

type rgba = [4]byte

func colorDistance(a, b rgba) int {
	sum := 0
	for i := range a {
		d := int(a[i]) - int(b[i])
		sum += d * d
	}
	return sum
}

func farthest(pixels []rgba, from rgba) rgba {
	best, distance := pixels[0], -1
	for _, p := range pixels {
		if d := colorDistance(p, from); d > distance {
			best, distance = p, d
		}
	}
	return best
}

// Fit two cluster means for 2bpp's one-bit modulation. Keep the end of
// the range for 4bpp, which also has two intermediate palette entries.
func fitPair(pixels []rgba) (rgba, rgba) {
	a := farthest(pixels, pixels[0])
	b := farthest(pixels, a)
	if len(pixels) == 32 {
		for range 3 {
			var sum [2][4]int
			var count [2]int
			for _, p := range pixels {
				k := 0
				if colorDistance(p, b) < colorDistance(p, a) {
					k = 1
				}
				count[k]++
				for i, v := range p {
					sum[k][i] += int(v)
				}
			}
			if count[0] == 0 || count[1] == 0 {
				break
			}
			for i := range a {
				a[i] = byte((sum[0][i] + count[0]/2) / count[0])
				b[i] = byte((sum[1][i] + count[1]/2) / count[1])
			}
		}
	}
	// In translucent mode only A can encode zero alpha, and only B can encode full alpha.
	if a[3] > b[3] {
		return b, a
	}
	return a, b
}

func quantize(v byte, limit uint16) uint16 { return (uint16(v)*limit + 127) / 255 }

func packV2Endpoints(a, b rgba, opaque bool) (uint16, uint16) {
	if opaque {
		return 0x8000 | quantize(a[0], 31)<<10 | quantize(a[1], 31)<<5 | quantize(a[2], 15)<<1,
			0x8000 | quantize(b[0], 31)<<10 | quantize(b[1], 31)<<5 | quantize(b[2], 31)
	}
	// A's three alpha bits expand to multiples of 34; B's expand to 17+34*n.
	alphaA := min(7, (uint16(a[3])+17)/34)
	alphaB := uint16(b[3]) / 34
	return 0x8000 | alphaA<<12 | quantize(a[0], 15)<<8 | quantize(a[1], 15)<<4 | quantize(a[2], 7)<<1,
		alphaB<<12 | quantize(b[0], 15)<<8 | quantize(b[1], 15)<<4 | quantize(b[2], 15)
}

// EncodeV2Word encodes a row-major 4x4 or 8x4 block. All words use hard
// transitions and direct modulation, so their endpoints fit independently.
func EncodeV2Word(pixels []rgba) [8]byte {
	a, b := fitPair(pixels)
	opaque := true
	for _, p := range pixels {
		if p[3] != 255 {
			opaque = false
			break
		}
	}
	ca, cb := packV2Endpoints(a, b, opaque)
	var out [8]byte
	binary.LittleEndian.PutUint16(out[4:], ca)
	binary.LittleEndian.PutUint16(out[6:], cb)
	word := unpackV2(out[:])
	a, b = expandEndpoint(word.colors[0]), expandEndpoint(word.colors[1])
	palette := [4]rgba{a, b}
	n, step := 2, 1
	if len(pixels) == 16 {
		n, step = 4, 2
		palette[3] = b
		for i := 1; i <= 2; i++ {
			weight := pvWeights[i]
			for c := range a {
				palette[i][c] = byte((int(a[c])*(8-weight) + int(b[c])*weight) / 8)
			}
		}
	}
	var modulation uint32
	for i, p := range pixels {
		best, distance := 0, colorDistance(p, palette[0])
		for j := 1; j < n; j++ {
			if d := colorDistance(p, palette[j]); d < distance {
				best, distance = j, d
			}
		}
		modulation |= uint32(best) << (step * i)
	}
	binary.LittleEndian.PutUint32(out[:], modulation)
	return out
}
