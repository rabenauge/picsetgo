package jpegxr

import (
	"errors"
	"fmt"
	"image"
	"math"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

type decodedPlane struct {
	header   planeHeader
	blocks   [maxComponents][]int64
	legacyHP [maxComponents][]int64
}

// retainedBytes includes the complete encoded file and any primary output
// still held by the caller while this codestream is decoded.
func decodeCodestream(data []byte, h streamHeader, format pixelFormat, retainedBytes int) (image.Image, error) {
	if !format.matchesDepth(h.depth) || h.outputColor != format.outputColor() ||
		format.gray && h.colorFormat != yOnly || format.cmyk != (h.colorFormat == yuvk) {
		return nil, fmt.Errorf("%w: incompatible JPEG XR output color or depth (%d, %d)", ErrUnsupported, h.outputColor, h.depth)
	}
	if h.alpha && (format.gray || !format.alpha) {
		return nil, errors.New("unexpected JPEG XR interleaved alpha plane")
	}
	mbWidth, mbHeight := h.tileX[len(h.tileX)-1], h.tileY[len(h.tileY)-1]
	if h.overlap == 2 && (h.colorFormat == yuv420 || h.colorFormat == yuv422) {
		if mbWidth < 2 {
			return nil, errors.New("JPEG XR overlap mode 2 requires at least two subsampled macroblock columns")
		}
		if h.hardTiles {
			for i := 1; i < len(h.tileX); i++ {
				if h.tileX[i]-h.tileX[i-1] < 2 {
					return nil, errors.New("JPEG XR overlap mode 2 requires at least two subsampled macroblock columns per hard tile")
				}
			}
		}
	}

	var planes [2]decodedPlane
	planes[0].header = h.planeHeader
	planeCount, channels := 1, h.channels
	if h.alpha {
		planes[1].header = h.alphaPlane
		planeCount++
		channels++
	}
	numBlocks, err := imagelimit.Mul(mbWidth, mbHeight)
	if err != nil {
		return nil, err
	}
	// Each plane contributes at least one DC bit per macroblock.
	if uint64(numBlocks)*uint64(planeCount) > uint64(len(data))*8 {
		return nil, errors.New("truncated JPEG XR macroblock data")
	}
	var componentSizes [2][maxComponents]int
	totalSize := 0
	for i := range planeCount {
		p := planes[i].header
		for c := range p.channels {
			wide, high, _ := channelBlocks(p.colorFormat, c)
			componentSizes[i][c] = wide * high * 16
			totalSize += componentSizes[i][c]
		}
	}
	coefficientBytes, err := imagelimit.Bytes(numBlocks, totalSize, 8)
	if err != nil {
		return nil, fmt.Errorf("JPEG XR coefficient buffers: %w", err)
	}
	sampleBytes := format.sampleBytes() * format.imageChannels()
	outputBytes, err := imagelimit.Bytes(h.width, h.height, sampleBytes)
	if err != nil {
		return nil, err
	}
	predictionBytes, err := imagelimit.Bytes(mbWidth, planeCount, 2*(maxComponents*16*8+32))
	if err != nil {
		return nil, err
	}
	legacyBytes := 0
	if h.legacy && h.overlap > 0 {
		legacyBytes = numBlocks * channels * 8
	}
	packetCount := h.packetCount()
	if packetCount < 1 || packetCount > maxTilePackets {
		return nil, errors.New("JPEG XR tile packet count exceeds decoder limits")
	}
	// Index entries and packet slice headers use up to 40 bytes per packet
	// on 64-bit platforms.
	packetBytes := packetCount * 40
	if _, err := imagelimit.Add(retainedBytes, coefficientBytes, outputBytes, predictionBytes, legacyBytes, packetBytes); err != nil {
		return nil, fmt.Errorf("JPEG XR working memory: %w", err)
	}
	packets, err := readTilePackets(data, h)
	if err != nil {
		return nil, err
	}
	for i := range planeCount {
		for c := range planes[i].header.channels {
			planes[i].blocks[c] = make([]int64, numBlocks*componentSizes[i][c])
			if legacyBytes != 0 && planes[i].header.bands < 2 {
				planes[i].legacyHP[c] = make([]int64, numBlocks)
			}
		}
	}

	packetsPerTile := h.packetsPerTile()
	tile := 0
	for ty := 0; ty+1 < len(h.tileY); ty++ {
		for tx := 0; tx+1 < len(h.tileX); tx++ {
			rect := image.Rect(h.tileX[tx], h.tileY[ty], h.tileX[tx+1], h.tileY[ty+1])
			start := tile * packetsPerTile
			if err := decodeTile(packets[start:start+packetsPerTile], h, planes[:planeCount], rect, mbWidth); err != nil {
				return nil, fmt.Errorf("JPEG XR tile (%d,%d): %w", tx, ty, err)
			}
			tile++
		}
	}
	for i := range planeCount {
		p := &planes[i]
		for c := range p.header.channels {
			wide, high, _ := channelBlocks(p.header.colorFormat, c)
			inversePlane(p.blocks[c], mbWidth, mbHeight, wide, high, h.overlap,
				p.header.scaled, c > 0, h.hardTiles, h.legacy, h.tileX, h.tileY, p.legacyHP[c])
		}
	}
	if format.floatingPoint() {
		return renderFloatImage(planes[:planeCount], h, format, mbWidth, mbHeight)
	}
	return renderImage(planes[:planeCount], h, format, mbWidth, mbHeight), nil
}

type tilePlane struct {
	entropy  *entropyContext
	quant    [3]tileQuantizer
	previous []predictor
	current  []predictor
}

func decodeTile(packets [][]byte, h streamHeader, planes []decodedPlane, rect image.Rectangle, mbWidth int) error {
	var readers [4]bitReader
	var bands [4]*bitReader
	for i, data := range packets {
		if data == nil {
			continue // Empty flexbits packets may be absent.
		}
		r := &readers[i]
		r.data = data
		if r.read(24) != 1 {
			return errors.New("invalid JPEG XR tile start code")
		}
		r.read(8) // Arbitrary byte, T.832 §8.7.10.2.
		bands[i] = r
	}
	if !h.frequency {
		for i := 1; i < len(bands); i++ {
			bands[i] = bands[0]
		}
	}
	trim := 0
	if h.trim {
		if !h.frequency {
			trim = int(bands[0].read(4))
		} else if bands[3] != nil {
			trim = int(bands[3].read(4))
		}
	}

	var states [2]tilePlane
	for i := range planes {
		hp := planes[i].header
		s := &states[i]
		s.entropy = newEntropy(hp.colorFormat, hp.channels)
		s.previous = make([]predictor, rect.Dx())
		s.current = make([]predictor, rect.Dx())
		for band := 0; band < min(3, 4-hp.bands); band++ {
			var prior tileQuantizer
			if band > 0 {
				prior = s.quant[band-1]
			}
			s.quant[band] = readTileQuantizer(bands[band], hp, band, prior)
			if err := bands[band].err; err != nil {
				return err
			}
		}
	}

	for y := rect.Min.Y; y < rect.Max.Y; y++ {
		for x := rect.Min.X; x < rect.Max.X; x++ {
			cx := x - rect.Min.X
			reset := cx%16 == 0
			adapt := reset || x+1 == rect.Max.X
			for i := range planes {
				p := &planes[i]
				s := &states[i]
				curr := &s.current[cx]
				*curr = predictor{}
				var left, top, corner *predictor
				if x != rect.Min.X {
					left = &s.current[cx-1]
				}
				if y != rect.Min.Y {
					top = &s.previous[cx]
					if left != nil {
						corner = &s.previous[cx-1]
					}
				}
				index := y*mbWidth + x
				if err := decodeMacroblock(bands, h.frequency, p, s, curr, left, top, corner,
					index, trim, reset, adapt); err != nil {
					return fmt.Errorf("macroblock (%d,%d), plane %d: %w", x, y, i, err)
				}
			}
		}
		for i := range planes {
			s := &states[i]
			s.current, s.previous = s.previous, s.current
		}
	}
	for i, r := range bands {
		if r != nil && r.err != nil {
			return fmt.Errorf("band %d: %w", i, r.err)
		}
	}
	return nil
}

func decodeMacroblock(r [4]*bitReader, frequency bool, plane *decodedPlane, s *tilePlane,
	p, left, top, corner *predictor, index, trim int, reset, adapt bool) error {
	h := plane.header
	q := &s.quant
	hpIndex := 0
	if !frequency {
		p.index = q[1].readIndex(r[0])
		hpIndex = q[2].readIndex(r[0])
	}
	if err := s.entropy.decodeDC(r[0], p.coeff[:h.channels], h.bands == 3 && adapt); err != nil {
		return err
	}
	if h.bands < 3 {
		if frequency {
			p.index = q[1].readIndex(r[1])
		}
		if err := s.entropy.decodeLP(r[1], p.coeff[:h.channels], reset, adapt); err != nil {
			return err
		}
	}
	orientation := predictLowpass(p, left, top, corner, h.colorFormat, h.channels)

	// Each component is stored at its native sampling resolution. Decode
	// into these disjoint macroblock spans and transform them in place.
	var hp [maxComponents][]int64
	for c := range h.channels {
		wide, high, _ := channelBlocks(h.colorFormat, c)
		size := wide * high * 16
		start := index * size
		hp[c] = plane.blocks[c][start : start+size]
	}
	if h.bands < 2 {
		if frequency {
			hpIndex = q[2].readIndex(r[2])
		}
		if q[2].reuseLP {
			hpIndex = p.index
		}
		flex := r[3]
		if h.bands == 1 {
			flex = nil
		} else if flex == nil {
			// An omitted packet is valid only when no flexbits are read.
			flex = &bitReader{}
		}
		var leftCBP, topCBP []uint16
		if left != nil {
			leftCBP = left.cbp[:h.channels]
		}
		if top != nil {
			topCBP = top.cbp[:h.channels]
		}
		if err := s.entropy.decodeHP(r[2], flex, hp[:h.channels], leftCBP, topCBP, p.cbp[:h.channels],
			orientation, q[2].values[hpIndex][:h.channels], trim, reset, adapt); err != nil {
			return err
		}
	}
	for c := range h.channels {
		wide, high, positions := channelBlocks(h.colorFormat, c)
		predictHighpass(hp[c], wide, high, orientation)
		dcStep := q[0].values[0][c]
		lpStep := q[1].values[p.index][c]
		for k, pos := range positions {
			step := lpStep
			if k == 0 {
				step = dcStep
			}
			hp[c][pos] = p.coeff[c][k] * step
		}
		for _, v := range hp[c] {
			if v < math.MinInt32 || v > math.MaxInt32 {
				return errors.New("JPEG XR coefficient exceeds signed 32-bit range")
			}
		}
		if plane.legacyHP[c] != nil {
			quantChannel := c
			if c > 0 && (h.colorFormat == yuv420 || h.colorFormat == yuv422) {
				quantChannel--
			}
			plane.legacyHP[c][index] = q[2].values[hpIndex][quantChannel]
		}
	}
	return nil
}
