package dds_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"testing"
	"testing/iotest"

	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/dds"
)

func set(field metadata.Field, value string) metadata.Change {
	return metadata.Change{Op: metadata.Set, Field: field, Values: []string{value}}
}

func ddsRegistry(t *testing.T) *metadata.Registry {
	t.Helper()
	var r metadata.Registry
	if err := r.Register(dds.Adapter{}); err != nil {
		t.Fatal(err)
	}
	return &r
}

func TestRewriteDX10ReferenceAndRestore(t *testing.T) {
	r := ddsRegistry(t)
	src, err := os.ReadFile("../../testimgs/regression/dds/bc3-srgb.dds")
	if err != nil {
		t.Fatal(err)
	}
	// Both real mip levels and opaque trailing bytes must survive; reserved
	// bits must not be cleared when changing the low three alpha bits.
	src = append(src, 0xaa, 0xbb, 0xcc)
	src[39] = 0xfa
	le.PutUint32(src[144:], 0x80000018)
	want := bytes.Clone(src)
	want[128], want[144] = 77, 0x1a
	var out bytes.Buffer
	p := metadata.Patch{set("sRGB", "false"), set("alphaMode", "premultiplied")}
	if err := r.Update(t.Context(), "dds", bytes.NewReader(src), &out, p); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(out.Bytes(), want) {
		t.Fatal("unexpected header or texture changes")
	}
	m, err := r.Read(t.Context(), "dds", bytes.NewReader(out.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if m.Texture.AlphaMode != "Premultiplied" || m.Texture.SRGB || *m.Texture.DXGIFormat != 77 || m.Fields["alphaMode"][0] != "Premultiplied" || m.Fields["sRGB"][0] != "false" {
		t.Fatalf("metadata %+v, %+v", m.Texture, m.Fields)
	}
	var restored bytes.Buffer
	undo := metadata.Patch{set("sRGB", "true"), {Op: metadata.Remove, Field: "alphaMode"}}
	if err := r.Update(t.Context(), "dds", iotest.OneByteReader(&out), &restored, undo); err != nil || !bytes.Equal(restored.Bytes(), src) {
		t.Fatalf("restore: %v", err)
	}
}

func TestRewriteSRGBPairs(t *testing.T) {
	r := ddsRegistry(t)
	for _, pair := range [][2]byte{{28, 29}, {71, 72}, {74, 75}, {77, 78}, {87, 91}, {88, 93}, {98, 99}} {
		for _, enable := range []bool{false, true} {
			from, to, v := pair[0], pair[1], "true"
			if !enable {
				from, to, v = to, from, "false"
			}
			src := dx10(header(4, 4, 0, 1, 0, "DX10"), uint32(from), 3, 0, 1, 1)
			src = append(src, bytes.Repeat([]byte{0x9a}, 64)...)
			want := bytes.Clone(src)
			want[128] = to
			var out bytes.Buffer
			if err := r.Update(t.Context(), "dds", bytes.NewReader(src), &out, metadata.Patch{set("sRGB", v)}); err != nil || !bytes.Equal(out.Bytes(), want) {
				t.Fatalf("format %d -> %d: %v", from, to, err)
			}
		}
	}
}

func TestRewriteLegacyAlpha(t *testing.T) {
	r := ddsRegistry(t)
	for _, tc := range []struct{ from, to, mode string }{{"DXT2", "DXT3", "Straight"}, {"DXT3", "DXT2", "Premultiplied"}, {"DXT4", "DXT5", "Straight"}, {"DXT5", "DXT4", "Premultiplied"}} {
		src := append(header(4, 4, 0, 1, 0, tc.from), bytes.Repeat([]byte{0xab}, 16)...)
		want := bytes.Clone(src)
		copy(want[84:], tc.to)
		var out bytes.Buffer
		if err := r.Update(t.Context(), "dds", bytes.NewReader(src), &out, metadata.Patch{set("alphaMode", tc.mode)}); err != nil || !bytes.Equal(out.Bytes(), want) {
			t.Fatalf("%s: %v", tc.from, err)
		}
		m, err := r.Read(t.Context(), "dds", &out)
		if err != nil || m.Texture.AlphaMode != tc.mode || m.Fields["alphaMode"][0] != tc.mode {
			t.Fatalf("%s: %+v %v", tc.from, m, err)
		}
	}
}

func TestRejectInvalidDDSPatches(t *testing.T) {
	r := ddsRegistry(t)
	for _, tc := range []struct {
		change metadata.Change
		want   error
	}{
		{set("title", "no"), metadata.ErrUnsupported}, {set("width", "1"), metadata.ErrUnsupported},
		{set("alphaMode", "invalid"), metadata.ErrInvalidPatch}, {set("sRGB", "maybe"), metadata.ErrInvalidPatch},
		{metadata.Change{Op: metadata.Add, Field: "alphaMode", Values: []string{"Straight"}}, metadata.ErrUnsupported},
		{metadata.Change{Op: metadata.Remove, Field: "sRGB"}, metadata.ErrUnsupported},
	} {
		if err := r.Validate("dds", metadata.Patch{tc.change}); !errors.Is(err, tc.want) {
			t.Errorf("%+v: %v", tc.change, err)
		}
	}
}

func TestUnsupportedDDSLayoutLeavesOutputEmpty(t *testing.T) {
	r := ddsRegistry(t)
	swizzled := header(4, 4, 0, 1, 0, "DXT5")
	copy(swizzled[88:], "xGBR")
	for _, tc := range []struct {
		b      []byte
		change metadata.Change
	}{
		{swizzled, set("alphaMode", "Premultiplied")},
		{header(4, 4, 0, 1, 0, "DXT1"), set("alphaMode", "Straight")},
		{header(4, 4, 0, 1, 0, "DXT3"), set("alphaMode", "Opaque")},
		{header(4, 4, 0, 1, 0, "DXT5"), set("sRGB", "true")},
		{dx10(header(4, 4, 0, 1, 0, "DX10"), 97, 3, 0, 1, 0), set("sRGB", "true")},
		{dx10(header(4, 4, 0, 1, 0, "DX10"), 95, 3, 0, 1, 0), set("sRGB", "true")},
		{dx10(header(4, 4, 0, 1, 0, "DX10"), 0, 3, 0, 1, 0), set("alphaMode", "Opaque")},
	} {
		var out bytes.Buffer
		err := r.Update(t.Context(), "dds", bytes.NewReader(append(tc.b, make([]byte, 64)...)), &out, metadata.Patch{tc.change})
		if !errors.Is(err, metadata.ErrUnsupported) || out.Len() != 0 {
			t.Errorf("%+v: %v, %d bytes", tc.change, err, out.Len())
		}
	}
}

func TestDDSRewriteRequiresCompleteSurfaces(t *testing.T) {
	r := ddsRegistry(t)
	cube := dx10(header(5, 5, 0, 2, 0, "DX10"), 99, 3, 4, 2, 0)
	volume := dx10(header(4, 2, 3, 2, 0x200000, "DX10"), 28, 4, 0, 1, 0)
	le.PutUint32(volume[8:], 0x801007)
	padded := dx10(header(2, 2, 0, 1, 0, "DX10"), 28, 3, 0, 1, 0)
	le.PutUint32(padded[8:], 0x100f)
	le.PutUint32(padded[20:], 12)
	for _, tc := range []struct {
		h []byte
		n int
	}{
		{cube, (64 + 16) * 6 * 2}, {volume, 4*2*3*4 + 2*1*1*4}, {padded, 24},
		{dx10(header(8, 1, 0, 2, 0, "DX10"), 28, 2, 0, 2, 0), 96},
		{header(4, 4, 0, 1, 0xe00, "DXT3"), 32},
	} {
		data := append(tc.h, make([]byte, tc.n)...)
		for _, n := range []int{len(data), len(data) - 1} {
			var out bytes.Buffer
			err := r.Update(t.Context(), "dds", bytes.NewReader(data[:n]), &out, metadata.Patch{set("alphaMode", "Straight")})
			if n == len(data) {
				if err != nil || out.Len() != len(data) {
					t.Errorf("valid %d: %v", tc.n, err)
				}
			} else if err == nil || out.Len() != 0 {
				t.Errorf("accepted truncated %d: %v", tc.n, err)
			}
		}
	}
}

func TestDDSRewriteErrors(t *testing.T) {
	r := ddsRegistry(t)
	src := append(dx10(header(4, 4, 0, 1, 0, "DX10"), 78, 3, 0, 1, 0), make([]byte, 16)...)
	var out bytes.Buffer
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := r.Update(ctx, "dds", bytes.NewReader(src), &out, nil); !errors.Is(err, context.Canceled) || out.Len() != 0 {
		t.Fatalf("cancellation: %v", err)
	}
	cause := errors.New("source failure")
	if err := r.Update(t.Context(), "dds", lastErrorReader{bytes.NewReader(src), cause}, &out, nil); !errors.Is(err, cause) || out.Len() != 0 {
		t.Fatalf("read: %v", err)
	}
}

func TestDDSRewriteStreamPosition(t *testing.T) {
	data := append(dx10(header(4, 4, 0, 1, 0, "DX10"), 71, 3, 0, 1, 1), make([]byte, 8)...)
	rd := bytes.NewReader(append([]byte("prefix"), data...))
	if _, err := rd.Seek(6, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	var dst bytes.Buffer
	if err := (dds.Adapter{}).Rewrite(t.Context(), rd, &dst, nil); err != nil || rd.Len() != 0 || !bytes.Equal(dst.Bytes(), data) {
		t.Fatalf("no-op rewrite: remaining=%d err=%v", rd.Len(), err)
	}
}

func TestDDSRewriteAllModes(t *testing.T) {
	r := ddsRegistry(t)
	for code, mode := range []string{"Unknown", "Straight", "Premultiplied", "Opaque", "Custom"} {
		src := append(dx10(header(1, 1, 0, 1, 0, "DX10"), 28, 3, 0, 1, 0), 1, 2, 3, 4)
		var out bytes.Buffer
		p := metadata.Patch{set(dds.AlphaMode, "Opaque"), set(dds.AlphaMode, mode), set(dds.SRGB, "true"), set(dds.SRGB, "false")}
		if err := r.Update(t.Context(), "dds", bytes.NewReader(src), &out, p); err != nil {
			t.Fatal(err)
		}
		src[144] = byte(code)
		if !bytes.Equal(out.Bytes(), src) {
			t.Errorf("mode %q affected other bytes", mode)
		}
	}
}

func TestDDSRewriteRejectsImpossibleSizes(t *testing.T) {
	r := ddsRegistry(t)
	for _, src := range [][]byte{
		dx10(header(1<<30, 1<<30, 0, 1, 0, "DX10"), 2, 3, 0, 1, 1),
		dx10(header(65536, 65536, 1<<30, 1, 0x200000, "DX10"), 2, 4, 0, 1, 1),
		dx10(header(1<<30, 1<<30, 0, 1, 0, "DX10"), 98, 3, 4, 1<<31, 1),
		dx10(header(8, 8, 2, 1, 0, "DX10"), 71, 3, 0, 1, 1),
	} {
		var out bytes.Buffer
		if err := r.Update(t.Context(), "dds", bytes.NewReader(append(src, make([]byte, 256)...)), &out, metadata.Patch{set(dds.AlphaMode, "Straight")}); err == nil || out.Len() != 0 {
			t.Fatalf("unsafe rewrite: %d bytes, %v", out.Len(), err)
		}
	}
}

func FuzzDDSRewrite(f *testing.F) {
	f.Add(append(dx10(header(4, 4, 0, 1, 0, "DX10"), 71, 3, 0, 1, 1), make([]byte, 8)...))
	f.Add(append(header(4, 4, 0, 1, 0, "DXT5"), make([]byte, 16)...))
	f.Fuzz(func(t *testing.T, data []byte) {
		a := dds.Adapter{}
		var out bytes.Buffer
		if err := a.Rewrite(t.Context(), bytes.NewReader(data), &out, nil); err != nil {
			return
		}
		if !bytes.Equal(data, out.Bytes()) {
			t.Fatal("no-op changed input")
		}
		out.Reset()
		if err := a.Rewrite(t.Context(), bytes.NewReader(data), &out, metadata.Patch{set(dds.AlphaMode, "Premultiplied")}); err != nil {
			return
		}
		m, err := a.Read(t.Context(), bytes.NewReader(out.Bytes()))
		if err != nil || m.Texture.AlphaMode != "Premultiplied" {
			t.Fatalf("invalid result: %v", err)
		}
		want := bytes.Clone(data)
		if m.Variant == "DX10" {
			want[144] = want[144]&^7 | 2
		} else if want[87] == '3' {
			want[87] = '2'
		} else if want[87] == '5' {
			want[87] = '4'
		}
		if !bytes.Equal(want, out.Bytes()) {
			t.Fatal("unrelated bytes changed")
		}
	})
}
