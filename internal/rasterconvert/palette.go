package rasterconvert

import (
	"context"
	"image/color"
	"slices"
)

type bucket struct {
	colors          []uint32
	spread, channel int
}

func newBucket(ctx context.Context, keys []uint32) (bucket, error) {
	low, high := [3]int{255, 255, 255}, [3]int{}
	for i, k := range keys {
		if i&4095 == 0 {
			if e := ctx.Err(); e != nil {
				return bucket{}, e
			}
		}
		for c, shift := range []uint{16, 8, 0} {
			v := int(k >> shift & 255)
			low[c] = min(low[c], v)
			high[c] = max(high[c], v)
		}
	}
	b := bucket{colors: keys}
	for c := 0; c < 3; c++ {
		if high[c]-low[c] > b.spread {
			b.spread = high[c] - low[c]
			b.channel = c
		}
	}
	return b, nil
}

// sortColors orders unique RGB24 keys by the chosen channel followed by RGB.
// In-place byte partitions have the same total order as the reference comparator,
// linear work per digit and at most three small stack frames. No pixel-sized sort
// buffer is needed. Every long scan/partition cooperatively polls cancellation.
func sortColors(ctx context.Context, keys []uint32, channel int) error {
	digits := [3]uint{16, 8, 0}
	if channel == 1 {
		digits = [3]uint{8, 16, 0}
	} else if channel == 2 {
		digits = [3]uint{0, 16, 8}
	}
	return sortColorDigit(ctx, keys, digits, 0)
}

func sortColorDigit(ctx context.Context, keys []uint32, digits [3]uint, level int) error {
	if e := ctx.Err(); e != nil {
		return e
	}
	if len(keys) < 2 || level == len(digits) {
		return nil
	}
	shift := digits[level]
	var count, next, end [256]int
	for i, k := range keys {
		if i&4095 == 0 {
			if e := ctx.Err(); e != nil {
				return e
			}
		}
		count[k>>shift&255]++
	}
	position := 0
	for digit, n := range count {
		next[digit] = position
		position += n
		end[digit] = position
	}
	visited := 0
	for digit := range count {
		for next[digit] < end[digit] {
			if visited&4095 == 0 {
				if e := ctx.Err(); e != nil {
					return e
				}
			}
			visited++
			at := next[digit]
			target := int(keys[at] >> shift & 255)
			if target == digit {
				next[digit]++
			} else {
				other := next[target]
				keys[at], keys[other] = keys[other], keys[at]
				next[target]++
			}
		}
	}
	position = 0
	for _, n := range count {
		if n > 1 {
			if e := sortColorDigit(ctx, keys[position:position+n], digits, level+1); e != nil {
				return e
			}
		}
		position += n
	}
	return ctx.Err()
}

// MedianCut uses each unique RGB once, including hidden RGB, in first occurrence
// order. Source frequency is intentionally not a weight in the Original median cut.
func MedianCut(ctx context.Context, s Source, limit int, withMask bool) ([]color.NRGBA, []byte, error) {
	seen := make([]uint64, 1<<18)
	keys := make([]uint32, 0, s.Width*s.Height)
	var mask []byte
	for y := 0; y < s.Height; y++ {
		if e := ctx.Err(); e != nil {
			return nil, nil, e
		}
		for x := 0; x < s.Width; x++ {
			c, e := s.Pixel(x, y)
			if e != nil {
				return nil, nil, e
			}
			if withMask {
				MaskPixel(&mask, y*s.Width+x, s.Width*s.Height, c.A)
			}
			k := Key(c)
			slot, bit := k>>6, uint64(1)<<(k&63)
			if seen[slot]&bit == 0 {
				seen[slot] |= bit
				keys = append(keys, k)
			}
		}
	}
	palette, err := MedianCutColors(ctx, keys, limit)
	if err != nil {
		return nil, nil, err
	}
	return palette, mask, nil
}

// MedianCutColors reduces unique RGB24 keys to at most limit colors. It may
// reorder keys when reduction is necessary.
func MedianCutColors(ctx context.Context, keys []uint32, limit int) ([]color.NRGBA, error) {
	if len(keys) <= limit {
		out := make([]color.NRGBA, len(keys))
		for i, k := range keys {
			out[i] = Color(k)
		}
		return out, nil
	}
	initial, e := newBucket(ctx, keys)
	if e != nil {
		return nil, e
	}
	buckets := make([]bucket, 1, max(1, limit))
	buckets[0] = initial
	for len(buckets) < limit {
		if e := ctx.Err(); e != nil {
			return nil, e
		}
		slices.SortStableFunc(buckets, func(a, b bucket) int {
			if a.spread != b.spread {
				return b.spread - a.spread
			}
			return len(b.colors) - len(a.colors)
		})
		chosen := buckets[0]
		// Reuse the same backing array and retain the stable tie order.
		copy(buckets, buckets[1:])
		buckets = buckets[:len(buckets)-1]
		if len(chosen.colors) < 2 {
			break
		}
		if e := sortColors(ctx, chosen.colors, chosen.channel); e != nil {
			return nil, e
		}
		at := (len(chosen.colors) + 1) / 2
		left, e := newBucket(ctx, chosen.colors[:at])
		if e != nil {
			return nil, e
		}
		right, e := newBucket(ctx, chosen.colors[at:])
		if e != nil {
			return nil, e
		}
		buckets = append(buckets, left, right)
	}
	out := make([]color.NRGBA, len(buckets))
	for i, b := range buckets {
		var sums [3]uint64
		for j, k := range b.colors {
			if j&4095 == 0 {
				if e := ctx.Err(); e != nil {
					return nil, e
				}
			}
			sums[0] += uint64(k >> 16)
			sums[1] += uint64(k >> 8 & 255)
			sums[2] += uint64(k & 255)
		}
		n := uint64(len(b.colors))
		out[i] = color.NRGBA{R: byte((sums[0] + n/2) / n), G: byte((sums[1] + n/2) / n), B: byte((sums[2] + n/2) / n), A: 255}
	}
	return out, ctx.Err()
}
