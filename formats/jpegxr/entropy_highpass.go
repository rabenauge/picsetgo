package jpegxr

import (
	"errors"
	"math"
	"math/bits"
)

// The coded-block-pattern prediction and coefficient permutations follow
// T.832 §8.7 and jxrlib's segdec.c, strPredQuantDec.c, and strcodec.c
// (Copyright © Microsoft Corp.). See LICENSE.jxrlib for the BSD terms.

var errEntropyQuantizer = errors.New("jpegxr: invalid highpass quantizer")

// Maps flexbit scan positions and unadapted scan positions to the reference
// decoder's 4×4 coefficient storage order.
var entropyDCTOrder = [...]uint8{0, 5, 1, 6, 10, 12, 8, 14, 2, 4, 3, 7, 9, 13, 11, 15}

// Each offset selects the AC coefficients addressed by a coded-block bit.
var entropyBlock444 = [...]uint8{0, 64, 16, 80, 128, 192, 144, 208, 32, 96, 48, 112, 160, 224, 176, 240}
var entropyBlock420 = [...]uint8{0, 32, 16, 48}
var entropyBlock422 = [...]uint8{0, 64, 16, 80, 32, 96, 48, 112}

func (e *entropyContext) decodeHP(r, flex *bitReader, hp [][]int64, left, top, cbp []uint16,
	orientation int, quant []int64, trim int, resetTotals, adapt bool) error {
	if resetTotals {
		e.hpHorizontal.resetTotals()
		e.hpVertical.resetTotals()
	}
	scan := &e.hpHorizontal
	if orientation == 1 {
		scan = &e.hpVertical
	}
	e.decodeCBP(r, cbp)
	if r.err != nil {
		return r.err
	}
	e.predictCBP(left, top, cbp)

	var nonzero [2]int
	for channel := range hp {
		if quant[channel] <= 0 || quant[channel] > math.MaxInt32 {
			return errEntropyQuantizer
		}
		group := entropyChannelGroup(channel)
		width := e.hpModel.width[group]
		context := entropyHPBase + 3*group
		order := entropyBlock444[:]
		if channel != 0 {
			switch e.format {
			case yuv420:
				order = entropyBlock420[:]
			case yuv422:
				order = entropyBlock422[:]
			}
		}
		step := quant[channel]
		low, high := int64(math.MinInt32)/step, int64(math.MaxInt32)/step
		for block, offset := range order {
			out := hp[channel][int(offset) : int(offset)+16]
			if cbp[channel]&(1<<block) != 0 {
				nonzero[group] += e.decodeRunLevel(r, context, 1, scan, out)
				if r.err != nil {
					return r.err
				}
			}
			for _, pos := range entropyDCTOrder[1:] {
				value := entropyRefine(flex, out[pos], width, trim)
				if value < low || value > high {
					return errEntropyRange
				}
				out[pos] = value * step
			}
			if flex != nil && flex.err != nil {
				return flex.err
			}
		}
	}
	e.updateModel(&e.hpModel, 2, nonzero)
	if adapt {
		e.cbpMB.adapt()
		e.cbpBlock.adapt()
		for i := range e.vlc[entropyHPBase:] {
			e.vlc[entropyHPBase+i].adapt()
		}
	}
	return r.err
}

// refineCBP returns the four-element mask represented by its population
// count and the corresponding fixed-length refinement.
func refineCBP(r *bitReader, count int) uint16 {
	switch count {
	case 1:
		return 1 << r.read(2)
	case 2:
		code := r.read(2)
		switch code {
		case 0:
			return 3
		case 1:
			return 5
		default:
			masks := [...]uint16{6, 9, 10, 12}
			return masks[2*(code-2)+r.read(1)]
		}
	case 3:
		return 0xf ^ (1 << r.read(2))
	case 4:
		return 0xf
	default:
		return 0
	}
}

func (e *entropyContext) decodeCBP(r *bitReader, cbp []uint16) {
	clear(cbp)
	planes := e.channels
	if e.isYUV() {
		planes = 1
	}
	for i := 0; i < planes && r.err == nil; i++ {
		groups := refineCBP(r, e.cbpMB.decode(r))
		for group := 0; group < 4 && r.err == nil; group++ {
			if groups&(1<<group) == 0 {
				continue
			}
			val := e.cbpBlock.decode(r) + 1
			var chroma uint32
			if val >= 6 {
				chroma = 1
				if !r.bit() {
					chroma = 2
					if !r.bit() {
						chroma = 3
					}
				}
				if val == 9 && !r.bit() {
					val = 11 - int(r.read(1))
				}
				val -= 6
			}
			width := [...]int{0, 2, 1, 2, 2, 0}
			offset := [...]uint32{0, 4, 2, 8, 12, 1}
			luma := [...]uint16{0, 15, 3, 12, 1, 2, 4, 8, 5, 6, 9, 10, 7, 11, 13, 14}
			cbp[i] |= luma[offset[val]+r.read(width[val])] << (4 * group)
			for k := 0; chroma != 0; chroma, k = chroma>>1, k+1 {
				if chroma&1 == 0 {
					continue
				}
				switch e.format {
				case yuv420:
					cbp[k+1] |= 1 << group
				case yuv422:
					mask := uint16(1)
					if !r.bit() {
						mask = 4
						if !r.bit() {
							mask = 5
						}
					}
					shift := [...]int{0, 1, 4, 5}
					cbp[k+1] |= mask << shift[group]
				case yuv444:
					cbp[k+1] |= refineCBP(r, e.vlc[1].symbol(r)+1) << (4 * group)
				}
			}
		}
	}
}

type entropyCBPModel struct {
	zero, one, state int
}

func (e *entropyContext) predictCBP(left, top, cbp []uint16) {
	for channel, mask := range cbp {
		var count = 16
		var leftBit, topBit = 5, 10
		if channel != 0 {
			switch e.format {
			case yuv420:
				count, leftBit, topBit = 4, 1, 2
			case yuv422:
				count, leftBit, topBit = 8, 1, 6
			}
		}
		model := &e.cbpModels[entropyChannelGroup(channel)]
		switch model.state {
		case 0:
			switch {
			case left != nil:
				mask ^= (left[channel] >> leftBit) & 1
			case top != nil:
				mask ^= (top[channel] >> topBit) & 1
			default:
				mask ^= 1
			}
			// Predict the first row from the block to the left, then
			// propagate the prediction to lower rows in CBP scan order.
			mask ^= (mask & 0x01) << 1
			switch count {
			case 4:
				mask ^= (mask & 0x03) << 2
			case 8:
				mask ^= (mask & 0x03) << 2
				mask ^= (mask & 0x0c) << 2
				mask ^= (mask & 0x30) << 2
			case 16:
				mask ^= (mask & 0x02) << 3
				mask ^= (mask & 0x10) << 1
				mask ^= (mask & 0x33) << 2
				mask ^= (mask & 0xcc) << 6
				mask ^= (mask & 0x3300) << 2
			}
		case 2:
			mask ^= uint16(1<<count - 1)
		}
		cbp[channel] = mask
		model.update(bits.OnesCount16(mask) * (16 / count))
	}
}

func (m *entropyCBPModel) update(nonzero int) {
	m.zero = min(15, max(-16, m.zero+nonzero-3))
	m.one = min(15, max(-16, m.one+16-nonzero-3))
	switch {
	case m.zero < 0 && m.zero < m.one:
		m.state = 1
	case m.zero < 0 || m.one < 0:
		m.state = 2
	default:
		m.state = 0
	}
}
