// ETC1S entropy decoding adapted for Go from the Basis Universal transcoder.
// Copyright (C) 2019-2026 Binomial LLC. Licensed under Apache-2.0.
// See LICENSE and NOTICE in this directory.

package basiscodec

import (
	"errors"
	"io"
)

// ETC1S packs integer fields least significant bit first. Huffman codes appear
// in canonical order, with the most significant code bit transmitted first.
type etcBits struct {
	data []byte
	buf  uint32
	n    uint
	err  error
}

func (r *etcBits) read(n uint) int {
	for r.n < n {
		if len(r.data) == 0 {
			r.err = io.ErrUnexpectedEOF
			return 0
		}
		r.buf |= uint32(r.data[0]) << r.n
		r.data = r.data[1:]
		r.n += 8
	}
	v := r.buf & (1<<n - 1)
	r.buf >>= n
	r.n -= n
	return int(v)
}

// A VLC carries n payload bits and a continuation bit per group.
func (r *etcBits) vlc(n uint, limit int) int {
	var value uint64
	for shift := uint(0); shift < 32; shift += n {
		group := r.read(n + 1)
		value |= uint64(group&(1<<n-1)) << shift
		if value > uint64(limit) || r.err != nil {
			break
		}
		if group>>n == 0 {
			return int(value)
		}
	}
	r.err = errors.New("invalid ETC1S variable-length count")
	return 0
}

type etcHuffman struct {
	count       [17]int
	firstCode   [17]int
	firstSymbol [17]int
	symbols     []uint16
	maxBits     int
}

var errETCTable = errors.New("invalid ETC1S Huffman table")

func (r *etcBits) buildHuffman(t *etcHuffman, lengths []byte) *etcHuffman {
	for _, n := range lengths {
		if n > 16 {
			r.err = errETCTable
			return nil
		}
		if n > 0 {
			t.count[n]++
			t.maxBits = max(t.maxBits, int(n))
		}
	}
	code, used := 0, 0
	for n := 1; n <= t.maxBits; n++ {
		code <<= 1
		t.firstCode[n], t.firstSymbol[n] = code, used
		code += t.count[n]
		used += t.count[n]
	}
	// A single used symbol has an incomplete tree by construction.
	if used == 0 || (code != 1<<t.maxBits && used != 1) {
		r.err = errETCTable
		return nil
	}
	t.symbols = make([]uint16, used)
	next := t.firstSymbol
	for sym, n := range lengths {
		if n != 0 {
			t.symbols[next[n]] = uint16(sym)
			next[n]++
		}
	}
	return t
}

func (r *etcBits) symbol(t *etcHuffman) int {
	if t == nil {
		r.err = errETCTable
		return 0
	}
	code := 0
	for n := 1; n <= t.maxBits; n++ {
		code = code<<1 | r.read(1)
		offset := code - t.firstCode[n]
		if offset >= 0 && offset < t.count[n] {
			return int(t.symbols[t.firstSymbol[n]+offset])
		}
	}
	r.err = errETCTable
	return 0
}

var etcLengthOrder = [...]byte{17, 18, 19, 20, 0, 8, 7, 9, 6, 10, 5, 11, 4, 12, 3, 13, 2, 14, 1, 15, 16}

func (r *etcBits) table() *etcHuffman {
	count := r.read(14)
	if count == 0 {
		return nil
	}
	n := r.read(5)
	if n == 0 || n > len(etcLengthOrder) {
		r.err = errETCTable
		return nil
	}
	var prefix [len(etcLengthOrder)]byte
	for _, sym := range etcLengthOrder[:n] {
		prefix[sym] = byte(r.read(3))
	}
	// Keep the temporary length table on the stack. Only the final
	// symbol table needs to outlive this call.
	lengthTable := r.buildHuffman(&etcHuffman{}, prefix[:])
	lengths := make([]byte, count)
	for pos := 0; pos < count && r.err == nil; {
		sym := r.symbol(lengthTable)
		if sym <= 16 {
			lengths[pos] = byte(sym)
			pos++
			continue
		}
		// 17,18 encode runs of zeroes. 19,20 repeat the last nonzero length.
		runIndex := sym - 17
		minimum := [...]int{3, 11, 3, 7}
		extraBits := [...]uint{3, 7, 2, 7}
		run := minimum[runIndex] + r.read(extraBits[runIndex])
		if run > count-pos {
			r.err = errETCTable
			return nil
		}
		if sym >= 19 {
			if pos == 0 || lengths[pos-1] == 0 {
				r.err = errETCTable
				return nil
			}
			for i := range run {
				lengths[pos+i] = lengths[pos-1]
			}
		}
		pos += run
	}
	if r.err != nil {
		return nil
	}
	return r.buildHuffman(&etcHuffman{}, lengths)
}

func (r *etcBits) requiredTable() *etcHuffman {
	t := r.table()
	if t == nil && r.err == nil {
		r.err = errETCTable
	}
	return t
}
