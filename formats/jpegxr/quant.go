package jpegxr

import "errors"

// The quantizer mapping and differential QP indices follow T.832 §8.7.10
// and §9.8 and the jxrlib remapQP and dquantBits implementations.
// Copyright © Microsoft Corp. See LICENSE.jxrlib.
func readQuantizer(r *bitReader, p planeHeader, band int) quantValues {
	var mode uint32
	if p.channels > 1 {
		mode = r.read(2)
	}
	if mode == 3 && r.err == nil {
		r.err = errors.New("invalid JPEG XR quantizer component mode")
	}
	y := int(r.read(8))
	uv := y
	if mode == 1 {
		uv = int(r.read(8))
	}
	var values quantValues
	for i := 0; i < p.channels; i++ {
		index := y
		if i != 0 {
			index = uv
			if mode == 2 {
				index = int(r.read(8))
			}
		}
		shift := 1
		if i != 0 && band < 2 {
			shift = 0
		}
		values[i] = quantStep(index, shift, p.scaled)
	}
	return values
}

func quantStep(index, shift int, scaled bool) int64 {
	switch {
	case index == 0:
		return 1
	case scaled && index < 16:
		return int64(index) << shift
	case scaled:
		return int64(16+(index&15)) << (index/16 - 1 + shift)
	case index < 32:
		return int64((index + 3) >> 2)
	case index < 48:
		return int64((17 + (index & 15)) >> 1)
	default:
		return int64(16+(index&15)) << (index/16 - 3)
	}
}

type tileQuantizer struct {
	values  [16]quantValues
	count   int
	reuseLP bool
}

func readTileQuantizer(r *bitReader, p planeHeader, band int, previous tileQuantizer) tileQuantizer {
	if p.uniform[band] {
		q := tileQuantizer{count: 1}
		q.values[0] = p.quant[band]
		return q
	}
	q := tileQuantizer{count: 1}
	if band > 0 {
		if r.bit() {
			previous.reuseLP = band == 2
			return previous
		}
		q.count = int(r.read(4)) + 1
	}
	for i := 0; i < q.count; i++ {
		q.values[i] = readQuantizer(r, p, band)
	}
	return q
}

func (q *tileQuantizer) readIndex(r *bitReader) int {
	if q.count <= 1 || q.reuseLP || !r.bit() {
		return 0
	}
	bits := 4
	switch {
	case q.count < 4:
		bits = 1
	case q.count < 6:
		bits = 2
	case q.count < 10:
		bits = 3
	}
	idx := int(r.read(bits)) + 1
	if idx >= q.count {
		if r.err == nil {
			r.err = errors.New("invalid JPEG XR macroblock quantizer index")
		}
		return 0
	}
	return idx
}
