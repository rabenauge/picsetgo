package all_test

import (
	"bytes"
	"encoding/base64"
	"errors"
	"image/color"
	"testing"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/testfixture"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/all"
	"github.com/rabenauge/picsetgo/metadata/decoded"
)

func TestJPEGLSAndScitexCT(t *testing.T) {
	reg, err := all.NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	b := testfixture.JPEGLS()
	// SOF55 follows a long APP segment and a comment.
	pre := append([]byte("\xff\xd8\xff\xe1\x01\x02"), make([]byte, 256)...)
	pre = append(pre, "\xff\xfe\x00\x07Proof"...)
	for _, tc := range []struct {
		key      string
		data     []byte
		channels int
		field    metadata.Field
		value    string
	}{{"jpegls", append(pre, b[2:]...), 3, metadata.Comments, "Proof"}, {"sct", testfixture.ScitexCT(), 4, metadata.Title, "Press proof"}} {
		t.Run(tc.key, func(t *testing.T) {
			b := tc.data
			info, err := picsetgo.Identify(b)
			if err != nil || info.Format != tc.key || info.Width != 3 || info.Height != 2 {
				t.Fatal(info, err)
			}
			img, err := picsetgo.DecodeReader(bytes.NewReader(b))
			if err != nil || img.Format != tc.key {
				t.Fatal(img, err)
			}
			if tc.key == "sct" && (img.At(0, 0) != (color.CMYK{255, 245, 235, 225}) || img.At(2, 1) != (color.CMYK{213, 203, 193, 183})) {
				t.Fatal(img.At(0, 0), img.At(2, 1))
			}
			key, err := all.Detect(t.Context(), bytes.NewReader(b), int64(len(b)))
			if err != nil || key != tc.key {
				t.Fatal(key, err)
			}
			m, err := reg.Read(t.Context(), key, bytes.NewReader(b))
			if err != nil {
				t.Fatal(err)
			}
			dm, err := decoded.FromImage(img)
			if err != nil {
				t.Fatal(err)
			}
			for _, v := range []*metadata.Metadata{m, dm} {
				if v.Technical == nil || v.Technical.ChannelCount != tc.channels || v.Technical.BitDepth != 8 || len(v.Fields[tc.field]) != 1 || v.Fields[tc.field][0] != tc.value {
					t.Fatal(v)
				}
			}
			if _, err := picsetgo.DecodeWithLimits(b, picsetgo.DecodeLimits{MaxPixels: 5}); !errors.Is(err, picsetgo.ErrDecodeLimit) {
				t.Fatal(err)
			}
			if _, err := picsetgo.Decode(b[:len(b)-1]); err == nil {
				t.Fatal("truncated file")
			}
		})
	}
}

func TestJPEGLSScans(t *testing.T) {
	// CharLS 2.4.2, identical RGB samples in planar, line and sample order.
	for _, src := range []string{
		"/9j/9wARCAACAAMDAREAAhEAAxEA/9oACAEBAAAAAEsDxP/aAAgBAgAAAAClAAlw/9oACAEDAAAAANAAAKAACwD/2Q==",
		"/9j/9wARCAACAAMDAREAAhEAAxEA/9oADAMBAAIAAwAAAQBLpdAeIACRQAAAKIAACwD/2Q==",
		base64.StdEncoding.EncodeToString(testfixture.JPEGLS()),
	} {
		b, _ := base64.StdEncoding.DecodeString(src)
		img, err := picsetgo.DecodeBySignature(b)
		if err != nil || img == nil || img.Format != "jpegls" {
			t.Fatal(img, err)
		}
		for i, want := range []color.NRGBA{{255, 0, 0, 255}, {0, 255, 0, 255}, {0, 0, 255, 255}, {13, 24, 35, 255}, {0, 0, 0, 255}, {255, 255, 255, 255}} {
			if got := color.NRGBAModel.Convert(img.At(i%3, i/3)); got != want {
				t.Fatalf("%s pixel %d: %v, want %v", src, i, got, want)
			}
		}
	}
}
func TestJPEGLSPrecision(t *testing.T) {
	// CharLS 16-bit lossless with LSE and 12-bit NEAR=2.
	for _, tc := range []struct {
		src       string
		max, near int
	}{
		{"/9j/9wALEAACAAQBAREA//gADQH//wASAEMBFABA/9oACAEBAAAAAPIATDjNXUD/2Q==", 65535, 0},
		{"/9j/9wALDAACAAQBAREA/9oACAEBAAIAAPIF1A2A/9k=", 4095, 2},
	} {
		b, _ := base64.StdEncoding.DecodeString(tc.src)
		img, err := picsetgo.DecodeBySignature(b)
		if err != nil || img == nil {
			t.Fatal(err)
		}
		for x, want := range []int{tc.max, 97, 46, 233} {
			got := int(img.At(x, 1).(color.Gray16).Y)
			if v := (got*tc.max + 32767) / 65535; v < want-tc.near || v > want+tc.near {
				t.Fatal(v, want)
			}
		}
	}
}
func TestScitexChannels(t *testing.T) {
	for _, n := range []byte{1, 3} {
		b := testfixture.ScitexCT()
		b[1025], b[1027] = n, 1<<n-1
		img, err := picsetgo.Decode(b[:2048+8*int(n)])
		if err != nil {
			t.Fatal(err)
		}
		if n == 1 && img.At(2, 1) != (color.Gray{12}) || n == 3 && img.At(2, 1) != (color.NRGBA{32, 42, 52, 255}) {
			t.Fatal(img.At(2, 1))
		}
	}
}
