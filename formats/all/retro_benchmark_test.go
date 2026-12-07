package all_test

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"testing"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/formats/artstudio"
)

func BenchmarkRetroDecode(b *testing.B) {
	for _, tc := range []struct{ format, path string }{
		{"sixel", ""},
		{"ilbm", "../../testimgs/iff/24.iff"},
		{"degas", "../../testimgs/degas/girl1.pi1"},
		{"koala", "../../testimgs/koala/rabenauge.koa"},
	} {
		b.Run(tc.format, func(b *testing.B) {
			var data []byte
			if tc.path == "" {
				// 32 bands of solid color, 512 columns per repeat.
				data = append([]byte("#1;2;100;0;0"), bytes.Repeat([]byte("!512~-"), 31)...)
				data = append(data, "!512~"...)
			} else {
				var err error
				data, err = os.ReadFile(tc.path)
				if err != nil {
					b.Fatal(err)
				}
			}
			b.ReportAllocs()
			for b.Loop() {
				img, err := picsetgo.Decode(data)
				if err != nil {
					b.Fatal(err)
				}
				if img.Format != tc.format {
					b.Fatalf("decoded %s as %s", tc.format, img.Format)
				}
			}
		})
	}
}

func c64ExportImage(t testing.TB, screen byte) *picsetgo.Image {
	t.Helper()
	data := make([]byte, 9000)
	for i := 0; i < 8000; i++ {
		data[i] = byte(i&0x55) * 3
	}
	for i := 8000; i < len(data); i++ {
		data[i] = screen
	}
	img, err := (artstudio.Decoder{}).Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	return img
}

func BenchmarkNativeC64Export(b *testing.B) {
	img := c64ExportImage(b, 0x12)
	for _, format := range []string{"artstudio", "doodle", "koala"} {
		b.Run(format, func(b *testing.B) {
			b.ReportAllocs()
			b.RunParallel(func(pb *testing.PB) {
				for pb.Next() {
					if err := picsetgo.Encode(io.Discard, img, format, nil); err != nil {
						b.Error(err)
						return
					}
				}
			})
		})
	}
}

func TestConcurrentC64Exports(t *testing.T) {
	black := c64ExportImage(t, 0)
	colored := c64ExportImage(t, 0x12)
	cases := []struct {
		format  string
		length  int
		address byte
	}{
		{"artstudio", 9009, 0x20},
		{"doodle", 9218, 0x5c},
		{"koala", 10003, 0x60},
	}
	for worker := range 6 {
		t.Run(fmt.Sprint(worker), func(t *testing.T) {
			t.Parallel()
			for j := range len(cases) {
				c := cases[(worker+j)%len(cases)]
				// Fill output bytes and code rasters before reusing them for black.
				pattern, err := picsetgo.EncodeBytes(colored, c.format, nil)
				if err != nil {
					t.Fatal(err)
				}
				saved := bytes.Clone(pattern)
				data, err := picsetgo.EncodeBytes(black, c.format, nil)
				if err != nil {
					t.Fatal(err)
				}
				want := make([]byte, c.length)
				want[1] = c.address
				if !bytes.Equal(data, want) || !bytes.Equal(pattern, saved) {
					t.Fatalf("%s outputs share bytes or contain stale data", c.format)
				}
			}
		})
	}
}
