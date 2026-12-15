package tga_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"slices"
	"testing"

	decoder "github.com/rabenauge/picsetgo/formats/tga"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/tga"
)

func imageFile(compressed bool) []byte {
	header := []byte{3, 0, 2, 0, 0, 0, 0, 0, 0, 0, 0, 0, 2, 0, 2, 0, 32, 0x28}
	data := append(header, 0x80, 0xff, 0) // Binary image ID.
	if compressed {
		data[2] = 10
		// One two-pixel run and a two-pixel literal packet.
		return append(data, 0x81, 1, 2, 3, 200, 1, 4, 5, 6, 150, 7, 8, 9, 0)
	}
	return append(data, 1, 2, 3, 200, 1, 2, 3, 200, 4, 5, 6, 150, 7, 8, 9, 0)
}

func footer(extension, developer int) []byte {
	b := binary.LittleEndian.AppendUint32(nil, uint32(extension))
	b = binary.LittleEndian.AppendUint32(b, uint32(developer))
	return append(b, []byte("TRUEVISION-XFILE.\x00")...)
}

func TestRegistryUpgradesOnFirstEdit(t *testing.T) {
	var r metadata.Registry
	if err := r.Register(tga.Adapter{}); err != nil {
		t.Fatal(err)
	}
	for _, compressed := range []bool{false, true} {
		orig := append(imageFile(compressed), 0xde, 0xad) // Original opaque tail at its original offset.
		read := func(b []byte) *metadata.Metadata {
			t.Helper()
			m, err := r.Read(t.Context(), "tga", bytes.NewReader(b))
			if err != nil {
				t.Fatal(err)
			}
			return m
		}
		write := func(b []byte, p metadata.Patch) []byte {
			t.Helper()
			var out bytes.Buffer
			if err := r.Update(t.Context(), "tga", bytes.NewReader(b), &out, p); err != nil {
				t.Fatal(err)
			}
			return out.Bytes()
		}
		before := read(orig)
		if before.Width != 2 || before.Height != 2 || before.Variant != "TGA 1.0" || len(before.Fields) != 0 || len(before.Native) != 1 || !bytes.Equal(before.Native[0].Data, orig[18:21]) {
			t.Fatal(before)
		}
		remove := metadata.Patch{{Field: metadata.Authors, Op: metadata.Remove}}
		if !bytes.Equal(write(orig, remove), orig) {
			t.Fatal("absent removal altered original file")
		}
		patch := metadata.Patch{
			{Field: metadata.Authors, Op: metadata.Set, Values: []string{"Ada"}},
			{Field: metadata.Comments, Op: metadata.Set, Values: []string{"first", "", "third"}},
			{Field: metadata.Comments, Op: metadata.Add, Values: []string{"fourth"}},
			{Field: metadata.Software, Op: metadata.Set, Values: []string{"paint"}},
		}
		b := write(orig, patch)
		ext := len(orig)
		if len(b) != ext+495+26 || !bytes.HasPrefix(b, orig) || !bytes.Equal(b[ext+495:], footer(ext, 0)) || b[ext+494] != 3 {
			t.Fatal("unexpected upgrade layout")
		}
		m := read(b)
		if m.Variant != "TGA 2.0" || !slices.Equal(m.Fields[metadata.Authors], patch[0].Values) || !slices.Equal(m.Fields[metadata.Comments], []string{"first", "", "third", "fourth"}) || !slices.Equal(m.Fields[metadata.Software], patch[3].Values) {
			t.Fatal(m)
		}
		if !bytes.Equal(write(b, patch[:1]), b) {
			t.Fatal("same author changed file")
		}
		if _, ok := read(write(b, remove)).Fields[metadata.Authors]; ok {
			t.Fatal("removed author still present")
		}
		x, err := decoder.Decode(bytes.NewReader(orig))
		if err != nil {
			t.Fatal(err)
		}
		y, err := decoder.Decode(bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		for i := range 2 {
			for j := range 2 {
				if x.At(i, j) != y.At(i, j) {
					t.Fatalf("pixel (%d,%d) changed", i, j)
				}
			}
		}
	}
}

func TestExistingOffsetsAndNativeData(t *testing.T) {
	orig := imageFile(true)
	// Image data, private payload, developer directory, extension and footer.
	payload := len(orig)
	orig = append(orig, 0x42, 0x15, 0x28)
	developer := len(orig)
	orig = append(orig, 1, 0, 0x88, 0x05)
	orig = binary.LittleEndian.AppendUint32(orig, uint32(payload))
	orig = binary.LittleEndian.AppendUint32(orig, 3)
	ext := len(orig)
	e := make([]byte, 495)
	binary.LittleEndian.PutUint16(e, 495)
	copy(e[379:420], "print job")
	copy(e[426:467], "old")
	e[467], e[469], e[494] = 100, 'b', 3
	orig = append(orig, e...)
	orig = append(orig, footer(ext, developer)...)
	patch := metadata.Patch{{Field: metadata.Software, Op: metadata.Set, Values: []string{"new"}}}
	var out bytes.Buffer
	a := tga.Adapter{}
	if err := a.Rewrite(t.Context(), bytes.NewReader(orig), &out, patch); err != nil {
		t.Fatal(err)
	}
	expected := bytes.Clone(orig)
	copy(expected[ext+426:], "new")
	if !bytes.Equal(out.Bytes(), expected) {
		t.Fatal("changed bytes outside the software identifier")
	}
	// No extension yet, but the developer directory is already referenced by a footer.
	b := append(bytes.Clone(orig[:ext]), footer(0, developer)...)
	out.Reset()
	if err := a.Rewrite(t.Context(), bytes.NewReader(b), &out, patch); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(out.Bytes()[:ext], orig[:ext]) || !bytes.HasSuffix(out.Bytes(), footer(ext, developer)) {
		t.Fatal("lost existing directory or payload")
	}
}

func TestLegacyInterleavingCannotBePromoted(t *testing.T) {
	b := imageFile(false)
	b[17] |= 0x40
	a := tga.Adapter{}
	var out bytes.Buffer
	if err := a.Rewrite(t.Context(), bytes.NewReader(b), &out, nil); err != nil || !bytes.Equal(out.Bytes(), b) {
		t.Fatal("legacy no-op", err)
	}
	out.Reset()
	p := metadata.Patch{{Field: metadata.Authors, Op: metadata.Set, Values: []string{"Ada"}}}
	if err := a.Rewrite(t.Context(), bytes.NewReader(b), &out, p); !errors.Is(err, metadata.ErrUnsupported) || out.Len() != 0 {
		t.Fatalf("TGA 2.0 upgrade with reserved descriptor bits: %v, %d bytes", err, out.Len())
	}
}

func TestLegacyRepeatAcrossRowsCannotBePromoted(t *testing.T) {
	b := append(imageFile(true)[:21:21], 0x83, 0, 0, 0, 255)
	var out bytes.Buffer
	p := metadata.Patch{{Field: metadata.Authors, Op: metadata.Set, Values: []string{"Ada"}}}
	if err := (tga.Adapter{}).Rewrite(t.Context(), bytes.NewReader(b), &out, p); !errors.Is(err, metadata.ErrUnsupported) || out.Len() != 0 {
		t.Fatal("promoted a repeat spanning two rows", err)
	}
}

func TestCreatingExtensionWithUndeclaredAlpha(t *testing.T) {
	for _, withFooter := range []bool{false, true} {
		b := imageFile(false)
		b[17] &= 0xf0
		if withFooter {
			b = append(b, footer(0, 0)...)
		}
		p := metadata.Patch{{Field: metadata.Comments, Op: metadata.Set, Values: []string{"test"}}}
		var out bytes.Buffer
		a := tga.Adapter{}
		if err := a.Rewrite(t.Context(), bytes.NewReader(b), &out, p); !errors.Is(err, metadata.ErrUnsupported) || out.Len() != 0 {
			t.Fatal("guessed meaning of undeclared channel", err)
		}
		for i := range 4 {
			b[21+4*i+3] = 255
		}
		if err := a.Rewrite(t.Context(), bytes.NewReader(b), &out, p); err != nil {
			t.Fatal(err)
		}
		if out.Bytes()[out.Len()-27] != 0 {
			t.Fatal("expected opaque attribute type")
		}
	}
}

func TestOpaqueExtensionAndValidation(t *testing.T) {
	prefix := imageFile(false)
	e := make([]byte, 500)
	binary.LittleEndian.PutUint16(e, 500)
	orig := append(append(bytes.Clone(prefix), e...), footer(len(prefix), 0)...)
	a := tga.Adapter{}
	m, err := a.Read(t.Context(), bytes.NewReader(orig))
	if err != nil || len(m.Warnings) == 0 || !slices.ContainsFunc(m.Native, func(n metadata.NativeBlock) bool { return bytes.Equal(n.Data, e) }) {
		t.Fatal(m, err)
	}
	var out bytes.Buffer
	if err := a.Rewrite(t.Context(), bytes.NewReader(orig), &out, nil); err != nil || !bytes.Equal(out.Bytes(), orig) {
		t.Fatal("empty patch on opaque extension", err)
	}
	p := metadata.Patch{{Field: metadata.Authors, Op: metadata.Set, Values: []string{"writer"}}}
	out.Reset()
	if err := a.Rewrite(t.Context(), bytes.NewReader(orig), &out, p); !errors.Is(err, metadata.ErrUnsupported) || out.Len() != 0 {
		t.Fatal("edited opaque extension", err)
	}
	for _, p := range []metadata.Patch{
		{{Field: metadata.Title, Op: metadata.Set, Values: []string{"no native title"}}},
		{{Field: metadata.Authors, Op: metadata.Set, Values: []string{"東京"}}},
		{{Field: metadata.Comments, Op: metadata.Set, Values: []string{"1", "2", "3", "4", "5"}}},
	} {
		if err := a.Rewrite(t.Context(), bytes.NewReader(prefix), &out, p); err == nil || out.Len() != 0 {
			t.Fatal("invalid patch", err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := a.Rewrite(ctx, bytes.NewReader(prefix), io.Discard, p); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func FuzzRewriteTGA(f *testing.F) {
	f.Add(imageFile(false))
	f.Add(append(imageFile(true), footer(0, 0)...))
	f.Fuzz(func(t *testing.T, b []byte) {
		if len(b) > 1<<20 {
			return
		}
		a := tga.Adapter{}
		if _, err := a.Read(t.Context(), bytes.NewReader(b)); err != nil {
			return
		}
		var dst bytes.Buffer
		if err := a.Rewrite(t.Context(), bytes.NewReader(b), &dst, nil); err != nil || !bytes.Equal(b, dst.Bytes()) {
			t.Fatal("no-op round trip", err)
		}
		dst.Reset()
		p := metadata.Patch{{Field: metadata.Authors, Op: metadata.Set, Values: []string{"Ada"}}}
		if err := a.Rewrite(t.Context(), bytes.NewReader(b), &dst, p); err != nil {
			return
		}
		m, err := a.Read(t.Context(), &dst)
		if err != nil || !slices.Equal(m.Fields[metadata.Authors], p[0].Values) {
			t.Fatal(m, err)
		}
	})
}

func TestPrivacyExtension(t *testing.T) {
	data := imageFile(true)
	var orig, out bytes.Buffer
	a := tga.Adapter{}
	if err := a.Rewrite(t.Context(), bytes.NewReader(data), &orig, metadata.Patch{{Op: metadata.Set, Field: metadata.Authors, Values: []string{"private"}}}); err != nil {
		t.Fatal(err)
	}
	if err := a.Sanitize(t.Context(), &orig, &out, metadata.StripMetadata); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(out.Bytes(), []byte("private")) || !bytes.Contains(out.Bytes(), data[21:]) {
		t.Fatal("TGA privacy")
	}
	if _, err := a.Read(t.Context(), &out); err != nil {
		t.Fatal(err)
	}
}

func TestTGAExtensionNumbers(t *testing.T) {
	orig := imageFile(true)
	a := tga.Adapter{}
	var out, clean bytes.Buffer
	p := metadata.Patch{
		{Op: metadata.Set, Field: "softwareVersion", Values: []string{"1.17b"}},
		{Op: metadata.Set, Field: "pixelAspectRatio", Values: []string{"4:3"}},
		{Op: metadata.Set, Field: "gamma", Values: []string{"2.2"}},
	}
	if err := a.Rewrite(t.Context(), bytes.NewReader(orig), &out, p); err != nil {
		t.Fatal(err)
	}
	ext := out.Bytes()[len(orig):]
	if !bytes.HasPrefix(out.Bytes(), orig) || !bytes.Equal(ext[467:470], []byte{117, 0, 'b'}) || !bytes.Equal(ext[474:482], []byte{4, 0, 3, 0, 11, 0, 5, 0}) {
		t.Fatalf("extension: %x", ext[467:482])
	}
	m, err := a.Read(t.Context(), bytes.NewReader(out.Bytes()))
	if err != nil || !slices.Equal(m.Fields["softwareVersion"], []string{"1.17b"}) || !slices.Equal(m.Fields["pixelAspectRatio"], []string{"4:3"}) || m.Technical.Gamma == nil || *m.Technical.Gamma != 2.2 || m.Technical.AlphaMode != "Straight" {
		t.Fatal(m, err)
	}
	for i := range p {
		p[i].Op = metadata.Remove
		p[i].Values = nil
	}
	if err = a.Rewrite(t.Context(), &out, &clean, p); err != nil {
		t.Fatal(err)
	}
	m, err = a.Read(t.Context(), &clean)
	if err != nil || len(m.Fields) > 0 || m.Technical.Gamma != nil {
		t.Fatal(m, err)
	}
	for field, v := range map[metadata.Field]string{"gamma": "0.000001", "pixelAspectRatio": "1:65536", "softwareVersion": "655.36"} {
		if err = a.ValidatePatch(metadata.Patch{{Op: metadata.Set, Field: field, Values: []string{v}}}); !errors.Is(err, metadata.ErrInvalidPatch) {
			t.Error(field, err)
		}
	}
}

func TestTGAGammaFractionAndNoop(t *testing.T) {
	a := tga.Adapter{}
	orig := imageFile(false)
	var out bytes.Buffer
	p := metadata.Patch{{Op: metadata.Set, Field: "gamma", Values: []string{"011/5"}}}
	if err := a.Rewrite(t.Context(), bytes.NewReader(orig), &out, p); err != nil {
		t.Fatal(err)
	}
	if out.Bytes()[len(orig)+478] != 11 {
		t.Error("expected decimal numerator")
	}
	out.Reset()
	p = append(p, metadata.Change{Op: metadata.Remove, Field: "gamma"})
	if err := a.Rewrite(t.Context(), bytes.NewReader(orig), &out, p); err != nil || !bytes.Equal(orig, out.Bytes()) {
		t.Fatal("net no-op changed image", err)
	}
}
