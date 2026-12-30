package benchmarks

import (
	"bytes"
	"io"
	"testing"

	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/all"
	"github.com/rabenauge/picsetgo/metadata/xmp"
)

// Use ordinary converter inputs so metadata and pixel benchmarks see the
// same layouts. Add real fields before timing an edit or a cleanup.
func BenchmarkMetadata(b *testing.B) {
	ctx := b.Context()
	r, err := all.NewRegistry()
	if err != nil {
		b.Fatal(err)
	}
	for _, s := range samples {
		switch s.name {
		case "jpeg-q85", "png-photo", "tiff-16bit", "webp-lossless", "cameraraw-nef", "ilbm-24bit":
		default:
			continue
		}
		b.Run(s.name, func(b *testing.B) {
			data := s.input(b)
			key, err := all.Detect(ctx, bytes.NewReader(data), int64(len(data)))
			if err != nil {
				b.Fatal(err)
			}
			caps, err := r.Capabilities(key)
			if err != nil {
				b.Fatal(err)
			}
			if caps.CanWrite {
				var buf bytes.Buffer
				fields := metadata.Patch{
					{Field: metadata.Title, Op: metadata.Set, Values: []string{"Harbor"}},
					{Field: metadata.Authors, Op: metadata.Set, Values: []string{"A. Example"}},
					{Field: metadata.Comments, Op: metadata.Set, Values: []string{"Draft"}},
				}
				if err := r.Update(ctx, key, bytes.NewReader(data), &buf, fields); err != nil {
					b.Fatal(err)
				}
				data = buf.Bytes()
			}
			read := func() (*metadata.Metadata, error) { return r.Read(ctx, key, bytes.NewReader(data)) }
			m, err := read()
			if err != nil {
				b.Fatal(err)
			}
			measure := func(name string, size int, op func() error) {
				b.Run(name, func(b *testing.B) {
					b.ReportAllocs()
					b.SetBytes(int64(size))
					for b.Loop() {
						if err := op(); err != nil {
							b.Fatal(err)
						}
					}
				})
			}
			measure("read", len(data), func() error { _, err := read(); return err })
			if !caps.CanWrite {
				return
			}
			p := metadata.Patch{{Field: metadata.Title, Op: metadata.Set, Values: []string{"New title"}}}
			measure("rewrite", len(data), func() error { return r.Update(ctx, key, bytes.NewReader(data), io.Discard, p) })
			measure("sanitize", len(data), func() error {
				return r.Sanitize(ctx, key, bytes.NewReader(data), io.Discard, metadata.RemovePersonalData)
			})
			packet, err := xmp.Export(m)
			if err != nil {
				b.Fatal(err)
			}
			measure("xmp", len(packet), func() error { _, err := xmp.Parse(packet); return err })
		})
	}
}
