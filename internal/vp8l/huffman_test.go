package vp8l

import "testing"

func TestGreenPrefixes(t *testing.T) {
	// A complete tree spanning short codes, the wider table and its
	// fallback. Use large cache symbols to check all twelve symbol bits.
	lengths := make([]byte, 2328)
	for i := range 14 {
		lengths[2300+i] = byte(i + 1)
	}
	lengths[2326], lengths[2327] = 15, 15
	var h hTree
	if err := h.build(lengths); err != nil {
		t.Fatal(err)
	}
	var table greenTable
	table.build(&h)
	for word := range 1 << 15 {
		d := decoder{bits: uint64(word), nBits: 15}
		symbol, err := h.next(&d)
		if err != nil {
			t.Fatal(err)
		}
		n := 15 - d.nBits
		entry := table[word&(len(table)-1)]
		if n > greenBits {
			if entry != 0 {
				t.Fatal("accepted unresolved prefix")
			}
		} else if uint32(entry>>4) != symbol || uint32(entry&15) != n+1 {
			t.Fatalf("word %x: entry %x for symbol %d in %d bits", word, entry, symbol, n)
		}
	}
}

func TestSingleSymbolConsumesNoBits(t *testing.T) {
	var h hTree
	if err := h.build([]byte{0, 0, 1}); err != nil {
		t.Fatal(err)
	}
	d := decoder{}
	if symbol, err := h.next(&d); err != nil || symbol != 2 || d.nBits != 0 {
		t.Fatalf("single symbol %d with %d bits left: %v", symbol, d.nBits, err)
	}
}

func TestCanonicalCodes(t *testing.T) {
	// The symbols receive 110, unused, 0, 111 and 10. The next bit
	// to read is stored at the low end of the bit buffer.
	var h hTree
	if err := h.build([]byte{3, 0, 1, 3, 2}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ word, length, symbol uint32 }{
		{0b011, 3, 0}, {0, 1, 2}, {0b111, 3, 3}, {0b01, 2, 4},
	} {
		d := decoder{bits: uint64(tc.word), nBits: lutSize}
		got, err := h.next(&d)
		if err != nil || got != tc.symbol || d.nBits != lutSize-tc.length {
			t.Errorf("word %b: symbol %d, %d bits left, %v", tc.word, got, d.nBits, err)
		}
	}
}

func TestInvalidCodeLengths(t *testing.T) {
	for _, lengths := range [][]byte{nil, {0, 0}, {1, 1, 2}, {1, 2, 2, 2}, {2, 2}, {16}, {255}} {
		var h hTree
		if err := h.build(lengths); err != errInvalidHuffmanTree {
			t.Errorf("lengths %v: %v", lengths, err)
		}
	}
}
