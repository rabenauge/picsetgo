package tiff_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/tiff"
	imagetiff "golang.org/x/image/tiff"
)

// Both fixtures were written by libtiff 4.7. Each has three grayscale pages,
// private ASCII tag 65001 and Deflate-compressed pixels. Classic TIFF uses
// three-row strips; the big-endian BigTIFF uses 16x16 tiles.
func file(t testing.TB, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name + ".tif")
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestRegistryPageRoundTrip(t *testing.T) {
	for _, tc := range []struct {
		name, variant string
		header        int
	}{{"classic-le", "TIFF", 8}, {"big-be", "BigTIFF", 16}} {
		t.Run(tc.name, func(t *testing.T) {
			orig := file(t, tc.name)
			var r metadata.Registry
			if err := r.Register(tiff.Adapter{Page: 1}); err != nil {
				t.Fatal(err)
			}
			m, err := r.Read(t.Context(), "tiff", bytes.NewReader(orig))
			if err != nil {
				t.Fatal(err)
			}
			if m.Format != "tiff" || m.Variant != tc.variant || m.Width != 20 || m.Height != 8 ||
				m.PageCount != 3 || m.PageIndex == nil || *m.PageIndex != 1 ||
				!slices.Equal(m.Fields[metadata.Authors], []string{"editor"}) ||
				!slices.Equal(m.Fields[metadata.Description], []string{"caption 1"}) || len(m.Warnings) == 0 {
				t.Fatal(m)
			}
			var dst bytes.Buffer
			if err := r.Update(t.Context(), "tiff", bytes.NewReader(orig), &dst, nil); err != nil || !bytes.Equal(dst.Bytes(), orig) {
				t.Fatal("empty patch", err)
			}
			dst.Reset()
			p := metadata.Patch{
				{Op: metadata.Set, Field: metadata.Authors, Values: []string{"Ada"}},
				{Op: metadata.Set, Field: metadata.Title, Values: []string{"Köln & 東京"}},
				{Op: metadata.Add, Field: metadata.Keywords, Values: []string{"lost"}},
				{Op: metadata.Remove, Field: metadata.Keywords},
				{Op: metadata.Add, Field: metadata.Keywords, Values: []string{"one", "two"}},
			}
			if err := r.Update(t.Context(), "tiff", bytes.NewReader(orig), &dst, p); err != nil {
				t.Fatal(err)
			}
			b := dst.Bytes()
			if len(b) <= len(orig) || !bytes.Equal(b[tc.header:len(orig)], orig[tc.header:]) {
				t.Fatal("original TIFF body or offsets changed")
			}
			for i := 0; i < 3; i++ {
				a := tiff.Adapter{Page: i}
				out, err := a.Read(t.Context(), bytes.NewReader(b))
				if err != nil || out.PageCount != 3 || out.Width != 19+i || out.Height != 7+i {
					t.Fatal(i, out, err)
				}
				if i != 1 {
					if _, ok := out.Fields[metadata.Title]; ok || !slices.Equal(out.Fields[metadata.Authors], []string{"camera"}) {
						t.Fatalf("page %d changed: %+v", i, out)
					}
					continue
				}
				if !slices.Equal(out.Fields[metadata.Title], p[1].Values) || !slices.Equal(out.Fields[metadata.Authors], p[0].Values) ||
					!slices.Equal(out.Fields[metadata.Keywords], p[4].Values) || len(out.Warnings) != 0 {
					t.Fatal(out)
				}
			}
		})
	}
}

func TestNativeTIFFSetEmptyRemoveAndRetry(t *testing.T) {
	b := file(t, "classic-le")
	a := tiff.Adapter{NewFieldStandard: "TIFF"}
	p := metadata.Patch{{Op: metadata.Set, Field: metadata.Software, Values: []string{""}}}
	apply := func(src []byte, patch metadata.Patch) []byte {
		t.Helper()
		var buf bytes.Buffer
		if err := a.Rewrite(t.Context(), bytes.NewReader(src), &buf, patch); err != nil {
			t.Fatal(err)
		}
		return buf.Bytes()
	}
	first := apply(b, p)
	m, err := a.Read(t.Context(), bytes.NewReader(first))
	if err != nil || !slices.Equal(m.Fields[metadata.Software], []string{""}) {
		t.Fatal(m, err)
	}
	if second := apply(first, p); !bytes.Equal(second, first) {
		t.Fatal("identical native edit grew the file")
	}
	removed := apply(first, metadata.Patch{{Op: metadata.Remove, Field: metadata.Software}})
	m, err = a.Read(t.Context(), bytes.NewReader(removed))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := m.Fields[metadata.Software]; ok {
		t.Fatal(m.Fields)
	}
	before, err := imagetiff.Decode(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	after, err := imagetiff.Decode(bytes.NewReader(removed))
	if err != nil {
		t.Fatal(err)
	}
	if before.Bounds() != after.Bounds() {
		t.Fatal("dimensions changed")
	}
	for y := before.Bounds().Min.Y; y < before.Bounds().Max.Y; y++ {
		for x := before.Bounds().Min.X; x < before.Bounds().Max.X; x++ {
			if before.At(x, y) != after.At(x, y) {
				t.Fatalf("pixel at (%d,%d) changed", x, y)
			}
		}
	}
}

func TestTIFFValidationBeforeWrite(t *testing.T) {
	b := file(t, "classic-le")
	p := metadata.Patch{{Op: metadata.Set, Field: metadata.Description, Values: []string{"caption"}}}
	frame := 0
	for _, tc := range []struct {
		a    tiff.Adapter
		p    metadata.Patch
		want error
	}{
		{tiff.Adapter{Page: 3}, p, tiff.ErrPageOutOfRange},
		{tiff.Adapter{Page: -1}, p, tiff.ErrPageOutOfRange},
		{tiff.Adapter{NewFieldStandard: "other"}, p, metadata.ErrUnsupported},
		{tiff.Adapter{}, metadata.Patch{{Op: metadata.Set, Field: metadata.Authors, Frame: &frame, Values: []string{"Ada"}}}, metadata.ErrUnsupported},
		{tiff.Adapter{}, metadata.Patch{{Op: metadata.Set, Field: metadata.Authors, Values: []string{"mé"}}}, metadata.ErrUnsupported},
		{tiff.Adapter{}, metadata.Patch{{Op: metadata.Set, Field: metadata.Title, Values: []string{strings.Repeat("x", 16<<20+1)}}}, metadata.ErrInvalidPatch},
	} {
		var out bytes.Buffer
		if err := tc.a.Rewrite(t.Context(), bytes.NewReader(b), &out, tc.p); !errors.Is(err, tc.want) || out.Len() != 0 {
			t.Fatal(err, tc.want)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := (tiff.Adapter{}).Rewrite(ctx, bytes.NewReader(b), io.Discard, p); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func FuzzTIFFNoop(f *testing.F) {
	for _, name := range []string{"classic-le", "big-be"} {
		f.Add(file(f, name))
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		if len(b) > 1<<20 {
			t.Skip()
		}
		a := tiff.Adapter{}
		if _, err := a.Read(t.Context(), bytes.NewReader(b)); err != nil {
			return
		}
		var out bytes.Buffer
		if err := a.Rewrite(t.Context(), bytes.NewReader(b), &out, nil); err != nil || !bytes.Equal(out.Bytes(), b) {
			t.Fatal("empty TIFF patch", err)
		}
	})
}

func TestPrivacyAllPages(t *testing.T) {
	for _, name := range []string{"classic-le", "big-be"} {
		orig := file(t, name)
		var r metadata.Registry
		if err := r.Register(tiff.Adapter{}); err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		if err := r.Sanitize(t.Context(), "tiff", bytes.NewReader(orig), &out, metadata.RemovePersonalData); err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(out.Bytes(), []byte("camera")) || bytes.Contains(out.Bytes(), []byte("editor")) {
			t.Fatal("author bytes survived")
		}
		for page := 0; page < 3; page++ {
			m, err := (tiff.Adapter{Page: page}).Read(t.Context(), bytes.NewReader(out.Bytes()))
			if err != nil || m.PageCount != 3 || m.Width != 19+page || len(m.Fields[metadata.Authors]) != 0 {
				t.Fatal(m, err)
			}
		}
		if name == "classic-le" {
			before, err := imagetiff.Decode(bytes.NewReader(orig))
			if err != nil {
				t.Fatal(err)
			}
			after, err := imagetiff.Decode(bytes.NewReader(out.Bytes()))
			if err != nil {
				t.Fatal(err)
			}
			for y := 0; y < 7; y++ {
				for x := 0; x < 19; x++ {
					if before.At(x, y) != after.At(x, y) {
						t.Fatal("changed pixel")
					}
				}
			}
		}
	}
}

func TestNativePhotoPage(t *testing.T) {
	for _, name := range []string{"classic-le", "big-be"} {
		src := file(t, name)
		a := tiff.Adapter{Page: 1, NewFieldStandard: "TIFF"}
		var out, edited bytes.Buffer
		p := metadata.Patch{{Field: metadata.CameraMake, Op: metadata.Set, Values: []string{"Maker"}}, {Field: metadata.ISO, Op: metadata.Set, Values: []string{"100"}}, {Field: metadata.GPSLatitude, Op: metadata.Set, Values: []string{"-34.125"}}}
		if err := a.Rewrite(t.Context(), bytes.NewReader(src), &out, p); err != nil {
			t.Fatal(name, err)
		}
		if bytes.Contains(out.Bytes(), []byte("GPSLatitude")) || !bytes.Equal(src[16:], out.Bytes()[16:len(src)]) {
			t.Fatal("unexpected TIFF layout")
		}
		a.NewFieldStandard = ""
		if err := a.Rewrite(t.Context(), bytes.NewReader(out.Bytes()), &edited, metadata.Patch{{Field: metadata.ISO, Op: metadata.Set, Values: []string{"200"}}, {Field: metadata.Title, Op: metadata.Set, Values: []string{"mixed"}}}); err != nil {
			t.Fatal(err)
		}
		m, err := a.Read(t.Context(), &edited)
		if err != nil || m.Camera == nil || m.Camera.ISO != 200 || m.Camera.Make != "Maker" || m.GPS == nil || *m.GPS.Latitude != -34.125 || !slices.Equal(m.Fields[metadata.Title], []string{"mixed"}) {
			t.Fatal(name, m, err)
		}
	}
}

func TestNativeTIFFComment(t *testing.T) {
	for _, name := range []string{"classic-le", "big-be"} {
		a := tiff.Adapter{NewFieldStandard: "TIFF"}
		orig := file(t, name)
		var out bytes.Buffer
		p := metadata.Patch{{Field: metadata.Comments, Op: metadata.Set, Values: []string{"Ä😀"}}}
		if err := a.Rewrite(t.Context(), bytes.NewReader(orig), &out, p); err != nil {
			t.Fatal(name, err)
		}
		m, err := a.Read(t.Context(), bytes.NewReader(out.Bytes()))
		if err != nil {
			t.Fatal(err)
		}
		if s := m.SourcesFor(metadata.Comments); len(s) != 1 || s[0].Standard != "EXIF" || s[0].Values[0] != "Ä😀" {
			t.Fatal(name, s)
		}
		var clean bytes.Buffer
		if err := a.Sanitize(t.Context(), &out, &clean, metadata.RemoveComments); err != nil {
			t.Fatal(err)
		}
		m, err = a.Read(t.Context(), &clean)
		if err != nil || len(m.Fields[metadata.Comments]) != 0 {
			t.Fatal(m, err)
		}
	}
}
