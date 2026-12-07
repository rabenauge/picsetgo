package atarist

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"testing"
)

func benchmarkRaster() Raster {
	r := Raster{ModeID: "st-low", Width: 320, Height: 200, Indices: make([]byte, 320*200)}
	for i := range r.Indices {
		r.Indices[i] = byte((i/7 + i/320) % 16)
	}
	return r
}

func BenchmarkNativeEncoding(b *testing.B) {
	r := benchmarkRaster()
	for _, format := range []string{"atari-st.degas-compressed", "atari-st.degas", "atari-st.neochrome", "atari-st.raw-planar"} {
		b.Run(format, func(b *testing.B) {
			b.ReportAllocs()
			b.RunParallel(func(pb *testing.PB) {
				for pb.Next() {
					if _, err := EncodeContext(context.Background(), io.Discard, r, format, EncodeOptions{}); err != nil {
						b.Error(err)
						return
					}
				}
			})
		})
	}
}

func TestConcurrentNativeEncodes(t *testing.T) {
	for worker := range 6 {
		t.Run(fmt.Sprint(worker), func(t *testing.T) {
			t.Parallel()
			r := Raster{ModeID: "st-low", Width: 320, Height: 200, Indices: bytes.Repeat([]byte{byte(worker%2) * 15}, 320*200)}
			screenByte := byte(worker%2) * 255
			screen := bytes.Repeat([]byte{screenByte}, 32000)
			for _, format := range []string{"atari-st.degas-compressed", "atari-st.neochrome", "atari-st.degas", "atari-st.raw-planar"} {
				var want []byte
				switch format {
				case "atari-st.degas-compressed":
					want = make([]byte, 34)
					want[0] = 0x80
					want = append(want, bytes.Repeat([]byte{0xd9, screenByte}, 800)...)
				case "atari-st.neochrome":
					want = append(make([]byte, 128), screen...)
				case "atari-st.degas":
					want = append(make([]byte, 34), screen...)
				default:
					want = screen
				}
				var buf bytes.Buffer
				if _, err := EncodeContext(context.Background(), &buf, r, format, EncodeOptions{}); err != nil {
					t.Fatal(err)
				}
				if !bytes.Equal(buf.Bytes(), want) {
					t.Fatalf("%s returned the wrong screen or header", format)
				}
			}
		})
	}
}
