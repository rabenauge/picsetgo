package degas

import (
	"bytes"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func BenchmarkCompressedDecode(b *testing.B) {
	planar := make([]byte, screenDataSize)
	for i := range planar {
		planar[i] = byte(i / 5)
	}
	data := makeDegasImage(0, true, nil, packBits(planar))
	b.ReportAllocs()
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			if _, err := picsetgo.Decode(data); err != nil {
				b.Error(err)
				return
			}
		}
	})
}

func TestPackBitsReusesDestination(t *testing.T) {
	encoded := []byte{0xff, 0x42, 3, 0x11, 0x22, 0x33, 0x44}
	dst := make([]byte, 4)
	if n := testing.AllocsPerRun(100, func() {
		if err := unpackPackBits(encoded, dst); err != nil {
			t.Fatal(err)
		}
	}); n != 0 {
		t.Fatalf("PackBits allocated %g times", n)
	}
	if !bytes.Equal(dst, []byte{0x42, 0x42, 0x11, 0x22}) {
		t.Fatalf("final literal: %x", dst)
	}
}
