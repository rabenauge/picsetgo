package iffdata

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"image/color"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

type PaletteChanges struct {
	Lines     []PaletteChangeLine
	SlicedHAM bool // each table covers two raster lines in interlace mode
}

type PaletteChangeLine struct {
	Line    int
	Changes []RegisterChange
}

type RegisterChange struct {
	Register uint16
	Color    color.NRGBA
}

// PCHG stores a longword-aligned line mask followed by records for its set
// bits. StartLine is signed because register changes may precede the image.
func ParsePCHG(ctx context.Context, chunk []byte) (*PaletteChanges, error) {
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
	// Each decoded RegisterChange takes six bytes, even for packed RGB444.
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
		data, err = decompressPCHG(ctx, data, int(dataSize))
		if err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("unsupported PCHG compression %d", compression)
	}

	mask, data := data[:maskSize], data[maskSize:]
	result := &PaletteChanges{Lines: make([]PaletteChangeLine, 0, changedLines)}
	for i := 0; i < lineCount; i++ {
		if mask[i/8]&(0x80>>uint(i%8)) == 0 {
			continue
		}
		if len(result.Lines) >= changedLines || len(data) < 2 {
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
		changes := make([]RegisterChange, count)
		for j := range changes {
			word := be.Uint16(data)
			var change RegisterChange
			if recordSize == 2 {
				change.Register = word >> 12
				if j >= firstBank {
					change.Register += 16
				}
				change.Color = rgb444(word)
			} else {
				change.Register = word
				// The on-disk order is alpha, red, blue, green.
				change.Color = color.NRGBA{R: data[3], G: data[5], B: data[4], A: 255}
				if flags&4 != 0 {
					change.Color.A = data[2]
				}
			}
			if change.Register < minReg || change.Register > maxReg {
				return nil, fmt.Errorf("PCHG register %d outside declared range", change.Register)
			}
			changes[j] = change
			data = data[recordSize:]
		}
		totalChanges -= int64(count)
		result.Lines = append(result.Lines, PaletteChangeLine{Line: start + i, Changes: changes})
	}
	if len(result.Lines) != changedLines || totalChanges != 0 {
		return nil, errors.New("PCHG records do not match change counts")
	}
	return result, nil
}

func decompressPCHG(ctx context.Context, data []byte, size int) ([]byte, error) {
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
		if i%4096 == 0 && ctx.Err() != nil {
			return nil, ctx.Err()
		}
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

// CTBL stores sixteen RGB444 registers per raster line. SHAM version zero
// prefixes the table with a version word and reserves register zero for black.
func ParseScanlineTable(id string, data []byte, height int) (*PaletteChanges, error) {
	sham := id == "SHAM"
	if sham {
		if len(data) < 2 {
			return nil, errors.New("truncated SHAM version")
		}
		if version := binary.BigEndian.Uint16(data); version != 0 {
			return nil, fmt.Errorf("unsupported SHAM version %d", version)
		}
		data = data[2:]
	}
	const rowBytes = 16 * 2
	if len(data) == 0 || len(data)%rowBytes != 0 {
		return nil, fmt.Errorf("%s requires complete 16-color palette rows", id)
	}
	rows := min(height, len(data)/rowBytes)
	lines := make([]PaletteChangeLine, rows)
	entries := make([]RegisterChange, 16*rows)
	for y := range rows {
		pal := entries[16*y:][:16]
		for i := range pal {
			rgb := binary.BigEndian.Uint16(data)
			data = data[2:]
			if sham && i == 0 {
				rgb = 0
			}
			pal[i] = RegisterChange{Register: uint16(i), Color: rgb444(rgb)}
		}
		lines[y] = PaletteChangeLine{Line: y, Changes: pal}
	}
	return &PaletteChanges{Lines: lines, SlicedHAM: sham}, nil
}

func rgb444(word uint16) color.NRGBA {
	return color.NRGBA{R: byte(word>>8&15) * 17, G: byte(word>>4&15) * 17, B: byte(word&15) * 17, A: 255}
}
