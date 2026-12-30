package vp8l

import "testing"

func TestGreenPrefixes(t *testing.T) {
	// A complete tree spanning short codes, the wider table and its
	// fallback. Use large cache symbols to check all twelve symbol bits.
	lengths := make([]uint32, 2328)
	for i := range 14 {
		lengths[2300+i] = uint32(i + 1)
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
