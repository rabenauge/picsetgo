package iff

import (
	"encoding/binary"
	"errors"
	"fmt"
	"image/color"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

type paletteChanges struct {
	lines     []paletteChangeLine
	slicedHAM bool // each table covers two raster lines in interlace mode
}

type paletteChangeLine struct {
	line    int
	changes []registerChange
}

type registerChange struct {
	register uint16
	color    color.NRGBA
}

// PCHG stores a longword-aligned line mask followed by records for its set
// bits. StartLine is signed because register changes may precede the image.
func parsePCHG(chunk []byte) (*paletteChanges, error) {
	if len(chunk) < 20 {
		return nil, errors.New("truncated PCHG header")
	}
	be := binary.BigEndian
	compression, flags := be.Uint16(chunk), be.Uint16(chunk[2:])
	start := int(int16(be.Uint16(chunk[4:])))
	lineCount, changedLines := int(be.Uint16(chunk[6:])), int(be.Uint16(chunk[8:]))
	minReg, maxReg := be.Uint16(chunk[10:]), be.Uint16(chunk[12:])
	maxChanges := int(be.Uint16(chunk[14:]))
	totalChanges := int64(be.Uint32(chunk[16:]))

	var recordSize int
	switch flags & 3 {
	case 1:
		recordSize = 2
	case 2:
		recordSize = 6
	default:
		return nil, fmt.Errorf("invalid PCHG record format flags %#x", flags)
	}
	maskSize := (lineCount + 31) / 32 * 4
	dataSize := int64(maskSize+2*changedLines) + totalChanges*int64(recordSize)
	if changedLines > lineCount || totalChanges > int64(changedLines)*int64(maxChanges) {
		return nil, errors.New("inconsistent PCHG change counts")
	}
	// Each decoded registerChange takes six bytes, even for packed RGB444.
	if dataSize > imagelimit.MaxBytes || totalChanges*6 > imagelimit.MaxBytes {
		return nil, errors.New("PCHG change data exceeds decoded byte limit")
	}
	data := chunk[20:]
	switch compression {
	case 0:
		if len(data) != int(dataSize) {
			return nil, errors.New("PCHG data size does not match change counts")
		}
	case 1:
		var err error
		data, err = decompressPCHG(data, int(dataSize))
		if err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("unsupported PCHG compression %d", compression)
	}

	mask, data := data[:maskSize], data[maskSize:]
	result := &paletteChanges{lines: make([]paletteChangeLine, 0, changedLines)}
	for i := 0; i < lineCount; i++ {
		if mask[i/8]&(0x80>>uint(i%8)) == 0 {
			continue
		}
		if len(result.lines) >= changedLines || len(data) < 2 {
			return nil, errors.New("PCHG line mask exceeds available records")
		}
		firstBank := int(data[0])
		count := int(be.Uint16(data))
		if recordSize == 2 {
			count = firstBank + int(data[1])
		}
		data = data[2:]
		if count > maxChanges || count > len(data)/recordSize || int64(count) > totalChanges {
			return nil, fmt.Errorf("invalid PCHG change count on line %d", start+i)
		}
		changes := make([]registerChange, count)
		for j := range changes {
			word := be.Uint16(data)
			var change registerChange
			if recordSize == 2 {
				change.register = word >> 12
				if j >= firstBank {
					change.register += 16
				}
				change.color = rgb444(word)
			} else {
				change.register = word
				// The on-disk order is alpha, red, blue, green.
				change.color = color.NRGBA{R: data[3], G: data[5], B: data[4], A: 255}
				if flags&4 != 0 {
					change.color.A = data[2]
				}
			}
			if change.register < minReg || change.register > maxReg {
				return nil, fmt.Errorf("PCHG register %d outside declared range", change.register)
			}
			changes[j] = change
			data = data[recordSize:]
		}
		totalChanges -= int64(count)
		result.lines = append(result.lines, paletteChangeLine{line: start + i, changes: changes})
	}
	if len(result.lines) != changedLines || totalChanges != 0 {
		return nil, errors.New("PCHG records do not match change counts")
	}
	return result, nil
}

func decompressPCHG(data []byte, size int) ([]byte, error) {
	if len(data) < 8 || binary.BigEndian.Uint32(data[4:]) != uint32(size) {
		return nil, errors.New("invalid PCHG compression header")
	}
	treeSize := binary.BigEndian.Uint32(data)
	data = data[8:]
	if treeSize < 2 || treeSize > 1022 || treeSize%2 != 0 || uint64(treeSize) > uint64(len(data)) {
		return nil, errors.New("invalid PCHG Huffman tree size")
	}
	tree, codes := data[:treeSize], data[treeSize:]
	if len(codes)%4 != 0 || int64(size) > int64(len(codes))*8 || (size == 0 && len(codes) != 0) {
		return nil, errors.New("invalid PCHG Huffman bitstream length")
	}
	out := make([]byte, 0, size)
	root := len(tree) - 2
	node := root
	for i, packed := range codes {
		for bit := byte(0x80); bit != 0; bit >>= 1 {
			// A zero bit descends to the adjacent word. A one bit
			// either supplies a literal or follows a backward byte offset.
			left := packed&bit == 0
			if left {
				node -= 2
				if node < 0 {
					return nil, errors.New("PCHG Huffman left branch outside tree")
				}
			}
			word := int(int16(binary.BigEndian.Uint16(tree[node:])))
			if left && word < 0x100 {
				continue
			}
			if word < 0 {
				node += word
				if node < 0 || node%2 != 0 {
					return nil, errors.New("invalid PCHG Huffman offset")
				}
				continue
			}
			if word >= 0x200 || (!left && word >= 0x100) {
				return nil, errors.New("invalid PCHG Huffman literal")
			}
			out = append(out, byte(word))
			if len(out) == size {
				if i/4+1 != len(codes)/4 {
					return nil, errors.New("trailing PCHG Huffman data")
				}
				return out, nil
			}
			node = root
		}
	}
	if len(out) != size {
		return nil, errors.New("truncated PCHG Huffman data")
	}
	return out, nil
}
