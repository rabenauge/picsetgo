package bntx

import (
	"encoding/binary"
	"math/bits"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/tegra"
)

// Version 4 places the texture table after a 320-byte runtime memory pool.
// The string pool includes a dictionary with a root and one texture name.
const (
	textureTable = 0x198
	stringPool   = textureTable + 8
	nameOffset   = stringPool + 24
	pageSize     = 4096
)

type textureFile struct {
	header, relocations []byte
	levels              []tegra.Layout
	padding             int
}

func align(n, alignment int) int { return (n + alignment - 1) &^ (alignment - 1) }

// Plan every pointer before writing so even a non-seekable writer can
// receive the container in one pass. Each level ends on a GOB boundary.
func planTexture(width, height int, name string, count int, srgb bool) (textureFile, error) {
	dict := align(nameOffset+len(name)+3, 8)
	info := dict + 40
	mipTable := info + 0x2a0
	start := align(mipTable+8*count+16, pageSize)
	dataBlock := start - 16
	heightLog2 := uint32(min(4, bits.Len(uint(max(1, height/8)-1))))
	f := textureFile{header: make([]byte, start), levels: make([]tegra.Layout, count)}
	h := f.header
	le := binary.LittleEndian
	pos := start
	for i := range f.levels {
		rows := int64(max(1, height>>i))
		s := tegra.BlockLayout(int64(max(1, width>>i))*4, rows, i, heightLog2)
		f.levels[i] = s
		le.PutUint64(h[mipTable+8*i:], uint64(pos))
		stacks := (rows + 8*s.BlockHeight - 1) / (8 * s.BlockHeight)
		var err error
		pos, err = imagelimit.Add(pos, int(stacks*s.BlockHeight*s.GOBs*512))
		if err != nil {
			return textureFile{}, err
		}
	}
	reloc := align(pos, pageSize)
	f.padding = reloc - pos
	f.relocations = relocationTable(reloc, dataBlock, dict, info, mipTable, count)
	fileSize, err := imagelimit.Add(reloc, len(f.relocations))
	if err != nil {
		return textureFile{}, err
	}

	copy(h, "BNTX")
	le.PutUint32(h[8:], 0x40000)
	le.PutUint16(h[12:], 0xfeff)
	h[14], h[15] = 12, 64
	le.PutUint32(h[16:], nameOffset+2)
	le.PutUint16(h[22:], stringPool)
	le.PutUint32(h[24:], uint32(reloc))
	le.PutUint32(h[28:], uint32(fileSize))
	copy(h[32:], "NX  ")
	le.PutUint32(h[36:], 1)
	le.PutUint64(h[40:], textureTable)
	le.PutUint64(h[48:], uint64(dataBlock))
	le.PutUint64(h[56:], uint64(dict))
	le.PutUint64(h[64:], 0x58)
	le.PutUint64(h[textureTable:], uint64(info))

	block := func(offset, end int, magic string) {
		copy(h[offset:], magic)
		if magic != "BRTD" {
			le.PutUint32(h[offset+4:], uint32(end-offset))
		}
		le.PutUint64(h[offset+8:], uint64(end-offset))
	}
	block(stringPool, info, "_STR")
	le.PutUint32(h[stringPool+16:], 1)
	le.PutUint16(h[nameOffset:], uint16(len(name)))
	copy(h[nameOffset+2:], name)
	// In the single-key Patricia trie, the first set bit from the right
	// distinguishes the key from the empty root string.
	d := h[dict:]
	copy(d, "_DIC")
	le.PutUint32(d[4:], 1)
	le.PutUint32(d[8:], 0xffffffff)
	le.PutUint16(d[12:], 1)
	le.PutUint64(d[16:], stringPool+20)
	le.PutUint32(d[24:], uint32(bits.TrailingZeros8(name[len(name)-1])))
	le.PutUint16(d[30:], 1)
	le.PutUint64(d[32:], nameOffset)

	block(info, dataBlock, "BRTI")
	t := h[info:]
	t[16], t[17] = 1, 2 // Packaged layout, two-dimensional storage.
	le.PutUint16(t[22:], uint16(count))
	le.PutUint16(t[24:], 1)
	format := uint32(0x0b01)
	if srgb {
		format = 0x0b06
	}
	le.PutUint32(t[28:], format)
	le.PutUint32(t[32:], 0x21)
	le.PutUint32(t[36:], uint32(width))
	le.PutUint32(t[40:], uint32(height))
	le.PutUint32(t[44:], 1)
	le.PutUint32(t[48:], 1)
	le.PutUint32(t[52:], heightLog2)
	le.PutUint32(t[80:], uint32(pos-start))
	le.PutUint32(t[84:], 512)
	le.PutUint32(t[88:], 0x05040302)
	t[92] = 1 // 2D
	le.PutUint64(t[96:], nameOffset)
	le.PutUint64(t[104:], 0x20)
	le.PutUint64(t[112:], uint64(mipTable))
	le.PutUint64(t[128:], uint64(info+0xa0))
	le.PutUint64(t[136:], uint64(info+0x1a0))
	block(dataBlock, reloc, "BRTD")
	return f, nil
}

// Relocation entries describe runs of absolute pointers. Group them by
// target section, first runtime objects and strings, then texture data.
func relocationTable(offset, dataBlock, dict, info, mipTable, levels int) []byte {
	le := binary.LittleEndian
	r := make([]byte, 0x40)
	copy(r, "_RLT")
	le.PutUint32(r[4:], uint32(offset))
	le.PutUint32(r[8:], 2)
	entry := func(pos int, chunks uint16, words, gap byte) {
		r = le.AppendUint32(r, uint32(pos))
		r = le.AppendUint16(r, chunks)
		r = append(r, words, gap)
	}
	entry(0x28, 1, 1, 0)
	entry(0x38, 1, 2, 0)
	entry(textureTable, 1, 1, 0)
	entry(dict+16, 2, 1, 1)
	entry(info+0x60, 1, 3, 0)
	entry(info+0x80, 1, 2, 0)
	first := (len(r) - 0x40) / 8
	entry(0x30, 1, 1, 0)
	entry(mipTable, 1, byte(levels), 0)
	le.PutUint32(r[0x1c:], uint32(dataBlock))
	le.PutUint32(r[0x24:], uint32(first))
	le.PutUint32(r[0x30:], uint32(dataBlock))
	le.PutUint32(r[0x34:], uint32(offset-dataBlock))
	le.PutUint32(r[0x38:], uint32(first))
	le.PutUint32(r[0x3c:], uint32((len(r)-0x40)/8-first))
	return r
}
