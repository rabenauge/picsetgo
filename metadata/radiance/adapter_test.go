package radiance_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"reflect"
	"strings"
	"testing"
	"testing/iotest"

	codec "github.com/rabenauge/picsetgo/formats/radiance"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/radiance"
)

const formatRGBE = "FORMAT=32-bit_rle_rgbe\n"

func file(header, resolution string, raster []byte) []byte {
	return append([]byte(header+resolution), raster...)
}

func TestRegistryPreservesNonCommentLines(t *testing.T) {
	const prefix = "#?RADIANCE\r\ninput.hdr:\n\t#?RADIANCE\n\trpict -vp 0 0 0 scene.oct\r\n"
	const middle = "EXPOSURE=2\nX_VENDOR=keep = exact\r\n"
	const opaque = "# opaque \xff\n"
	const suffix = "EXPOSURE=3\r\nFORMAT=32-bit_rle_xyze\r\n\r\n"
	const resolution = "+X 1 -Y 8\r\n"
	raster := []byte{2, 2, 0, 8, 136, 128, 136, 64, 136, 32, 136, 136, 0xfa, 0xce}
	src := file(prefix+"# old\r\n"+middle+opaque+"\t# other\n"+suffix, resolution, raster)

	ctx := context.Background()
	reg := &metadata.Registry{}
	if err := reg.Register(radiance.Adapter{}); err != nil {
		t.Fatal(err)
	}
	m, err := reg.Read(ctx, "radiance", iotest.OneByteReader(bytes.NewReader(src[:len(src)-len(raster)])))
	if err != nil {
		t.Fatal(err)
	}
	if m.Width != 1 || m.Height != 8 || m.Variant != "XYZE" || !reflect.DeepEqual(m.Fields[metadata.Comments], []string{"old", "other"}) {
		t.Fatalf("read = %+v", m)
	}
	var exposures []string
	var literal string
	for _, block := range m.Native {
		switch block.Name {
		case "EXPOSURE":
			exposures = append(exposures, string(block.Data))
		case "X_VENDOR":
			literal = string(block.Data)
		}
	}
	if !reflect.DeepEqual(exposures, []string{"EXPOSURE=2\n", "EXPOSURE=3\r\n"}) || literal != "X_VENDOR=keep = exact\r\n" || len(m.Warnings) != 1 {
		t.Fatalf("exposures=%q vendor=%q warnings=%v", exposures, literal, m.Warnings)
	}

	var out bytes.Buffer
	patch := metadata.Patch{
		{Field: metadata.Comments, Op: metadata.Set, Values: []string{"new text", ""}},
		{Field: metadata.Comments, Op: metadata.Add, Values: []string{"third"}},
	}
	if err := reg.Update(ctx, "radiance", bytes.NewReader(src), &out, patch); err != nil {
		t.Fatal(err)
	}
	want := file(prefix+"# new text\r\n"+middle+opaque+"#\n# third\n"+suffix, resolution, raster)
	if !bytes.Equal(out.Bytes(), want) {
		t.Fatalf("wrong rewrite\ngot  %q\nwant %q", out.Bytes(), want)
	}
	m, err = reg.Read(ctx, "radiance", bytes.NewReader(out.Bytes()))
	if err != nil || !reflect.DeepEqual(m.Fields[metadata.Comments], []string{"new text", "", "third"}) {
		t.Fatalf("round trip = %+v, %v", m, err)
	}
	if _, err := codec.Decode(bytes.NewReader(out.Bytes())); err != nil {
		t.Fatalf("image decoder rejected result: %v", err)
	}

	var removed bytes.Buffer
	if err := reg.Update(ctx, "radiance", &out, &removed, metadata.Patch{{Field: metadata.Comments, Op: metadata.Remove}}); err != nil {
		t.Fatal(err)
	}
	if want := file(prefix+middle+opaque+suffix, resolution, raster); !bytes.Equal(removed.Bytes(), want) {
		t.Fatalf("remove changed unrelated bytes: %q", removed.Bytes())
	}
}

func TestFirstCommentPreservesLegacyRGBE(t *testing.T) {
	ctx := context.Background()
	a := radiance.Adapter{}
	for _, tc := range []struct {
		name, resolution string
		raster           []byte
	}{
		{"flat", "-Y 1 +X 2\n", []byte{128, 64, 32, 136, 129, 64, 32, 136}},
		{"old RLE", "-Y 1 +X 260\n", []byte{128, 64, 32, 136, 1, 1, 1, 2, 1, 1, 1, 1, 250, 64, 32, 136}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := file("#?RGBE\nrender command\n\n", tc.resolution, tc.raster)
			m, err := a.Read(ctx, bytes.NewReader(src))
			if err != nil || m.Variant != "RGBE" || len(m.Fields) != 0 {
				t.Fatalf("read = %+v, %v", m, err)
			}
			var dst bytes.Buffer
			patch := metadata.Patch{{Field: metadata.Comments, Op: metadata.Add, Values: []string{"FORMAT=other"}}}
			if err := a.Rewrite(ctx, bytes.NewReader(src), &dst, patch); err != nil {
				t.Fatal(err)
			}
			want := file("#?RGBE\nrender command\n# FORMAT=other\n\n", tc.resolution, tc.raster)
			if !bytes.Equal(dst.Bytes(), want) {
				t.Fatalf("write = %q, want %q", dst.Bytes(), want)
			}
		})
	}
}

func TestReadLeavesRasterUnread(t *testing.T) {
	src := file("#?AUTOPANO\n"+formatRGBE+"\n", "-Y 1 +X 1\n", []byte{128, 64, 32, 136})
	r := bytes.NewReader(src)
	if _, err := (radiance.Adapter{}).Read(context.Background(), r); err != nil {
		t.Fatal(err)
	}
	if r.Len() != 4 {
		t.Fatalf("reader has %d bytes left, want 4 raster bytes", r.Len())
	}
}

func TestCommentAtReferenceLineLimit(t *testing.T) {
	const prefix = "#?RADIANCE\r\nFORMAT=32-bit_rle_rgbe\r\n"
	const suffix = "\r\n-Y 1 +X 1\r\n"
	raster := []byte{128, 64, 32, 136}
	src := file(prefix, suffix, raster)
	comment := strings.Repeat("x", 2043)
	var dst bytes.Buffer
	if err := (radiance.Adapter{}).Rewrite(context.Background(), bytes.NewReader(src), &dst, commentPatch(comment)); err != nil {
		t.Fatal(err)
	}
	if want := file(prefix+"# "+comment+"\r\n", suffix, raster); !bytes.Equal(dst.Bytes(), want) {
		t.Fatal("maximum-length comment did not round trip")
	}
}

func TestRejectedInputsWriteNothing(t *testing.T) {
	const prefix = "#?RADIANCE\n" + formatRGBE
	valid := file(prefix+"\n", "-Y 1 +X 1\n", []byte{128, 64, 32, 136})
	for _, tc := range []struct {
		name  string
		src   []byte
		patch metadata.Patch
		want  error
	}{
		{name: "octree", src: file("#?RADIANCE\nFORMAT=Radiance_octree\n\n", "-Y 1 +X 1\n", valid[len(valid)-4:])},
		{name: "duplicate format", src: file(prefix+formatRGBE+"\n", "-Y 1 +X 1\n", valid[len(valid)-4:])},
		{name: "truncated resolution", src: file(prefix+"\n", "-Y 1 +X 1", nil)},
		{name: "repeated axis", src: file(prefix+"\n", "+X 1 -X 1\n", nil)},
		{name: "truncated flat", src: valid[:len(valid)-1]},
		{name: "malformed old RLE", src: file(prefix+"\n", "-Y 1 +X 2\n", []byte{128, 64, 32, 136, 1, 1, 1, 2})},
		{name: "malformed component RLE", src: file(prefix+"\n", "-Y 1 +X 8\n", []byte{2, 2, 0, 8, 137, 128})},
		{name: "oversized header", src: file(prefix+"#"+strings.Repeat("x", 1<<20)+"\n\n", "-Y 1 +X 1\n", valid[len(valid)-4:])},
		{name: "line injection", src: valid, patch: commentPatch("comment\r\nFORMAT=other"), want: metadata.ErrInvalidPatch},
		{name: "control byte", src: valid, patch: commentPatch("comment\x00"), want: metadata.ErrInvalidPatch},
		{name: "non-ASCII", src: valid, patch: commentPatch("ä"), want: metadata.ErrInvalidPatch},
		{name: "reference reader would split line", src: file("#?RADIANCE\r\n\r\n", "-Y 1 +X 1\r\n", valid[len(valid)-4:]), patch: commentPatch(strings.Repeat("x", 2044)), want: metadata.ErrInvalidPatch},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var dst bytes.Buffer
			err := (radiance.Adapter{}).Rewrite(context.Background(), bytes.NewReader(tc.src), &dst, tc.patch)
			if err == nil || (tc.want != nil && !errors.Is(err, tc.want)) || dst.Len() != 0 {
				t.Fatalf("err=%v, wrote %d bytes", err, dst.Len())
			}
		})
	}
}

func TestCanceledReadAndRewrite(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	a := radiance.Adapter{}
	src := bytes.NewReader(nil)
	if _, err := a.Read(ctx, src); !errors.Is(err, context.Canceled) {
		t.Fatalf("read error = %v", err)
	}
	if err := a.Rewrite(ctx, src, io.Discard, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("rewrite error = %v", err)
	}
}

func FuzzCommentRewrite(f *testing.F) {
	f.Add(file("#?RGBE\n"+formatRGBE+"# old\n\n", "-Y 1 +X 2\n", []byte{128, 64, 32, 136, 129, 64, 32, 136}))
	f.Add(file("#?RADIANCE\nFORMAT=32-bit_rle_xyze\n\n", "+X 1 -Y 8\n", []byte{2, 2, 0, 8, 136, 128, 136, 64, 136, 32, 136, 136}))
	f.Add([]byte("#?RADIANCE\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		a := radiance.Adapter{}
		ctx := context.Background()
		_, _ = a.Read(ctx, bytes.NewReader(data))
		var dst bytes.Buffer
		if err := a.Rewrite(ctx, bytes.NewReader(data), &dst, commentPatch("updated")); err != nil {
			if dst.Len() != 0 {
				t.Fatal("invalid input produced output")
			}
			return
		}
		m, err := a.Read(ctx, &dst)
		if err != nil || !reflect.DeepEqual(m.Fields[metadata.Comments], []string{"updated"}) {
			t.Fatalf("rewritten metadata = %+v, %v", m, err)
		}
	})
}

func commentPatch(s string) metadata.Patch {
	return metadata.Patch{{Field: metadata.Comments, Op: metadata.Set, Values: []string{s}}}
}

func TestPrivacyRaster(t *testing.T) {
	raster := []byte{1, 2, 3, 4}
	base := file("#?RADIANCE\nEXPOSURE=2\n"+formatRGBE+"\n", "-Y 1 +X 1\n", raster)
	data := bytes.Replace(base, []byte("EXPOSURE"), []byte("# private\ninput.hdr:\n\trpict private\nEXPOSURE"), 1)
	var r metadata.Registry
	if err := r.Register(radiance.Adapter{}); err != nil {
		t.Fatal(err)
	}
	var dst bytes.Buffer
	if err := r.Sanitize(t.Context(), "radiance", bytes.NewReader(data), &dst, metadata.StripMetadata); err != nil || !bytes.Equal(dst.Bytes(), base) {
		t.Fatal(err, dst.String())
	}
}

func TestColorCoordinates(t *testing.T) {
	data := "#?RADIANCE\nPRIMARIES= .64 .33 .3 .6 .15 .06 .31 .32\n" + formatRGBE + "\n-Y 1 +X 1\n"
	m, err := (radiance.Adapter{}).Read(t.Context(), strings.NewReader(data))
	if err != nil || m.Color == nil || m.Color.Chromaticities.Red.X != .64 || m.Color.WhitePoint.Y != .32 {
		t.Fatal(m, err)
	}
}

func TestHDRFactors(t *testing.T) {
	data := "#?RADIANCE\nEXPOSURE=2\nEXPOSURE=3\nCOLORCORR=1 2 0.5\nCOLORCORR=2 3 4\nTONEMAPPING=Reinhard\n" + formatRGBE + "\n-Y 1 +X 1\n"
	m, err := (radiance.Adapter{}).Read(t.Context(), strings.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	h := m.HDR
	if h == nil || h.IsHDR == nil || !*h.IsHDR || h.SampleType != metadata.SampleSharedExponent || h.Exposure == nil || *h.Exposure != 6 || h.ColorCorrection == nil || *h.ColorCorrection != [3]float64{2, 6, 2} || h.ToneMapping != "Reinhard" {
		t.Fatal(h)
	}
	bad := "#?RADIANCE\nEXPOSURE=NaN\nCOLORCORR=1 Inf 2\n" + formatRGBE + "\n-Y 1 +X 1\n"
	m, err = (radiance.Adapter{}).Read(t.Context(), strings.NewReader(bad))
	if err != nil || m.HDR.Exposure != nil || m.HDR.ColorCorrection != nil {
		t.Fatal(m, err)
	}
}
