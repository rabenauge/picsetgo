package eps_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"strings"
	"testing"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/formats/eps"
	"golang.org/x/image/tiff"
)

const header = "%!PS-Adobe-3.0 EPSF-3.0\n%%BoundingBox: 0 0 300 400\n%%EndComments\n"

func TestEPSI(t *testing.T) {
	for _, tt := range []struct {
		name, preview, eol string
		width, depth       int
		want               []byte
	}{
		{"row padding", "3 2 1 1\n% a0 40", "\r\n", 3, 1, []byte{0, 255, 0, 255, 0, 255}},
		{"two bit", "4 1 2 1\n%1B", "\r", 4, 2, []byte{255, 170, 85, 0}},
		{"split row", "3 1 4 2\n% 07\n% fF", "\n", 3, 4, []byte{255, 136, 0}},
		{"empty comments", "1 2 8 2\n% 00\n% \n% ff\n% ", "\n", 1, 8, []byte{255, 0}},
		{"eight bit", "3 1 8 1\n% 007fff", "\n", 3, 8, []byte{255, 128, 0}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			src := header + "%%BeginPreview: " + tt.preview + "\n%%EndPreview\ninvalid PostScript"
			data := []byte(strings.ReplaceAll(src, "\n", tt.eol))
			cfg, err := eps.DecodeConfig(bytes.NewReader(data))
			if err != nil || cfg.Width != tt.width || cfg.Height != len(tt.want)/tt.width || cfg.ColorModel != color.GrayModel {
				t.Fatalf("config %+v, %v", cfg, err)
			}
			img, err := picsetgo.Decode(data)
			if err != nil {
				t.Fatal(err)
			}
			if img.Format != "eps" || img.Meta["embeddedPreview"] != true || img.Meta["previewEncoding"] != "epsi" || img.Meta["bitsPerPixel"] != tt.depth {
				t.Fatalf("%s metadata %+v", img.Format, img.Meta)
			}
			if gray, ok := img.Image.(*image.Gray); !ok || !bytes.Equal(gray.Pix, tt.want) {
				t.Fatalf("pixels %+v, want %v", img.Image, tt.want)
			}
		})
	}
}

func binaryEPS(ps, preview []byte) []byte {
	data := make([]byte, 30)
	copy(data, "\xc5\xd0\xd3\xc6")
	le := binary.LittleEndian
	le.PutUint32(data[4:], 30)
	le.PutUint32(data[8:], uint32(len(ps)))
	if len(preview) > 0 {
		le.PutUint32(data[20:], uint32(30+len(ps)))
		le.PutUint32(data[24:], uint32(len(preview)))
	}
	data[28], data[29] = 0xff, 0xff
	return append(append(data, ps...), preview...)
}

// A seekable binary EPS should only need the header and the TIFF section.
type guardedEPS struct {
	*bytes.Reader
	t         *testing.T
	tiffStart int64
}

func (r guardedEPS) ReadAt(buf []byte, off int64) (int, error) {
	if off < r.tiffStart && off+int64(len(buf)) > 30 {
		r.t.Fatalf("read of %d bytes at %d touches PostScript section", len(buf), off)
	}
	return r.Reader.ReadAt(buf, off)
}

func TestBinaryEPS(t *testing.T) {
	pixels := image.NewRGBA(image.Rect(0, 0, 2, 1))
	red := color.RGBA{R: 255, A: 255}
	pixels.SetRGBA(1, 0, red)
	var buf bytes.Buffer
	if err := tiff.Encode(&buf, pixels, nil); err != nil {
		t.Fatal(err)
	}
	ps := []byte(header + "%%BeginPreview: 1 1 1 1\n% ff\n%%EndPreview\n")
	data := binaryEPS(ps, buf.Bytes())
	cfg, err := eps.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width != 2 || cfg.Height != 1 {
		t.Fatalf("config %+v, %v", cfg, err)
	}
	img, err := picsetgo.DecodeReader(guardedEPS{bytes.NewReader(data), t, int64(30 + len(ps))})
	if err != nil {
		t.Fatal(err)
	}
	if img.Format != "eps" || img.Meta["previewEncoding"] != "tiff" || img.Bounds() != pixels.Bounds() || color.RGBAModel.Convert(img.At(1, 0)) != red {
		t.Fatalf("got %+v", img)
	}
	// Corrupt the section table while keeping the actual TIFF intact.
	for _, field := range []struct {
		offset int
		value  uint32
	}{
		{4, 0xffffffff}, {8, 0xffffffff}, {20, 0xffffffff}, {24, 0xffffffff},
		{8, uint32(len(ps) + 1)}, // PostScript overlaps the TIFF
		{24, 8},                  // TIFF directory outside the declared preview
	} {
		bad := bytes.Clone(data)
		binary.LittleEndian.PutUint32(bad[field.offset:], field.value)
		if _, err := picsetgo.Decode(bad); err == nil {
			t.Errorf("accepted field at %d with value %d", field.offset, field.value)
		}
	}
	img, err = picsetgo.Decode(binaryEPS(ps, nil))
	if err != nil || img.Meta["previewEncoding"] != "epsi" {
		t.Fatalf("wrapped EPSI: %+v, %v", img, err)
	}
}

func TestNoPreview(t *testing.T) {
	for _, src := range []string{"%!PS-Adobe-3.0\n%%Title: EPSF-3.0", "%!PS-Adobe-3.0\nshowpage", "other"} {
		if (eps.Decoder{}).Match([]byte(src)) {
			t.Fatalf("claimed %q", src)
		}
	}
	nested := "%%BeginDocument: inner.eps\n" + header + "%%BeginPreview: 1 1 1 1\n% 00\n%%EndPreview\n"
	for _, data := range [][]byte{[]byte(header + "showpage"), []byte(header + nested), binaryEPS([]byte(header), nil)} {
		img, err := picsetgo.Decode(data)
		var de *picsetgo.DecodeError
		if img != nil || !errors.As(err, &de) || de.Format != "eps" || !errors.Is(err, eps.ErrNoPreview) {
			t.Fatalf("got %+v, %v", img, err)
		}
	}
}

func TestMalformedEPS(t *testing.T) {
	for _, bad := range []string{
		"0 1 1 1\n% 00", "100000001 1 1 1\n% 00", "1 1 3 1\n% 00",
		"2 1 8 1\n% ff", "1 1 1 1\n% 0000", "1 1 1 1\n% 0", "1 1 1 1\n% gg",
		"1 1 1 1\n00", "1 1 1 2\n% 00", "1 1 1 1\n% 00\n% ff",
	} {
		if _, err := eps.Decode(strings.NewReader(header + "%%BeginPreview: " + bad + "\n%%EndPreview")); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	bin := binaryEPS([]byte(header), []byte("II*\x00"))
	for _, data := range [][]byte{bin[:29], bin, []byte(header + "%%BeginPreview: 1 1 1 1\n% 00\n")} {
		if _, err := picsetgo.Decode(data); err == nil {
			t.Fatal("accepted truncated preview")
		}
	}
}
