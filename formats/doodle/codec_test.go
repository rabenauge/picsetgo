package doodle

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func TestDoodleActualFilesAndRegisteredRoundtrip(t *testing.T) {
	const fixtureDir = "../../testimgs/doodle"
	data, err := os.ReadFile(filepath.Join(fixtureDir, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Cases []struct {
			Name, File, DataSHA256, IndicesSHA256 string
		}
	}
	if err := json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	if len(fixture.Cases) != 24 {
		t.Fatalf("incomplete actual Doodle format coverage: %d", len(fixture.Cases))
	}
	for _, c := range fixture.Cases {
		t.Run(c.Name, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join(fixtureDir, c.File))
			if err != nil {
				t.Fatal(err)
			}
			if fmt.Sprintf("%x", sha256.Sum256(data)) != c.DataSHA256 {
				t.Fatal("reference Doodle file changed")
			}
			if !(Decoder{}).Match(data) {
				t.Fatal("actual Doodle not detected")
			}
			decoded, err := picsetgo.Decode(data)
			if err != nil {
				t.Fatal(err)
			}
			pixels, ok := decoded.Image.(*image.Paletted)
			if !ok || decoded.Format != "doodle" || pixels.Bounds() != image.Rect(0, 0, 320, 200) || fmt.Sprintf("%x", sha256.Sum256(pixels.Pix)) != c.IndicesSHA256 {
				t.Fatal("actual decoded Doodle native codes differ")
			}
			var out bytes.Buffer
			if err := picsetgo.Encode(&out, decoded, "doodle", nil); err != nil {
				t.Fatal(err)
			}
			again, err := (Decoder{}).Decode(out.Bytes())
			if err != nil {
				t.Fatal(err)
			}
			if fmt.Sprintf("%x", sha256.Sum256(again.Image.(*image.Paletted).Pix)) != c.IndicesSHA256 {
				t.Error("registered exact encoder changed native codes")
			}
		})
	}
}

type shortWriter struct{}

func (shortWriter) Write(p []byte) (int, error) { return len(p) - 1, nil }

type closedSource struct{ *image.NRGBA }

func (closedSource) Valid() bool { return false }

func TestDoodleEncoderBoundaries(t *testing.T) {
	palette := make(color.Palette, 16)
	for i, c := range defaultPalette() {
		palette[i] = c
	}
	src := image.NewPaletted(image.Rect(7, 11, 327, 211), palette)
	src.SetColorIndex(7, 11, 1)
	img := &picsetgo.Image{Image: src, Format: "doodle"}
	var out bytes.Buffer
	if err := (Encoder{}).Encode(&out, img, nil); err != nil {
		t.Fatal(err)
	}
	// One white foreground pixel in an otherwise black cell: screen $10,
	// first bitmap row $80, regardless of the source rectangle's origin.
	if out.Len() != 9218 || out.Bytes()[2] != 0x10 || out.Bytes()[1026] != 0x80 {
		t.Fatal("incorrect Hires cell packing")
	}
	// A native code remains the same even when the display color is customized.
	palette[1] = color.NRGBA{R: 23, G: 41, B: 98, A: 255}
	var custom bytes.Buffer
	if err := (Encoder{}).Encode(&custom, img, nil); err != nil || !bytes.Equal(custom.Bytes(), out.Bytes()) {
		t.Fatalf("native color identity changed: %v", err)
	}
	if err := (Encoder{}).Encode(shortWriter{}, img, nil); !errors.Is(err, io.ErrShortWrite) {
		t.Fatalf("short writer: %v", err)
	}
	for _, w := range []io.Writer{nil, (*bytes.Buffer)(nil)} {
		if err := (Encoder{}).Encode(w, img, nil); err == nil {
			t.Fatal("nil writer accepted")
		}
	}
	src.SetColorIndex(8, 11, 2)
	var rejected bytes.Buffer
	err := (Encoder{}).Encode(&rejected, img, nil)
	var validation *picsetgo.EncodeValidationError
	if !errors.As(err, &validation) || rejected.Len() != 0 || validation.Issues[0].Code != "c64-cell-colors" || validation.Issues[0].X != 0 || validation.Issues[0].Y != 0 {
		t.Fatalf("three-color cell should fail before output: %v", err)
	}
}

func TestDoodleRejectsClosedSource(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 320, 200))
	for i := 3; i < len(src.Pix); i += 4 {
		src.Pix[i] = 255
	}
	var out bytes.Buffer
	if err := (Encoder{}).Encode(&out, &picsetgo.Image{Image: closedSource{src}}, nil); err == nil || out.Len() != 0 {
		t.Fatalf("closed source accepted: %v", err)
	}
}

func TestDoodleLayoutMetadataAndErrors(t *testing.T) {
	data := make([]byte, 9218)
	data[1] = 0x5c
	data[2] = 0x16
	data[1001] = 0xa9
	data[1026] = 0x80
	data[9025] = 1
	for i := 1002; i < 1026; i++ {
		data[i] = byte(i - 1001)
	}
	data[9026] = 0xcc
	before := bytes.Clone(data)
	d, e := (Decoder{}).Decode(data)
	if e != nil {
		t.Fatal(e)
	}
	p := d.Image.(*image.Paletted)
	if p.ColorIndexAt(0, 0) != 1 || p.ColorIndexAt(1, 0) != 6 || p.ColorIndexAt(319, 199) != 10 || p.ColorIndexAt(318, 199) != 9 {
		t.Error("Doodle screen/bitmap layout differs")
	}
	if d.Meta["loadAddress"] != "$5c00" || !bytes.Equal(d.Meta["padding"].([]byte), data[1002:1026]) || !bytes.Equal(d.Meta["trailer"].([]byte), data[9026:]) {
		t.Error("Doodle padding/trailer metadata lost", d.Meta)
	}
	d.Meta["padding"].([]byte)[0] ^= 255
	if !bytes.Equal(data, before) {
		t.Error("source bytes borrowed by mutable metadata")
	}
	reader, e := Decode(bytes.NewReader(data))
	if e != nil || reader.Bounds() != p.Bounds() {
		t.Error("reader interface", e)
	}
	for _, bad := range [][]byte{nil, data[:2], data[:9217], append(bytes.Clone(data), 0), append([]byte{0, 0x20}, data[2:]...)} {
		if (Decoder{}).Match(bad) {
			t.Error("malformed Doodle matched", len(bad))
		}
		if _, e := (Decoder{}).Decode(bad); e == nil {
			t.Error("malformed Doodle decoded", len(bad))
		}
	}
	img := image.NewNRGBA(image.Rect(0, 0, 320, 200))
	for i := 3; i < len(img.Pix); i += 4 {
		img.Pix[i] = 255
	}
	img.SetNRGBA(0, 0, color.NRGBA{R: 23, G: 41, B: 98, A: 255})
	for _, input := range []*picsetgo.Image{nil, {Image: image.NewNRGBA(image.Rect(0, 0, 1, 1))}, {Image: img}} {
		var out bytes.Buffer
		if e := (Encoder{}).Encode(&out, input, nil); e == nil || out.Len() != 0 {
			t.Error("invalid source wrote Doodle output", e)
		}
	}
	var out bytes.Buffer
	bg := uint8(0)
	if e := (Encoder{}).Encode(&out, d, &picsetgo.C64EncodeOptions{Background: &bg}); e == nil || out.Len() != 0 {
		t.Error("Hires accepted global background option")
	}
}
