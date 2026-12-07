package tpl

import (
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"slices"

	"github.com/rabenauge/picsetgo/internal/gxtexture"
)

func encodeTexturePixels(format PixelFormat, paletteFormat PaletteFormat, levels []image.Image) ([][]byte, []byte, error) {
	blockWidth, blockHeight, blockBytes := format.layout()
	if blockBytes == 0 {
		return nil, nil, fmt.Errorf("unsupported TPL pixel format %s", format)
	}

	var palette []byte
	var indices []uint16
	var paletteWord func(color.NRGBA) uint16
	if limit := format.paletteLimit(); limit != 0 {
		var decodeWord func(uint16) color.NRGBA
		switch paletteFormat {
		case PaletteIA8:
			paletteWord, decodeWord = packGXIA8, gxtexture.DecodeIA8
		case PaletteRGB565:
			paletteWord, decodeWord = packGXRGB565, gxtexture.DecodeRGB565
		case PaletteRGB5A3:
			paletteWord, decodeWord = packGXRGB5A3, gxtexture.DecodeRGB5A3
		default:
			return nil, nil, fmt.Errorf("unsupported TPL palette format %s", paletteFormat)
		}
		palette, indices = buildGXPalette(levels, paletteWord, decodeWord, limit)
	}

	payloads := make([][]byte, len(levels))
	for i, img := range levels {
		bounds := img.Bounds()
		size, err := format.byteSize(bounds.Dx(), bounds.Dy())
		if err != nil {
			return nil, nil, err
		}
		payload := make([]byte, size)
		offset := 0
		for y := 0; y < bounds.Dy(); y += blockHeight {
			for x := 0; x < bounds.Dx(); x += blockWidth {
				tile := payload[offset : offset+blockBytes]
				origin := bounds.Min.Add(image.Pt(x, y))
				remaining := bounds.Max.Sub(origin)
				if format == CMPR {
					encodeCMPRTile(tile, img, origin, remaining)
				} else {
					encodeGXTile(tile, format, img, origin, remaining, image.Pt(blockWidth, blockHeight), paletteWord, indices)
				}
				offset += blockBytes
			}
		}
		payloads[i] = payload
	}
	return payloads, palette, nil
}

func encodeGXTile(dst []byte, format PixelFormat, img image.Image, origin, remaining, tileSize image.Point, paletteWord func(color.NRGBA) uint16, indices []uint16) {
	for y := range min(tileSize.Y, remaining.Y) {
		for x := range min(tileSize.X, remaining.X) {
			c := gxSourceColor(img, origin.X+x, origin.Y+y)
			i := y*tileSize.X + x
			switch format {
			case I4:
				putGXNibble(dst, i, uint8(gxQuantize(gxIntensity(c), 15)))
			case I8:
				dst[i] = gxIntensity(c)
			case IA4:
				dst[i] = byte(gxQuantize(c.A, 15)<<4 | gxQuantize(gxIntensity(c), 15))
			case IA8:
				binary.BigEndian.PutUint16(dst[i*2:], packGXIA8(c))
			case RGB565:
				binary.BigEndian.PutUint16(dst[i*2:], packGXRGB565(c))
			case RGB5A3:
				binary.BigEndian.PutUint16(dst[i*2:], packGXRGB5A3(c))
			case RGBA8:
				dst[i*2], dst[i*2+1] = c.A, c.R
				dst[32+i*2], dst[32+i*2+1] = c.G, c.B
			case C4:
				putGXNibble(dst, i, uint8(indices[paletteWord(c)]))
			case C8:
				dst[i] = uint8(indices[paletteWord(c)])
			case C14X2:
				binary.BigEndian.PutUint16(dst[i*2:], indices[paletteWord(c)])
			}
		}
	}
}

func gxSourceColor(img image.Image, x, y int) color.NRGBA {
	if nrgba, ok := img.(*image.NRGBA); ok {
		return nrgba.NRGBAAt(x, y)
	}
	switch c := img.At(x, y).(type) {
	case *color.NRGBA:
		return *c
	case color.NRGBA64:
		return gxRoundNRGBA64(c)
	case *color.NRGBA64:
		return gxRoundNRGBA64(*c)
	default:
		return color.NRGBAModel.Convert(c).(color.NRGBA)
	}
}

func gxRoundNRGBA64(c color.NRGBA64) color.NRGBA {
	round := func(v uint16) byte { return byte((uint32(v) + 128) / 257) }
	return color.NRGBA{R: round(c.R), G: round(c.G), B: round(c.B), A: round(c.A)}
}

func putGXNibble(dst []byte, i int, nibble uint8) {
	dst[i/2] |= nibble << (4 * (1 - i%2))
}

func gxIntensity(c color.NRGBA) byte {
	// BT.601 luma over straight RGB, independent of the stored alpha.
	return byte((299*int(c.R) + 587*int(c.G) + 114*int(c.B) + 500) / 1000)
}

func gxQuantize(c byte, maximum uint16) uint16 {
	return (uint16(c)*maximum + 127) / 255
}

func packGXIA8(c color.NRGBA) uint16 {
	return uint16(c.A)<<8 | uint16(gxIntensity(c))
}

func packGXRGB565(c color.NRGBA) uint16 {
	return gxQuantize(c.R, 31)<<11 | gxQuantize(c.G, 63)<<5 | gxQuantize(c.B, 31)
}

func packGXRGB5A3(c color.NRGBA) uint16 {
	alpha := gxQuantize(c.A, 7)
	if alpha == 7 {
		return 0x8000 | gxQuantize(c.R, 31)<<10 | gxQuantize(c.G, 31)<<5 | gxQuantize(c.B, 31)
	}
	return alpha<<12 | gxQuantize(c.R, 15)<<8 | gxQuantize(c.G, 15)<<4 | gxQuantize(c.B, 15)
}

type gxPaletteSample struct {
	count    uint64
	channels [4]byte
	word     uint16
}

func buildGXPalette(levels []image.Image, paletteWord func(color.NRGBA) uint16, decodeWord func(uint16) color.NRGBA, limit int) ([]byte, []uint16) {
	const wordCount = 1 << 16
	counts := make([]uint64, wordCount)
	words := make([]uint16, 0, limit)
	for _, img := range levels {
		bounds := img.Bounds()
		for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
			for x := bounds.Min.X; x < bounds.Max.X; x++ {
				word := paletteWord(gxSourceColor(img, x, y))
				if counts[word] == 0 {
					words = append(words, word)
				}
				counts[word]++
			}
		}
	}

	indices := make([]uint16, wordCount)
	palette := make([]byte, 0, min(len(words), limit)*2)
	if len(words) <= limit {
		for i, word := range words {
			indices[word] = uint16(i)
			palette = binary.BigEndian.AppendUint16(palette, word)
		}
		return palette, indices
	}

	// Quantize the set of encoded colors, which never exceeds 65,536
	// entries, and map each source word directly to its bucket's index.
	samples := make([]gxPaletteSample, 0, len(words))
	for _, word := range words {
		c := decodeWord(word)
		samples = append(samples, gxPaletteSample{counts[word], [4]byte{c.A, c.R, c.G, c.B}, word})
	}
	return appendGXPaletteBuckets(palette, indices, samples, limit), indices
}

func appendGXPaletteBuckets(palette []byte, indices []uint16, samples []gxPaletteSample, limit int) []byte {
	var total uint64
	var sums [4]uint64
	lows, highs := [4]byte{255, 255, 255, 255}, [4]byte{}
	for _, sample := range samples {
		total += sample.count
		for i, c := range sample.channels {
			sums[i] += uint64(c) * sample.count
			lows[i], highs[i] = min(lows[i], c), max(highs[i], c)
		}
	}

	if limit == 1 {
		// Use the input word nearest the weighted mean to keep each bucket's
		// representative distinct and representable in the palette format.
		var center [4]int
		for i, sum := range sums {
			center[i] = int((sum + total/2) / total)
		}
		var word uint16
		best := 4*255*255 + 1
		index := uint16(len(palette) / 2)
		for _, sample := range samples {
			indices[sample.word] = index
			distance := 0
			for i, c := range sample.channels {
				delta := int(c) - center[i]
				distance += delta * delta
			}
			if distance < best || distance == best && sample.word < word {
				word, best = sample.word, distance
			}
		}
		return binary.BigEndian.AppendUint16(palette, word)
	}

	channel := 0
	for i := 1; i < len(lows); i++ {
		if highs[i]-lows[i] > highs[channel]-lows[channel] {
			channel = i
		}
	}
	slices.SortFunc(samples, func(a, b gxPaletteSample) int {
		if a.channels[channel] != b.channels[channel] {
			return int(a.channels[channel]) - int(b.channels[channel])
		}
		return int(a.word) - int(b.word)
	})

	// Split at the frequency-weighted median while retaining enough
	// distinct colors in each half to fill its share of the palette.
	cut, leftCount := 0, uint64(0)
	for ; leftCount < (total+1)/2; cut++ {
		leftCount += samples[cut].count
	}
	half := limit / 2
	cut = max(half, min(cut, len(samples)-half))
	palette = appendGXPaletteBuckets(palette, indices, samples[:cut], half)
	return appendGXPaletteBuckets(palette, indices, samples[cut:], half)
}

func encodeCMPRTile(dst []byte, img image.Image, origin, remaining image.Point) {
	for block := range 4 {
		var pixels [16]color.NRGBA
		for i := range pixels {
			// Replicate edge texels so the padding cannot introduce new
			// colors or force a switch to the transparent CMPR mode.
			dx, dy := 4*(block%2)+i%4, 4*(block/2)+i/4
			pixels[i] = gxSourceColor(img, origin.X+min(dx, remaining.X-1), origin.Y+min(dy, remaining.Y-1))
		}
		encodeCMPRSubtile(dst[block*8:], pixels)
	}
}

func encodeCMPRSubtile(dst []byte, pixels [16]color.NRGBA) {
	const alphaCutoff = 128
	transparent := false
	var endpoint color.NRGBA
	for _, c := range pixels {
		if c.A < alphaCutoff {
			transparent = true
		} else {
			endpoint = c
		}
	}

	// Two farthest-point searches approximate the RGB range without
	// testing every pair of endpoints in each block.
	var endpoints [2]uint16
	if endpoint.A >= alphaCutoff {
		for i := range endpoints {
			farthestDistance := -1
			farthestColor := endpoint
			for _, c := range pixels {
				if c.A >= alphaCutoff {
					d := gxRGBDistance(c, endpoint)
					if d > farthestDistance {
						farthestColor, farthestDistance = c, d
					}
				}
			}
			endpoint = farthestColor
			endpoints[i] = packGXRGB565(endpoint)
		}
	}

	c0, c1 := max(endpoints[0], endpoints[1]), min(endpoints[0], endpoints[1])
	selectable := 4
	if transparent {
		c0, c1 = c1, c0
	}
	if c0 <= c1 {
		selectable = 3
	}
	binary.BigEndian.PutUint16(dst[:2], c0)
	binary.BigEndian.PutUint16(dst[2:4], c1)

	colors := gxtexture.CMPRColors(c0, c1)
	for i, pixel := range pixels {
		selector := byte(3)
		if pixel.A >= alphaCutoff {
			best := 3*255*255 + 1
			for j, c := range colors[:selectable] {
				if d := gxRGBDistance(pixel, c); d < best {
					selector, best = byte(j), d
				}
			}
		}
		dst[4+i/4] |= selector << (6 - 2*(i%4))
	}
}

func gxRGBDistance(a, b color.NRGBA) int {
	dr, dg, db := int(a.R)-int(b.R), int(a.G)-int(b.G), int(a.B)-int(b.B)
	return dr*dr + dg*dg + db*db
}
