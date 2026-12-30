package openexr

import (
	"context"
	"fmt"
	"iter"
	"slices"

	"github.com/rabenauge/picsetgo/metadata"
)

const maxChunks = 1 << 22

type chunkLayout struct {
	count, scanlineStep int
	xTiles, yTiles      []uint32 // Tile counts at each level, by axis.
	mipmap              bool
}

func (p partHeader) chunkLayout() (chunkLayout, error) {
	var l chunkLayout
	if p.tiled {
		l = p.tileLayout(uint64(little.Uint32(p.tiles)), uint64(little.Uint32(p.tiles[4:])))
		for lx, ly := range l.levelPairs() {
			count := uint64(l.xTiles[lx]) * uint64(l.yTiles[ly])
			if count > uint64(maxChunks-l.count) {
				return l, fmt.Errorf("%w: OpenEXR tile count exceeds limit", metadata.ErrUnsupported)
			}
			l.count += int(count)
		}
	} else {
		// Indexed by the on-disk compression identifier, including the
		// JPEG 2000 and Zstandard methods supported by newer OpenEXR versions.
		lines := [...]int{1, 1, 1, 16, 32, 16, 32, 32, 32, 256, 256, 32, 256, 1}
		if int(p.compression) >= len(lines) {
			return l, fmt.Errorf("%w: OpenEXR scanline compression %d", metadata.ErrUnsupported, p.compression)
		}
		l.scanlineStep = lines[p.compression]
		l.count = (p.height-1)/l.scanlineStep + 1
	}
	if p.explicitCount != 0 && uint32(l.count) != p.explicitCount {
		return l, fmt.Errorf("OpenEXR chunk count %d does not match layout (%d)", p.explicitCount, l.count)
	}
	return l, nil
}

func (p partHeader) tileLayout(tileW, tileH uint64) chunkLayout {
	var l chunkLayout
	mode, rounding := p.tiles[8]&15, uint64(p.tiles[8]>>4)
	l.xTiles = levelTiles(uint64(p.width), tileW, rounding, mode != 0)
	l.yTiles = levelTiles(uint64(p.height), tileH, rounding, mode != 0)
	l.mipmap = mode == 1
	if l.mipmap {
		// A mipmap continues shrinking the larger axis after the smaller
		// one has reached one pixel (and one tile).
		for len(l.xTiles) < len(l.yTiles) {
			l.xTiles = append(l.xTiles, 1)
		}
		for len(l.yTiles) < len(l.xTiles) {
			l.yTiles = append(l.yTiles, 1)
		}
	}
	return l
}

func levelTiles(size, tile, rounding uint64, multiple bool) []uint32 {
	var counts []uint32
	for {
		counts = append(counts, uint32((size-1)/tile+1))
		if !multiple || size == 1 {
			return counts
		}
		size = (size + rounding) / 2
	}
}

// levelPairs traverses levels in the logical order of the file's offset table.
func (l chunkLayout) levelPairs() iter.Seq2[int, int] {
	return func(yield func(int, int) bool) {
		for ly := range l.yTiles {
			if l.mipmap {
				if !yield(ly, ly) {
					return
				}
				continue
			}
			for lx := range l.xTiles {
				if !yield(lx, ly) {
					return
				}
			}
		}
	}
}

func (l chunkLayout) coordinates(p partHeader) iter.Seq[[4]uint32] {
	return func(yield func([4]uint32) bool) {
		if !p.tiled {
			for i := range l.count {
				y := p.minY + int64(i)*int64(l.scanlineStep)
				if !yield([4]uint32{uint32(y)}) {
					return
				}
			}
			return
		}
		for lx, ly := range l.levelPairs() {
			for y := range l.yTiles[ly] {
				for x := range l.xTiles[lx] {
					if !yield([4]uint32{x, y, uint32(lx), uint32(ly)}) {
						return
					}
				}
			}
		}
	}
}

type chunkSpan struct{ start, end uint32 }

// validateChunks checks offset and envelope integrity without decoding samples.
func validateChunks(ctx context.Context, data []byte, h *header) (int, error) {
	layouts := make([]chunkLayout, len(h.parts))
	total := 0
	for i, p := range h.parts {
		l, err := p.chunkLayout()
		if err != nil {
			return 0, fmt.Errorf("OpenEXR part %d: %w", i, err)
		}
		if l.count > maxChunks-total {
			return 0, fmt.Errorf("%w: OpenEXR chunk count exceeds limit", metadata.ErrUnsupported)
		}
		total += l.count
		layouts[i] = l
	}
	if total > (len(data)-h.end)/8 {
		return 0, fmt.Errorf("truncated OpenEXR chunk offset tables")
	}
	tableEnd := h.end + 8*total

	multi := h.flags&flagMulti != 0
	spans := make([]chunkSpan, 0, total)
	pos := h.end
	for i, p := range h.parts {
		for coords := range layouts[i].coordinates(p) {
			if err := ctx.Err(); err != nil {
				return 0, err
			}
			offset := little.Uint64(data[pos:])
			pos += 8
			if offset < uint64(tableEnd) || offset >= uint64(len(data)) {
				return 0, fmt.Errorf("invalid OpenEXR chunk offset in part %d", i)
			}
			chunk := data[int(offset):]
			if multi {
				if len(chunk) < 4 || little.Uint32(chunk) != uint32(i) {
					return 0, fmt.Errorf("invalid OpenEXR chunk part number for part %d", i)
				}
				chunk = chunk[4:]
			}
			size, err := chunkSize(chunk, p, coords)
			if err != nil {
				return 0, fmt.Errorf("OpenEXR part %d chunk at %d: %w", i, offset, err)
			}
			end := offset + uint64(size)
			if multi {
				end += 4
			}
			spans = append(spans, chunkSpan{uint32(offset), uint32(end)})
		}
	}
	slices.SortFunc(spans, func(a, b chunkSpan) int { return int(a.start) - int(b.start) })
	for i := 1; i < len(spans); i++ {
		if spans[i].start < spans[i-1].end {
			return 0, fmt.Errorf("overlapping OpenEXR chunks")
		}
	}
	return tableEnd, ctx.Err()
}

func chunkSize(b []byte, p partHeader, coordinates [4]uint32) (int, error) {
	coords := coordinates[:1]
	if p.tiled {
		coords = coordinates[:]
	}
	sizeFields := 4
	if p.deep {
		sizeFields = 24
	}
	fixed := 4*len(coords) + sizeFields
	if len(b) < fixed {
		return 0, fmt.Errorf("truncated chunk header")
	}
	for i, coord := range coords {
		if little.Uint32(b[4*i:]) != coord {
			return 0, fmt.Errorf("unexpected chunk coordinates")
		}
	}
	sizes := b[4*len(coords) : fixed]
	available := uint64(len(b) - fixed)
	if p.deep {
		offsets := little.Uint64(sizes)
		samples := little.Uint64(sizes[8:])
		unpacked := little.Uint64(sizes[16:])
		if offsets > available || samples > available-offsets {
			return 0, fmt.Errorf("truncated deep chunk payload")
		}
		if (samples == 0) != (unpacked == 0) || (offsets == 0 && samples != 0) ||
			(p.compression == 0 && (samples != unpacked || offsets%4 != 0)) {
			return 0, fmt.Errorf("inconsistent deep chunk sizes")
		}
		return fixed + int(offsets+samples), nil
	}
	packed := little.Uint32(sizes)
	if uint64(packed) > available {
		return 0, fmt.Errorf("truncated chunk payload")
	}
	return fixed + int(packed), nil
}
