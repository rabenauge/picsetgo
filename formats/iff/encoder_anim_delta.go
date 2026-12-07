package iff

import (
	"bytes"
	"encoding/binary"
	"math"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

// encodeANIM5Delta encodes replacement bytes against the selected reference
// BODY. The caller handles changes to the mask plane by writing a keyframe.
func encodeANIM5Delta(previous, current []byte, rowBytes, planes, height int) []byte {
	const tableSize = 16 * 4
	size := len(current)
	if len(previous) != size || uint64(size) > math.MaxUint32 ||
		rowBytes <= 0 || planes <= 0 || planes > 16 || height <= 0 || rowBytes > size/planes {
		return nil
	}
	stride := rowBytes * planes
	if size%stride != 0 || size/stride != height {
		return nil
	}
	delta := make([]byte, tableSize)
	for plane := range planes {
		start := plane * rowBytes
		changed := false
		for y := range height {
			i := y*stride + start
			if !bytes.Equal(previous[i:i+rowBytes], current[i:i+rowBytes]) {
				changed = true
				break
			}
		}
		if !changed {
			continue
		}
		binary.BigEndian.PutUint32(delta[4*plane:], uint32(len(delta)))
		for x := range rowBytes {
			i := start + x
			delta = appendANIM5Column(delta, previous[i:], current[i:], stride, height)
			if delta == nil || len(delta) > imagelimit.MaxBytes {
				return nil
			}
		}
	}
	return delta
}

func appendANIM5Column(delta, previous, current []byte, stride, height int) []byte {
	// No operations are needed after the last changed byte in the column.
	for height > 0 && current[(height-1)*stride] == previous[(height-1)*stride] {
		height--
	}
	countOffset := len(delta)
	delta = append(delta, 0)
	for y := 0; y < height; {
		if delta[countOffset] == 255 {
			return appendANIM5LongBlocks(delta[:countOffset], previous, current, stride, height)
		}
		delta[countOffset]++
		i := y * stride
		if previous[i] == current[i] {
			count := 1
			for count < min(127, height-y) && previous[(y+count)*stride] == current[(y+count)*stride] {
				count++
			}
			delta = append(delta, byte(count))
			y += count
			continue
		}
		count := 1
		for count < min(255, height-y) && current[(y+count)*stride] == current[i] {
			count++
		}
		if count >= 3 {
			delta = append(delta, 0, byte(count), current[i])
			y += count
			continue
		}
		// Collect literals up to the next skip or profitable repeat.
		codeOffset := len(delta)
		delta = append(delta, 0)
		end := y + min(127, height-y)
		for ; y < end; y++ {
			i = y * stride
			if current[i] == previous[i] || (height-y >= 3 && current[i] == current[i+stride] && current[i] == current[i+2*stride]) {
				break
			}
			delta = append(delta, current[i])
		}
		delta[codeOffset] = 0x80 | byte(len(delta)-codeOffset-1)
	}
	return delta
}

// Fragmented changes can exhaust the operation count before filling a column.
// Retry using the longest representable block at each row. A literal or skip
// covers up to 127 rows, and a constant run can cover up to 255.
func appendANIM5LongBlocks(delta, previous, current []byte, stride, height int) []byte {
	countOffset := len(delta)
	delta = append(delta, 0)
	for y := 0; y < height; {
		if delta[countOffset] == 255 {
			return nil
		}
		delta[countOffset]++
		i := y * stride
		block := min(127, height-y)
		run := 1
		for run < min(255, height-y) && current[(y+run)*stride] == current[i] {
			run++
		}
		if run >= block && run >= 3 {
			delta = append(delta, 0, byte(run), current[i])
			y += run
			continue
		}
		unchanged := true
		for n := range block {
			if previous[(y+n)*stride] != current[(y+n)*stride] {
				unchanged = false
				break
			}
		}
		if unchanged {
			delta = append(delta, byte(block))
		} else {
			delta = append(delta, 0x80|byte(block))
			for n := range block {
				delta = append(delta, current[(y+n)*stride])
			}
		}
		y += block
	}
	return delta
}
