package jpeg420

import "testing"

func TestFillStopsAtMarker(t *testing.T) {
	for i := range 5 {
		data := make([]byte, i)
		for j := range data {
			data[j] = byte(0xfe - j)
		}
		data = append(data, 0xff, 0, 0x12, 0xff, 0xd9, 0x55)
		s := bits{data: data}
		for j := 0; j < i+2; j++ {
			want := byte(0xfe - j)
			if j == i {
				want = 255
			}
			if j == i+1 {
				want = 0x12
			}
			if v := s.take(8); v != int(want) {
				t.Fatalf("offset %d byte %d: %x", i, j, v)
			}
		}
		if s.pos != i+3 || s.n != 0 {
			t.Fatalf("read across marker at %d: %+v", i, s)
		}
		s.take(1)
		if s.n >= 0 {
			t.Fatal("accepted missing bit")
		}
	}
}

func TestReservedHuffmanCode(t *testing.T) {
	// A complete tree would assign the reserved all-ones code.
	for _, count := range []byte{1, 2, 3} {
		var d decoder
		p := make([]byte, 17+int(count))
		p[1] = count
		if d.huffmanTables(p) != (count == 1) {
			t.Errorf("unexpected result for %d one-bit codes", count)
		}
	}
}

func TestIncompleteHuffmanTable(t *testing.T) {
	// Code 0 and the sixteen-bit code 1000... leave unused code space.
	var d decoder
	var p [19]byte
	p[1], p[16], p[17], p[18] = 1, 1, 5, 7
	if !d.huffmanTables(p[:]) {
		t.Fatal("rejected incomplete JPEG table")
	}
	s := bits{data: []byte{0x40, 0, 0, 0}}
	h := &d.tables[0].dc
	if s.symbol(h) != 5 || s.symbol(h) != 7 || s.n != 15 {
		t.Fatal("wrong canonical symbols or bit count")
	}
}
