package openexr_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/rabenauge/picsetgo"
	_ "github.com/rabenauge/picsetgo/formats/all"
	"github.com/rabenauge/picsetgo/formats/openexr"
)

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "testimgs", "openexr", name+".exr"))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestReferenceScanlineImport(t *testing.T) {
	for _, compression := range []string{"none", "rle", "zips", "zip", "piz"} {
		t.Run(compression, func(t *testing.T) {
			img, err := picsetgo.Decode(fixture(t, "grad_half_"+compression))
			if err != nil {
				t.Fatal(err)
			}
			if img.Format != "openexr" || img.Bounds() != image.Rect(0, 0, 71, 40) {
				t.Fatalf("format=%s bounds=%v", img.Format, img.Bounds())
			}
			raw := img.Image.(*openexr.FloatImage)
			for _, p := range []struct {
				x, y int
				want [4]float32
			}{{0, 0, [4]float32{0, 0, 0, 1}}, {35, 0, [4]float32{0.5, 0, 0.125, 1}}, {70, 39, [4]float32{1, 1, 0.75, 1}}} {
				r, g, b, a := raw.RGBAFloat32At(p.x, p.y)
				if [4]float32{r, g, b, a} != p.want {
					t.Fatalf("pixel %d,%d=%v, want %v", p.x, p.y, [4]float32{r, g, b, a}, p.want)
				}
			}
			if img.Meta["compression"] != compression {
				t.Fatalf("metadata=%v", img.Meta)
			}
		})
	}
}

// These tiny uncompressed files are assembled from the published file layout,
// independently of go-openexr's writer. Channel values are literal IEEE bits.
type rawChannel struct {
	name   string
	kind   uint32
	values []uint32
}

func rawEXR(channels []rawChannel, x, y int32) ([]byte, int) {
	channels = slices.Clone(channels)
	slices.SortFunc(channels, func(a, b rawChannel) int { return strings.Compare(a.name, b.name) })
	data := []byte{0x76, 0x2f, 0x31, 0x01, 2, 0, 0, 0}
	attr := func(name, kind string, value []byte) {
		data = append(data, []byte(name+"\x00"+kind+"\x00")...)
		data = binary.LittleEndian.AppendUint32(data, uint32(len(value)))
		data = append(data, value...)
	}
	var cl []byte
	for _, ch := range channels {
		cl = append(cl, []byte(ch.name)...)
		cl = append(cl, 0)
		cl = binary.LittleEndian.AppendUint32(cl, ch.kind)
		cl = append(cl, 0, 0, 0, 0)
		cl = binary.LittleEndian.AppendUint32(cl, 1)
		cl = binary.LittleEndian.AppendUint32(cl, 1)
	}
	cl = append(cl, 0)
	attr("channels", "chlist", cl)
	attr("compression", "compression", []byte{0})
	var window []byte
	for _, v := range []int32{x, y, x + 1, y} {
		window = binary.LittleEndian.AppendUint32(window, uint32(v))
	}
	attr("dataWindow", "box2i", window)
	attr("displayWindow", "box2i", window)
	attr("lineOrder", "lineOrder", []byte{0})
	attr("pixelAspectRatio", "float", []byte{0, 0, 128, 63})
	attr("screenWindowCenter", "v2f", make([]byte, 8))
	attr("screenWindowWidth", "float", []byte{0, 0, 128, 63})
	data = append(data, 0)
	headerLen := len(data)
	data = binary.LittleEndian.AppendUint64(data, uint64(headerLen+8))
	var pixels []byte
	for _, ch := range channels {
		for _, v := range ch.values {
			if ch.kind == 1 {
				pixels = binary.LittleEndian.AppendUint16(pixels, uint16(v))
			} else {
				pixels = binary.LittleEndian.AppendUint32(pixels, v)
			}
		}
	}
	data = binary.LittleEndian.AppendUint32(data, uint32(y))
	data = binary.LittleEndian.AppendUint32(data, uint32(len(pixels)))
	data = append(data, pixels...)
	return data, headerLen
}

func TestHDRSamplesAndPreview(t *testing.T) {
	data, headerLen := rawEXR([]rawChannel{
		{"A", 2, []uint32{0x3f000000, 0x3f800000}}, // .5, 1
		{"B", 1, []uint32{0x3800, 0x4800}},         // HALF .5, 8
		{"G", 2, []uint32{0x3f000000, 0x41000000}},
		{"R", 2, []uint32{0x3f000000, 0x41000000}},
	}, -3, 7)
	original := bytes.Clone(data)
	cfg, err := openexr.DecodeConfig(bytes.NewReader(data[:headerLen]))
	if err != nil || cfg.Width != 2 || cfg.Height != 1 {
		t.Fatalf("config=%v err=%v", cfg, err)
	}
	result, err := openexr.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	img := result.(*picsetgo.Image)
	raw := img.Image.(*openexr.FloatImage)
	for x, want := range [][4]float32{{.5, .5, .5, .5}, {8, 8, 8, 1}} {
		r, g, b, a := raw.RGBAFloat32At(x, 0)
		if [4]float32{r, g, b, a} != want {
			t.Fatalf("native pixel=%v want %v", [4]float32{r, g, b, a}, want)
		}
	}
	if !slices.Equal(img.Meta["dataWindow"].([]int32), []int32{-3, 7, -2, 7}) {
		t.Fatalf("metadata=%v", img.Meta)
	}
	encoded, err := picsetgo.EncodePNG(img)
	if err != nil {
		t.Fatal(err)
	}
	preview, err := png.Decode(bytes.NewReader(encoded))
	if err != nil {
		t.Fatal(err)
	}
	for x, want := range []color.NRGBA64{{48192, 48192, 48192, 32768}, {62224, 62224, 62224, 65535}} {
		if got := color.NRGBA64Model.Convert(preview.At(x, 0)); got != want {
			t.Fatalf("PNG pixel %d=%v want %v", x, got, want)
		}
	}
	if got := raw.At(-1, 0); got != (color.NRGBA64{}) {
		t.Fatalf("outside pixel=%v", got)
	}
	if !bytes.Equal(data, original) {
		t.Fatal("source mutated")
	}
	if len(img.Warnings) == 0 {
		t.Fatal("missing HDR preview warning")
	}
}

func TestLuminanceLayersAndNonFinite(t *testing.T) {
	for _, prefix := range []string{"", "beauty."} {
		data, _ := rawEXR([]rawChannel{{prefix + "Y", 2, []uint32{0xbf800000, 0x7fc00000}}}, 0, 0)
		img, err := picsetgo.Decode(data)
		if err != nil {
			t.Fatal(err)
		}
		raw := img.Image.(*openexr.FloatImage)
		r, g, b, a := raw.RGBAFloat32At(0, 0)
		if r != -1 || g != -1 || b != -1 || a != 1 || !math.IsNaN(float64(raw.R[1])) {
			t.Fatal("native values not preserved")
		}
		for x := 0; x < 2; x++ {
			if got := raw.At(x, 0); got != (color.NRGBA64{A: 65535}) {
				t.Fatalf("preview=%v", got)
			}
		}
	}
}

func TestOtherReferenceCodecs(t *testing.T) {
	for _, name := range []string{"noise_float_zip", "grad_half_dwaa", "grad_half_dwab", "mixed_b44", "mixed_b44a"} {
		t.Run(name, func(t *testing.T) {
			img, err := picsetgo.Decode(fixture(t, name))
			if err != nil {
				t.Fatal(err)
			}
			raw := img.Image.(*openexr.FloatImage)
			if raw.Bounds().Empty() || len(raw.R) != raw.Bounds().Dx()*raw.Bounds().Dy() {
				t.Fatal("invalid output")
			}
		})
	}
}

type failedReader struct{ err error }

func (r failedReader) Read([]byte) (int, error) { return 0, r.err }
func TestErrorsAndLimits(t *testing.T) {
	base, headerLen := rawEXR([]rawChannel{{"Y", 2, []uint32{0, 0x3f800000}}}, 0, 0)
	for _, length := range []int{4, 7, 20, headerLen, len(base) - 1} {
		img, err := picsetgo.Decode(base[:length])
		var typed *picsetgo.DecodeError
		if img != nil || !errors.As(err, &typed) || typed.Format != "openexr" {
			t.Fatalf("prefix %d=(%v,%v)", length, img, err)
		}
	}
	for _, flags := range []uint32{2 | 0x800, 2 | 0x1000, 3, 2 | 0x100} {
		data := bytes.Clone(base)
		binary.LittleEndian.PutUint32(data[4:], flags)
		if img, err := picsetgo.Decode(data); img != nil || err == nil {
			t.Fatalf("accepted flags %x", flags)
		}
	}
	for _, size := range []uint32{65536, math.MaxUint32} {
		data := bytes.Clone(base)
		offset := bytes.Index(data, []byte("dataWindow\x00box2i\x00")) + len("dataWindow\x00box2i\x00") + 4
		binary.LittleEndian.PutUint32(data[offset+8:], size)
		if img, err := picsetgo.Decode(data); img != nil || err == nil {
			t.Fatal("accepted oversized image")
		}
	}
	corrupt := bytes.Clone(base)
	binary.LittleEndian.PutUint64(corrupt[headerLen:], math.MaxUint64)
	if img, err := picsetgo.Decode(corrupt); img != nil || err == nil {
		t.Fatal("accepted invalid chunk offset")
	}
	for _, channels := range [][]rawChannel{
		{{"Z", 2, []uint32{0, 0}}}, {{"R", 0, []uint32{0, 0}}, {"G", 1, []uint32{0, 0}}, {"B", 1, []uint32{0, 0}}},
		{{"one.Y", 2, []uint32{0, 0}}, {"two.Y", 2, []uint32{0, 0}}},
	} {
		data, _ := rawEXR(channels, 0, 0)
		if img, err := picsetgo.Decode(data); img != nil || err == nil {
			t.Fatal("accepted unsupported channels")
		}
	}
	cause := errors.New("read failed")
	if _, err := openexr.Decode(failedReader{cause}); !errors.Is(err, cause) {
		t.Fatal(err)
	}
	if _, err := openexr.Decode(nil); err == nil {
		t.Fatal("accepted nil reader")
	}
	if _, err := openexr.DecodeConfig(nil); err == nil {
		t.Fatal("accepted nil config reader")
	}
	if _, err := openexr.DecodeConfig(io.LimitReader(bytes.NewReader(base), 3)); err == nil {
		t.Fatal("accepted truncated magic")
	}
}

func TestSignaturePriority(t *testing.T) {
	for _, size := range []int{960, 1024, 6912, 9000} {
		data := make([]byte, size)
		copy(data, []byte{0x76, 0x2f, 0x31, 1})
		_, err := picsetgo.Decode(data)
		var typed *picsetgo.DecodeError
		if !errors.As(err, &typed) || typed.Format != "openexr" {
			t.Fatalf("size %d: %v", size, err)
		}
	}
}

func TestRejectMalformedChunkLayout(t *testing.T) {
	base, headerLen := rawEXR([]rawChannel{{"Y", 2, []uint32{0, 0x3f800000}}}, 0, 0)
	for _, tc := range []struct {
		name   string
		offset int
		value  uint32
	}{
		{"wrong row", headerLen + 8, 100000}, {"empty chunk", headerLen + 12, 0}, {"short raw chunk", headerLen + 12, 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := bytes.Clone(base)
			binary.LittleEndian.PutUint32(data[tc.offset:], tc.value)
			if img, err := picsetgo.Decode(data); img != nil || err == nil {
				t.Fatal("accepted malformed pixel chunk")
			}
		})
	}
}

func TestRejectOversizedPreviewAttribute(t *testing.T) {
	base, end := rawEXR([]rawChannel{{"Y", 2, []uint32{0, 0}}}, 0, 0)
	data := bytes.Clone(base[:end-1])
	appendAttr := func(name, kind string, value []byte) {
		data = append(data, []byte(name+"\x00"+kind+"\x00")...)
		data = binary.LittleEndian.AppendUint32(data, uint32(len(value)))
		data = append(data, value...)
	}
	appendAttr("padding", "string", make([]byte, 200000))
	preview := binary.LittleEndian.AppendUint32(nil, 1000011936)
	preview = binary.LittleEndian.AppendUint32(preview, 2305815487)
	appendAttr("arbitraryName", "preview", preview)
	data = append(data, 0)
	if _, err := openexr.DecodeConfig(bytes.NewReader(data)); err == nil {
		t.Fatal("accepted overflowing preview")
	}
}

func TestCollectionParts(t *testing.T) {
	src, n := rawEXR([]rawChannel{{"Y", 2, []uint32{0x3f800000, 0}}}, 0, 0)
	b := bytes.Clone(src[:8])
	b[5] = 0x10
	for _, name := range []string{"left", "right"} {
		b = append(b, src[8:n-1]...)
		for _, a := range []struct{ name, kind, value string }{{"name", "string", name}, {"type", "string", "scanlineimage"}, {"chunkCount", "int", "\x01\x00\x00\x00"}} {
			b = append(b, a.name+"\x00"+a.kind+"\x00"...)
			b = binary.LittleEndian.AppendUint32(b, uint32(len(a.value)))
			b = append(b, a.value...)
		}
		b = append(b, 0)
	}
	b = append(b, 0)
	table := len(b)
	b = append(b, make([]byte, 16)...)
	for i := range 2 {
		binary.LittleEndian.PutUint64(b[table+8*i:], uint64(len(b)))
		b = binary.LittleEndian.AppendUint32(b, uint32(i))
		b = append(b, src[n+8:]...)
	}
	c, err := picsetgo.OpenCollectionBytes(b)
	if err != nil || c.Len() != 2 {
		t.Fatalf("parts: %v", err)
	}
	info, _ := c.Info(1)
	img, err := c.Decode(1)
	if err != nil || info.Name != "right" || img.Bounds().Dx() != 2 {
		t.Fatal(info, err)
	}
}
