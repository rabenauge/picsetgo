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
