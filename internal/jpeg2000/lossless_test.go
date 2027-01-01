package jpeg2000

import (
	"bytes"
	"encoding/binary"
	"image"
	"math/rand/v2"
	"testing"

	codec "github.com/mrjoshuak/go-jpeg2000"
)

func losslessSample(t testing.TB, src image.Image, format codec.Format, levels int) (Header, []byte) {
	t.Helper()
	var buf bytes.Buffer
	opts := codec.DefaultOptions()
	opts.Format, opts.NumResolutions, opts.Lossless = format, levels, true
	if err := codec.Encode(&buf, src, opts); err != nil {
		t.Fatal(err)
	}
	h, err := Inspect(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	return h, buf.Bytes()
}

func TestLosslessBlocks(t *testing.T) {
	rng := rand.New(rand.NewPCG(123, 456))
	for _, size := range []image.Point{{257, 193}, {128, 64}, {321, 259}} {
		rect := image.Rectangle{Max: size}
		gray := image.NewGray(rect)
		rgb := image.NewYCbCr(rect, image.YCbCrSubsampleRatio444)
		for i := range gray.Pix {
			gray.Pix[i] = byte(rng.Uint32())
			rgb.Y[i] = byte(i * i)
			rgb.Cb[i] = byte(rng.Uint32())
			rgb.Cr[i] = byte(i / 11)
		}
		for _, src := range []image.Image{gray, rgb, image.NewGray(rect)} {
			for _, format := range []codec.Format{codec.FormatJ2K, codec.FormatJP2} {
				h, data := losslessSample(t, src, format, 5)
				want, err := codec.Decode(bytes.NewReader(data))
				if err != nil {
					t.Fatal(err)
				}
				got := h.lossless(data, 0)
				if got == nil {
					t.Fatalf("missed %T %+v", src, h)
				}
				var a, b []byte
				switch v := want.(type) {
				case *image.Gray:
					a, b = got.(*image.Gray).Pix, v.Pix
				case *image.RGBA:
					a, b = got.(*image.NRGBA).Pix, v.Pix
				default:
					t.Fatalf("unexpected %T", v)
				}
				for i := range b {
					if a[i] != b[i] {
						t.Fatalf("%T %+v byte %d = %d, want %d", src, h, i, a[i], b[i])
					}
				}
			}
		}
	}
}

func TestLosslessReduced(t *testing.T) {
	src := image.NewYCbCr(image.Rect(0, 0, 320, 192), image.YCbCrSubsampleRatio444)
	for i := range src.Y {
		src.Y[i] = byte(i * i)
		src.Cb[i] = byte(i / 11)
		src.Cr[i] = byte(i % 193)
	}
	h, data := losslessSample(t, src, codec.FormatJP2, 5)
	for reduce := 1; reduce < h.resolutions; reduce++ {
		want, err := codec.DecodeConfig(bytes.NewReader(data), &codec.Config{ReduceResolution: reduce})
		if err != nil {
			t.Fatal(err)
		}
		got, ok := h.lossless(data, reduce).(*image.NRGBA)
		if !ok || got.Bounds() != want.Bounds() || !bytes.Equal(got.Pix, want.(*image.RGBA).Pix) {
			t.Fatalf("different reconstruction for reduction %d", reduce)
		}
	}
}

func TestLosslessGuards(t *testing.T) {
	src := image.NewGray(image.Rect(0, 0, 132, 130))
	for i := range src.Pix {
		src.Pix[i] = byte(i*i + i/3)
	}
	h, data := losslessSample(t, src, codec.FormatJ2K, 4)
	if h.lossless(data, 0) == nil || h.lossless(data, 1) == nil || h.lossless(data, 2) != nil {
		t.Fatal("unexpected reduction for 132x130")
	}
	cod := bytes.Index(data, []byte{255, 0x52})
	sot := len(mainHeader(data)) - 2
	for _, tc := range []struct {
		name  string
		pos   int
		value byte
	}{
		{"nonzero origin", 19, 1}, {"subsampling", 43, 2}, {"multiple layers", cod + 7, 2},
		{"nonstandard blocks", cod + 10, 3}, {"style override", cod + 12, 1}, {"lossy", cod + 13, 0},
		{"tile part count", sot + 11, 2}, {"tile header override", sot + 13, 0x52},
		{"bad EOC", len(data) - 1, 0},
	} {
		modified := bytes.Clone(data)
		modified[tc.pos] = tc.value
		if h.lossless(modified, 0) != nil {
			t.Errorf("accepted %s", tc.name)
		}
	}

	// Retain a consistent SOT length and EOC when cutting into packet
	// headers and bodies, including packets skipped by a preview.
	for _, cut := range []int{sot + 14, sot + 15, sot + 17, len(data) - 3} {
		short := append(bytes.Clone(data[:cut]), 255, 0xd9)
		binary.BigEndian.PutUint32(short[sot+6:], uint32(cut-sot))
		if h.lossless(short, 0) != nil || h.lossless(short, 1) != nil {
			t.Errorf("accepted packet truncation at %d", cut)
		}
	}
}

func TestLosslessFallback(t *testing.T) {
	src := image.NewGray(image.Rect(0, 0, 128, 96))
	for i := range src.Pix {
		src.Pix[i] = byte(i*11 + i/4)
	}
	opts := codec.DefaultOptions()
	opts.Format, opts.Lossless, opts.CodeBlockSize = codec.FormatJ2K, true, image.Pt(5, 5)
	var buf bytes.Buffer
	if err := codec.Encode(&buf, src, opts); err != nil {
		t.Fatal(err)
	}
	h, err := Inspect(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if h.lossless(buf.Bytes(), 0) != nil {
		t.Fatal("accepted 32x32 blocks")
	}
	img, err := h.Decode(buf.Bytes())
	if err != nil || !bytes.Equal(img.(*image.Gray).Pix, src.Pix) {
		t.Fatalf("32x32 fallback: %v", err)
	}
}

// Mutate the packets while keeping the main and tile headers valid.
func FuzzLosslessPackets(f *testing.F) {
	src := image.NewGray(image.Rect(0, 0, 144, 72))
	for i := range src.Pix {
		src.Pix[i] = byte(i*i + i/3)
	}
	h, data := losslessSample(f, src, codec.FormatJ2K, 3)
	sot := len(mainHeader(data)) - 2
	f.Add(data[sot+14 : len(data)-2])
	f.Add([]byte{0, 0, 0})
	f.Add([]byte{0xff, 0xff})
	f.Fuzz(func(t *testing.T, body []byte) {
		if len(body) > 65536 {
			t.Skip()
		}
		cs := append(bytes.Clone(data[:sot+14]), body...)
		binary.BigEndian.PutUint32(cs[sot+6:], uint32(len(cs)-sot))
		cs = append(cs, 255, 0xd9)
		for reduce := range h.resolutions {
			if img := h.lossless(cs, reduce); img != nil && img.Bounds().Size() != image.Pt(h.Width>>reduce, h.Height>>reduce) {
				t.Fatal(img.Bounds())
			}
		}
	})
}

func BenchmarkLosslessJPEG2000(b *testing.B) {
	src := image.NewGray(image.Rect(0, 0, 1024, 768))
	for i := range src.Pix {
		src.Pix[i] = byte(i*i + i/11)
	}
	h, data := losslessSample(b, src, codec.FormatJ2K, 5)
	b.ReportAllocs()
	b.SetBytes(int64(len(data)))
	for b.Loop() {
		if _, err := h.Decode(data); err != nil {
			b.Fatal(err)
		}
	}
}
