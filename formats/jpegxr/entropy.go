package jpegxr

import (
	"errors"
	"math"
)

// Entropy decoding follows ITU-T T.832 §§8.7–8.8 and jxrlib's segdec.c,
// image.c, and decode.c (Copyright © Microsoft Corp.). See LICENSE.jxrlib.

var (
	errEntropyCode  = errors.New("jpegxr: invalid entropy code")
	errEntropyRun   = errors.New("jpegxr: entropy coefficient run exceeds block")
	errEntropyRange = errors.New("jpegxr: entropy coefficient exceeds signed 32-bit range")
)

const (
	entropyLPBase = 5
	entropyHPBase = 13
)

// Each tile starts with a fresh context. Coefficients in dcLP use the
// DC/LP scan indices of the reference decoder. Highpass coefficients use
// its transform storage order and are returned after inverse quantization.
type entropyContext struct {
	format   int
	channels int
	vlc      [21]entropyHuffman
	cbpMB    entropyHuffman
	cbpBlock entropyHuffman

	dcModel, lpModel, hpModel        entropyModel
	lpScan, hpHorizontal, hpVertical entropyScan
	lpCBPMax, lpCBPZero              int
	cbpModels                        [2]entropyCBPModel
}

func newEntropy(format int, channels int) *entropyContext {
	e := &entropyContext{
		format:    format,
		channels:  channels,
		dcModel:   entropyModel{width: [2]int{8, 8}},
		lpModel:   entropyModel{width: [2]int{4, 4}},
		lpCBPMax:  1,
		lpCBPZero: 1,
		cbpModels: [2]entropyCBPModel{{zero: -4, one: 4}, {zero: -4, one: 4}},
	}
	alphabet := [...]int{5, 4, 8, 7, 7, 12, 6, 6, 12, 6, 6, 7, 7, 12, 6, 6, 12, 6, 6, 7, 7}
	for i, size := range alphabet {
		e.vlc[i] = newEntropyHuffman(size)
	}
	e.cbpMB = newEntropyHuffman(5)
	if e.isYUV() {
		e.cbpBlock = newEntropyHuffman(9)
	} else {
		e.cbpBlock = newEntropyHuffman(5)
	}
	horizontal := [...]uint8{0, 1, 4, 5, 2, 8, 6, 9, 3, 12, 10, 7, 13, 11, 14, 15}
	vertical := [...]uint8{0, 4, 8, 5, 1, 12, 9, 6, 2, 13, 3, 15, 7, 10, 14, 11}
	for i, pos := range horizontal {
		e.lpScan[i].index = pos
		e.hpHorizontal[i].index = entropyDCTOrder[pos]
		e.hpVertical[i].index = entropyDCTOrder[vertical[i]]
	}
	return e
}

func (e *entropyContext) isYUV() bool {
	return e.format >= yuv420 && e.format <= yuv444
}

func (e *entropyContext) subsampled() bool {
	return e.format == yuv420 || e.format == yuv422
}

type entropyModel struct {
	width [2]int
	state [2]int
}

func (e *entropyContext) updateModel(model *entropyModel, band int, nonzero [2]int) {
	luma := [...]int{240, 12, 1}
	other := [...][16]int{
		{0, 240, 120, 80, 60, 48, 40, 34, 30, 27, 24, 22, 20, 18, 17, 16},
		{0, 12, 6, 4, 3, 2, 2, 2, 2, 1, 1, 1, 1, 1, 1, 1},
		{0, 16, 8, 5, 4, 3, 3, 2, 2, 2, 2, 1, 1, 1, 1, 1},
	}
	chroma420 := [...]int{120, 37, 2}
	chroma422 := [...]int{120, 18, 1}
	nonzero[0] *= luma[band]
	switch e.format {
	case yuv420:
		nonzero[1] *= chroma420[band]
	case yuv422:
		nonzero[1] *= chroma422[band]
	default:
		nonzero[1] *= other[band][e.channels-1]
		if band == 2 {
			nonzero[1] >>= 4
		}
	}
	for i, count := range nonzero {
		if i == 1 && e.format == yOnly {
			break
		}
		delta := (count - 70) >> 2
		switch {
		case delta <= -8:
			model.state[i] += max(delta+4, -16)
			if model.state[i] < -8 {
				if model.width[i] == 0 {
					model.state[i] = -8
				} else {
					model.state[i] = 0
					model.width[i]--
				}
			}
		case delta >= 8:
			model.state[i] += min(delta-4, 15)
			if model.state[i] > 8 {
				if model.width[i] == 15 {
					model.state[i] = 8
				} else {
					model.state[i] = 0
					model.width[i]++
				}
			}
		}
	}
}

type entropyScan [16]struct {
	index uint8
	total int
}

func (scan *entropyScan) resetTotals() {
	scan[0].total = 32767
	for k := 1; k < len(scan); k++ {
		scan[k].total = 34 - 2*k
	}
}

func (scan *entropyScan) put(position int, coefficient int64, out []int64) {
	out[scan[position].index] = coefficient
	scan[position].total++
	if scan[position].total > scan[position-1].total {
		scan[position], scan[position-1] = scan[position-1], scan[position]
	}
}

func entropyLevel(r *bitReader, h *entropyHuffman) int64 {
	base := [...]int64{2, 3, 4, 6, 10, 14}
	width := [...]int{0, 0, 1, 2, 2, 2}
	symbol := h.decode(r)
	if symbol < len(base) {
		return base[symbol] + int64(r.read(width[symbol]))
	}
	length := int(r.read(4)) + 4
	if length == 19 {
		length += int(r.read(2))
		if length == 22 {
			length += int(r.read(3))
		}
	}
	return 2 + 1<<length + int64(r.read(length))
}

func (e *entropyContext) decodeDC(r *bitReader, dcLP [][16]int64, adapt bool) error {
	var mask int
	if e.isYUV() {
		mask = e.vlc[2].symbol(r)
	}
	var nonzero [2]int
	for i := range dcLP {
		clear(dcLP[i][:])
		group := entropyChannelGroup(i)
		var significant bool
		table := 3
		if e.isYUV() {
			significant = mask&(1<<(2-i)) != 0
			table += group
		} else {
			significant = r.bit()
		}
		var magnitude int64
		if significant {
			magnitude = entropyLevel(r, &e.vlc[table]) - 1
			nonzero[group]++
		}
		width := e.dcModel.width[group]
		magnitude = magnitude<<width | int64(r.read(width))
		if magnitude != 0 && r.bit() {
			magnitude = -magnitude
		}
		if r.err != nil {
			return r.err
		}
		if magnitude < math.MinInt32 || magnitude > math.MaxInt32 {
			r.err = errEntropyRange
			return r.err
		}
		dcLP[i][0] = magnitude
	}
	e.updateModel(&e.dcModel, 0, nonzero)
	if adapt {
		for i := 2; i < entropyLPBase; i++ {
			e.vlc[i].adapt()
		}
	}
	return r.err
}

func (e *entropyContext) lowpassMask(r *bitReader, groups int) int {
	if !e.isYUV() {
		mask := 0
		for i := 0; i < groups; i++ {
			mask |= int(r.read(1)) << i
		}
		return mask
	}

	maxMask := 1<<groups - 1
	var mask int
	if e.lpCBPZero <= 0 || e.lpCBPMax < 0 {
		if r.bit() {
			mask = 1
			if prefix := int(r.read(groups - 1)); prefix != 0 {
				mask = prefix*2 + int(r.read(1))
			}
		}
		if e.lpCBPMax < e.lpCBPZero {
			mask = maxMask - mask
		}
	} else {
		mask = int(r.read(groups))
	}
	e.lpCBPMax = updateLowpassMaskCount(e.lpCBPMax, mask == maxMask)
	e.lpCBPZero = updateLowpassMaskCount(e.lpCBPZero, mask == 0)
	return mask
}

func updateLowpassMaskCount(count int, hit bool) int {
	if hit {
		return max(-8, count-3)
	}
	return min(7, count+1)
}

func (e *entropyContext) decodeLP(r *bitReader, dcLP [][16]int64, resetTotals, adapt bool) error {
	if resetTotals {
		e.lpScan.resetTotals()
	}
	groups := e.channels
	if e.subsampled() {
		groups = 2
	}
	mask := e.lowpassMask(r, groups)
	var nonzero [2]int
	for i := 0; i < groups && r.err == nil; i++ {
		group := entropyChannelGroup(i)
		width := e.lpModel.width[group]
		context := entropyLPBase + 3*group
		if i == 1 && e.subsampled() {
			var chroma [14]int64
			// In 4:2:2 the first interleaved U/V coefficient maps to
			// index 4, followed by 1–3 and 5–7. In 4:2:0 only 1–3 occur.
			order := []int{4, 1, 2, 3, 5, 6, 7}
			if e.format == yuv420 {
				order = order[1:4]
			}
			if mask&(1<<i) != 0 {
				pos := 16 - 2*len(order)
				nonzero[group] += e.decodeRunLevel(r, context, pos, nil, chroma[:])
			}
			for j, pos := range order {
				dcLP[1][pos] = chroma[2*j]
				dcLP[2][pos] = chroma[2*j+1]
			}
			for pos := 1; pos <= len(order); pos++ {
				dcLP[1][pos] = entropyLPRefine(r, dcLP[1][pos], width)
				dcLP[2][pos] = entropyLPRefine(r, dcLP[2][pos], width)
			}
		} else {
			out := dcLP[i][:]
			if mask&(1<<i) != 0 {
				nonzero[group] += e.decodeRunLevel(r, context, 1, &e.lpScan, out)
			}
			for pos := 1; pos < len(out); pos++ {
				out[pos] = entropyLPRefine(r, out[pos], width)
			}
		}
	}
	if r.err != nil {
		return r.err
	}
	e.updateModel(&e.lpModel, 1, nonzero)
	if adapt {
		for i := range e.vlc[:entropyHPBase] {
			e.vlc[i].adapt()
		}
	}
	return r.err
}

func entropyLPRefine(r *bitReader, coefficient int64, width int) int64 {
	coefficient = entropyRefine(r, coefficient, width, 0)
	if r.err == nil && (coefficient < math.MinInt32 || coefficient > math.MaxInt32) {
		r.err = errEntropyRange
	}
	return coefficient
}

func entropyRefine(r *bitReader, base int64, width, trim int) int64 {
	if r == nil || width <= trim {
		return base << width
	}
	if base == 0 {
		return r.signed(width-trim) << trim
	}
	refinement := int64(r.read(width-trim)) << trim
	if base < 0 {
		refinement = -refinement
	}
	return base<<width + refinement
}

func entropyChannelGroup(channel int) int {
	if channel == 0 {
		return 0
	}
	return 1
}

// decodeRunLevel stores the VLC-coded base magnitudes of one coefficient
// sequence. Subsampled chroma uses a shorter sequence with a fixed order.
func (e *entropyContext) decodeRunLevel(r *bitReader, context, start int, scan *entropyScan, out []int64) int {
	// The first symbol includes a flag for the leading run. Subsequent
	// symbols derive their run type from the previous symbol.
	index := e.vlc[context].decode(r)
	runIsZero, next := index&1, index>>2
	continuous := runIsZero & next
	levelTable := entropyLPBase + 6
	if context >= entropyHPBase {
		levelTable = entropyHPBase + 6
	}
	position := start
	nonzero := 0
	hasMagnitude := index&2 != 0
	for r.err == nil {
		negative := r.bit()
		level := int64(1)
		if hasMagnitude {
			level = entropyLevel(r, &e.vlc[levelTable+continuous])
		}
		if negative {
			level = -level
		}
		if nonzero == 0 && runIsZero == 0 {
			position += e.significantRun(r, 15-position)
		}
		if r.err != nil {
			break
		}
		if scan == nil {
			out[position-start] = level
		} else {
			scan.put(position, level, out)
		}
		nonzero++
		position++
		if next == 0 {
			break
		}
		if next&1 == 0 {
			position += e.significantRun(r, 15-position)
		}
		if position >= 16 {
			if r.err == nil {
				r.err = errEntropyRun
			}
			break
		}
		index = e.nextRunLevelIndex(r, position, context+continuous+1)
		next = index >> 1
		continuous &= next
		hasMagnitude = index&1 != 0
	}
	return nonzero
}

func (e *entropyContext) nextRunLevelIndex(r *bitReader, position, context int) int {
	switch position {
	case 15:
		return int(r.read(1))
	case 14:
		if !r.bit() {
			return 0
		}
		if !r.bit() {
			return 2
		}
		return 1 + 2*int(r.read(1))
	default:
		return e.vlc[context].decode(r)
	}
}

func (e *entropyContext) significantRun(r *bitReader, maxRun int) int {
	if maxRun < 1 || maxRun > 14 {
		if r.err == nil {
			r.err = errEntropyRun
		}
		return 0
	}
	if maxRun < 5 {
		for run := 1; run < maxRun; run++ {
			if r.bit() {
				return run
			}
		}
		return maxRun
	}
	bin := [...]int{0, 0, 0, 0, 2, 2, 2, 1, 1, 1, 1, 0, 0, 0, 0}
	base := [...][5]int{{1, 2, 3, 5, 7}, {1, 2, 3, 5, 7}, {1, 2, 3, 4, 5}}
	width := [...][5]int{{0, 0, 1, 1, 3}, {0, 0, 1, 1, 2}, {0, 0, 0, 0, 1}}
	b := bin[maxRun]
	symbol := e.vlc[0].symbol(r)
	run := base[b][symbol] + int(r.read(width[b][symbol]))
	if run > maxRun {
		if r.err == nil {
			r.err = errEntropyRun
		}
		return 0
	}
	return run
}
