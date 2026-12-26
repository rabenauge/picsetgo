package stdimage_test

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"io"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/rabenauge/picsetgo"
	_ "github.com/rabenauge/picsetgo/formats/stdimage"
	"github.com/rabenauge/picsetgo/internal/testfixture"
	stdtiff "golang.org/x/image/tiff"
)

func TestStandardFileRegistrations(t *testing.T) {
	for _, tc := range []struct {
		name, path    string
		width, height int
	}{
		{"ani", "../../testimgs/cursors/pointer.ani", 3, 3},
		{"tiff", "../../metadata/tiff/testdata/big-be.tif", 19, 7},
		{"softimagepic", "../softimagepic/testdata/qt-rgba.pic", 3, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data, err := os.ReadFile(tc.path)
			if err != nil {
				t.Fatal(err)
			}
			cfg, name, err := image.DecodeConfig(bytes.NewReader(data))
			if err != nil || name != tc.name || cfg.Width != tc.width || cfg.Height != tc.height {
				t.Fatalf("config %v %q %v", cfg, name, err)
			}
			pixels, name, err := image.Decode(bytes.NewReader(data))
			if err != nil || name != tc.name {
				t.Fatalf("decode %q %v", name, err)
			}
			wrapped, ok := pixels.(*picsetgo.Image)
			if !ok || (tc.name == "ani" && len(wrapped.Frames) != 3) {
				t.Fatalf("unexpected decoded image %T", pixels)
			}
		})
	}
}

func TestStandardICNSRegistration(t *testing.T) {
	pixels := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	want := color.NRGBA{R: 250, A: 150}
	pixels.SetNRGBA(0, 0, want)
	var buf bytes.Buffer
	buf.WriteString("icns\x00\x00\x00\x00icp4\x00\x00\x00\x00")
	if err := png.Encode(&buf, pixels); err != nil {
		t.Fatal(err)
	}
	data := buf.Bytes()
	binary.BigEndian.PutUint32(data[4:8], uint32(len(data)))
	binary.BigEndian.PutUint32(data[12:16], uint32(len(data)-8))
	decoded, format, err := image.Decode(bytes.NewReader(data))
	if err != nil || format != "icns" {
		t.Fatalf("Decode() format=%q, err=%v", format, err)
	}
	if got := color.NRGBAModel.Convert(decoded.At(0, 0)); got != want {
		t.Fatalf("pixel=%v, want %v", got, want)
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || format != "icns" || config.Width != 16 || config.Height != 16 {
		t.Fatalf("DecodeConfig()=%+v, format=%q, err=%v", config, format, err)
	}
}

func TestStandardRegistration(t *testing.T) {
	for _, tc := range sampleCases() {
		t.Run(tc.name, func(t *testing.T) {
			want, err := tc.decode(bytes.NewReader(tc.data))
			if err != nil {
				t.Fatal(err)
			}
			got, format, err := image.Decode(bytes.NewReader(tc.data))
			if err != nil {
				t.Fatal(err)
			}
			name := tc.name
			if name[0] == 'P' {
				name = "netpbm"
			}
			if format != name || !reflect.DeepEqual(got, want) {
				t.Fatalf("format=%q, want %q, image differs=%v", format, name, !reflect.DeepEqual(got, want))
			}
			cfg, cfgFormat, err := image.DecodeConfig(bytes.NewReader(tc.data))
			if err != nil || cfgFormat != format || cfg.Width != got.Bounds().Dx() || cfg.Height != got.Bounds().Dy() {
				t.Fatalf("config=%+v,format=%q,err=%v", cfg, cfgFormat, err)
			}
		})
	}
}

func TestStandardIFFRegistration(t *testing.T) {
	for _, tc := range []struct{ name, format string }{
		{"ilbm_ehb_6plane.iff", "ilbm"}, {"anim5_transparent.iff", "anim"},
	} {
		data, err := os.ReadFile("../../testimgs/iff/" + tc.name)
		if err != nil {
			t.Fatal(err)
		}
		img, format, err := image.Decode(bytes.NewReader(data))
		if err != nil || format != tc.format {
			t.Fatalf("%s: format=%q,err=%v", tc.name, format, err)
		}
		wrapped, ok := img.(*picsetgo.Image)
		if !ok || wrapped.Format != format {
			t.Fatal("standard decoder lost Picsetgo wrapper")
		}
		if format == "anim" && len(wrapped.Frames) < 2 {
			t.Fatal("animation frames lost")
		}
		cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
		if err != nil || cfg.Width != img.Bounds().Dx() || format != tc.format {
			t.Fatalf("config=%+v,format=%q,err=%v", cfg, format, err)
		}
	}
}

func TestStandardDoesNotInterceptRawScreens(t *testing.T) {
	data := bytes.Repeat([]byte{0x7f}, 960)
	if _, _, err := image.Decode(bytes.NewReader(data)); !errors.Is(err, image.ErrFormat) {
		t.Fatalf("raw data intercepted: %v", err)
	}
	if _, _, err := image.DecodeConfig(bytes.NewReader(data)); !errors.Is(err, image.ErrFormat) {
		t.Fatalf("raw config intercepted: %v", err)
	}
	if img, err := picsetgo.DecodeReader(bytes.NewReader(data)); err != nil || img.Format != "atari8-scr" {
		t.Fatalf("Picsetgo raw decode=%v,%v", img, err)
	}
}

func TestExistingStandardCodecsRetainTheirResults(t *testing.T) {
	src := image.NewGray(image.Rect(0, 0, 1, 1))
	src.SetGray(0, 0, color.Gray{Y: 80})
	for _, tc := range []struct {
		name   string
		encode func(io.Writer, image.Image) error
	}{
		{"gif", func(w io.Writer, img image.Image) error { return gif.Encode(w, img, nil) }},
		{"tiff", func(w io.Writer, img image.Image) error { return stdtiff.Encode(w, img, nil) }},
	} {
		var buf bytes.Buffer
		if err := tc.encode(&buf, src); err != nil {
			t.Fatal(err)
		}
		data := append([]byte(nil), buf.Bytes()...)
		img, format, err := image.Decode(&buf)
		if err != nil || format != tc.name {
			t.Fatalf("format=%q,err=%v", format, err)
		}
		if _, wrapped := img.(*picsetgo.Image); wrapped {
			t.Fatal("standard decoder replaced with Picsetgo adapter")
		}
		if rich, err := picsetgo.DecodeReader(bytes.NewReader(data)); err != nil || rich.Format != tc.name {
			t.Fatalf("Picsetgo adapter removed: %v,%v", rich, err)
		}
	}
	webp, err := base64.StdEncoding.DecodeString("UklGRiAAAABXRUJQVlA4TBMAAAAvAQAAEA8w//sfD/wPBxWI6H8AAA==")
	if err != nil {
		t.Fatal(err)
	}
	img, format, err := image.Decode(bytes.NewReader(webp))
	if err != nil || format != "webp" {
		t.Fatalf("WebP standard decoder=%v,%q,%v", img, format, err)
	}
	if _, wrapped := img.(*picsetgo.Image); wrapped {
		t.Fatal("WebP standard decoder replaced")
	}
	rich, err := picsetgo.DecodeReader(bytes.NewReader(webp))
	if err != nil || rich.Format != "webp" {
		t.Fatalf("WebP Picsetgo adapter=%v,%v", rich, err)
	}
	if got := color.NRGBAModel.Convert(img.At(1, 0)); got != (color.NRGBA{G: 255, A: 128}) {
		t.Fatalf("WebP alpha pixel=%v", got)
	}
	if !reflect.DeepEqual(img, rich.Image) {
		t.Fatal("WebP adapter changed pixels")
	}
}

func TestRecognizedStandardErrorsKeepFormat(t *testing.T) {
	for _, tc := range []struct {
		format string
		data   []byte
	}{
		{"tex0", []byte("TEX0")}, {"pvr", []byte("PVR\x03")}, {"sgi", []byte{1, 0xda}}, {"sunras", []byte{0x59, 0xa6, 0x6a, 0x95}}, {"gim", []byte("MIG.00.1PSP\x00")},
		{"gvr", []byte("GVRT")}, {"xvr", []byte("XVRT")},
		{"blp", []byte("BLP1")}, {"blp", []byte("BLP2")},
		{"basis", []byte("sB\x13\x00M\x00")}, {"astc", []byte("\x13\xab\xa1\x5c")}, {"pkm", []byte("PKM 10")}, {"pkm", []byte("PKM 20")},
		{"ktx1", []byte("\xabKTX 11\xbb\r\n\x1a\n")}, {"vtf", []byte("VTF\x00")},
		{"bmp", []byte("BM")}, {"qoi", []byte("qoif")}, {"dds", []byte("DDS ")}, {"farbfeld", []byte("farbfeld")},
		{"tim", []byte{0x10, 0, 0, 0}}, {"tim2", []byte("TIM2")}, {"netpbm", []byte("P6\n")}, {"ilbm", []byte("FORM\x00\x00\x00\x04ILBM")},
	} {
		img, format, err := image.Decode(bytes.NewReader(tc.data))
		var typed *picsetgo.DecodeError
		if img != nil || format != tc.format || !errors.As(err, &typed) || typed.Format != tc.format {
			t.Fatalf("Decode %s=%v,%q,%v", tc.format, img, format, err)
		}
		_, format, err = image.DecodeConfig(bytes.NewReader(tc.data))
		if err == nil || format != tc.format {
			t.Fatalf("DecodeConfig %s=%q,%v", tc.format, format, err)
		}
	}
}

func TestSegaGlobalIndexDispatch(t *testing.T) {
	// GBIX and PVRT also appear in Dreamcast and PlayStation textures.
	for _, tc := range []struct {
		payload string
		format  string
	}{
		{"GVRT", "gvr"},
		{"XVRT", "xvr"},
		{"PVRT\x08\x00\x00\x00\x00\x73", "xvr"},
		{"PVRT\x08\x00\x00\x00\x00\x01", "pvr"},
		{"PVRT\x08\x00\x00\x00\x00\x61", ""},
	} {
		for _, prefix := range []string{"", "GBIX\x04\x00\x00\x00abcd", "GCIX\x08\x00\x00\x0012345678"} {
			_, format, err := image.DecodeConfig(bytes.NewReader([]byte(prefix + tc.payload)))
			want := tc.format
			if want == "pvr" && strings.HasPrefix(prefix, "GCIX") {
				want = ""
			}
			if format != want || err == nil {
				t.Errorf("truncated %q: format=%q, err=%v, want %q", prefix+tc.payload, format, err, want)
			}
		}
	}
}

func TestStandardDCX(t *testing.T) {
	data := make([]byte, 12+128)
	copy(data, "\xb1\x68\xde\x3a\x0c")
	copy(data[12:], []byte{10, 5, 1, 1, 0, 0, 0, 0, 7})
	data[12+65], data[12+66] = 1, 2
	cfg, name, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || name != "dcx" || cfg.Width != 8 || cfg.Height != 1 {
		t.Fatalf("DecodeConfig = %+v, %q, %v", cfg, name, err)
	}
	img, name, err := image.Decode(bytes.NewReader(append(data, 0x80, 0)))
	if err != nil || name != "dcx" || !reflect.DeepEqual(cfg.ColorModel, img.ColorModel()) || color.GrayModel.Convert(img.At(0, 0)) != (color.Gray{Y: 255}) {
		t.Fatalf("Decode = %+v, %q, %v", img, name, err)
	}
}

func TestCTPKRegistration(t *testing.T) {
	b := testfixture.CTPK()
	// The package header and first descriptor suffice even on a pipe.
	cfg, key, err := image.DecodeConfig(bytes.NewBuffer(b[:64]))
	if err != nil || key != "ctpk" || cfg.Width != 8 || cfg.Height != 8 {
		t.Fatal(cfg, key, err)
	}
	img, key, err := image.Decode(bytes.NewBuffer(b))
	if err != nil || key != "ctpk" || img.At(0, 0) != (color.NRGBA{255, 0, 0, 255}) {
		t.Fatal(img, key, err)
	}
}

func TestGXTRegistration(t *testing.T) {
	b := testfixture.GXT()
	cfg, key, err := image.DecodeConfig(bytes.NewBuffer(b[:64]))
	if err != nil || key != "gxt" || cfg.Width != 4 || cfg.Height != 4 {
		t.Fatal(cfg, key, err)
	}
	img, key, err := image.Decode(bytes.NewBuffer(b))
	if err != nil || key != "gxt" || img.At(0, 1) != (color.NRGBA{4, 5, 6, 127}) {
		t.Fatal(img, key, err)
	}
}

func TestStandardNintendoRegistrations(t *testing.T) {
	for key, b := range map[string][]byte{"gtx": testfixture.GTX(), "xtx": testfixture.XTX()} {
		cfg, name, err := image.DecodeConfig(bytes.NewReader(b))
		if err != nil || name != key {
			t.Fatal(cfg, name, err)
		}
		img, name, err := image.Decode(bytes.NewReader(b))
		if err != nil || name != key || img.Bounds().Size() != image.Pt(cfg.Width, cfg.Height) || img.At(0, 0) != (color.NRGBA{17, 34, 51, 128}) {
			t.Fatal(img, name, err)
		}
	}
}
