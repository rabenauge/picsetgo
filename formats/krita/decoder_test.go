package krita_test

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/png"
	"io"
	"reflect"
	"testing"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/formats/krita"
)

const kritaMediaType = "application/x-krita"

type member struct {
	name   string
	data   []byte
	method uint16
	extra  []byte
}

func archive(t *testing.T, members ...member) []byte {
	t.Helper()
	var data bytes.Buffer
	w := zip.NewWriter(&data)
	for _, m := range members {
		entry, err := w.CreateHeader(&zip.FileHeader{Name: m.name, Method: m.method, Extra: m.extra})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write(m.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return data.Bytes()
}

func projection(t *testing.T, img image.Image) []byte {
	t.Helper()
	var data bytes.Buffer
	if err := png.Encode(&data, img); err != nil {
		t.Fatal(err)
	}
	return data.Bytes()
}

func TestKritaImport(t *testing.T) {
	canvas := image.NewNRGBA64(image.Rect(0, 0, 2, 1))
	canvas.SetNRGBA64(0, 0, color.NRGBA64{R: 0x1234, G: 0x5678, B: 0x9abc, A: 0x789a})
	canvas.SetNRGBA64(1, 0, color.NRGBA64{R: 0x1357, A: 0})
	merged := member{name: "mergedimage.png", data: projection(t, canvas), method: zip.Deflate}
	mime := member{name: "mimetype", data: []byte(kritaMediaType), extra: []byte{0xfe, 0xca, 1, 0, 9}}
	manifest := member{name: "maindoc.xml", data: []byte(`<DOC editor="Krita"><IMAGE mime="application/x-kra"/></DOC>`), method: zip.Deflate}

	for _, tc := range []struct {
		name    string
		members []member
	}{
		{"native order with extra field", []member{mime, merged}},
		{"repacked ZIP", []member{merged, {name: "mimetype", data: mime.data, method: zip.Deflate}}},
		{"Krita template with empty MIME", []member{{name: "mimetype"}, manifest, merged}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := archive(t, tc.members...)
			if !((krita.Decoder{}).MatchSignature(data)) {
				t.Fatal("Krita document did not match its signature")
			}
			cfg, err := krita.DecodeConfig(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			if cfg.Width != 2 || cfg.Height != 1 || cfg.ColorModel != color.NRGBA64Model {
				t.Fatalf("unexpected configuration %+v", cfg)
			}
			img, err := picsetgo.Decode(data)
			if err != nil {
				t.Fatal(err)
			}
			if img.Format != "krita" || img.Bounds() != canvas.Bounds() {
				t.Fatalf("unexpected decoded format or bounds: %s %v", img.Format, img.Bounds())
			}
			got, ok := img.Image.(*image.NRGBA64)
			if !ok || !bytes.Equal(got.Pix, canvas.Pix) {
				t.Fatalf("decoded pixels differ: %T %v", img.Image, img.At(0, 0))
			}
			read, err := krita.Decode(bytes.NewReader(data))
			if err != nil || read.Bounds() != canvas.Bounds() {
				t.Fatalf("reader decode returned %v, %v", read, err)
			}
			seekable, err := picsetgo.DecodeReader(bytes.NewReader(data))
			if err != nil || !reflect.DeepEqual(seekable, img) {
				t.Fatalf("seekable registry decode differs from byte decode, error %v", err)
			}
			forward, err := picsetgo.DecodeReader(struct{ io.Reader }{bytes.NewReader(data)})
			if err != nil || !reflect.DeepEqual(forward, img) {
				t.Fatalf("forward-only registry decode differs from byte decode, error %v", err)
			}
		})
	}
}

func TestKritaRejectsWrongMIMEAndInvalidProjection(t *testing.T) {
	validPNG := projection(t, image.NewGray(image.Rect(0, 0, 1, 1)))
	hugePNG := bytes.Clone(validPNG)
	binary.BigEndian.PutUint32(hugePNG[16:20], 100_000_001)
	binary.BigEndian.PutUint32(hugePNG[29:33], crc32.ChecksumIEEE(hugePNG[12:29]))
	mime := member{name: "mimetype", data: []byte(kritaMediaType)}
	merged := member{name: "mergedimage.png", data: validPNG}
	d := krita.Decoder{}

	other := archive(t, member{name: "mimetype", data: []byte("image/openraster")}, merged)
	if d.MatchSignature(other) || d.Match(other) {
		t.Fatal("an OpenRaster ZIP matched Krita")
	}
	if _, err := d.Decode(other); err == nil {
		t.Fatal("decoded a non-Krita ZIP")
	}
	var recognizedOther *picsetgo.DecodeError
	if img, err := picsetgo.DecodeReader(bytes.NewReader(other)); img != nil || err == nil || errors.As(err, &recognizedOther) && recognizedOther.Format == "krita" {
		t.Fatalf("registry claimed a non-Krita ZIP: %v, %v", img, err)
	}
	other = archive(t, member{name: "maindoc.xml", data: []byte(`<DOC editor="Other"><IMAGE mime="application/x-kra"/></DOC>`)}, merged)
	if d.MatchSignature(other) {
		t.Fatal("a ZIP with unrelated XML matched Krita")
	}
	for _, tc := range []struct {
		name    string
		members []member
	}{
		{"only a thumbnail", []member{mime, {name: "preview.png", data: validPNG}}},
		{"nested projection", []member{mime, {name: "other/mergedimage.png", data: validPNG}}},
		{"duplicate projection", []member{mime, merged, merged}},
		{"duplicate MIME", []member{mime, mime, merged}},
		{"malformed PNG", []member{mime, {name: "mergedimage.png", data: []byte("broken")}}},
		{"oversized PNG header", []member{mime, {name: "mergedimage.png", data: hugePNG}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := archive(t, tc.members...)
			if img, err := d.Decode(data); img != nil || err == nil {
				t.Fatalf("Decode = %v, %v, want an error", img, err)
			}
		})
	}
	data := archive(t, mime, merged)
	// Cut off the directory after a valid Krita identification entry.
	data = data[:30+len(mime.name)+len(mime.data)]
	img, err := picsetgo.Decode(data)
	var recognized *picsetgo.DecodeError
	if img != nil || !errors.As(err, &recognized) || recognized.Format != "krita" {
		t.Fatalf("truncated Krita document returned %v, %v", img, err)
	}
}

func TestKritaRejectsBadProjectionChecksum(t *testing.T) {
	pixels := projection(t, image.NewGray(image.Rect(0, 0, 1, 1)))
	var data bytes.Buffer
	w := zip.NewWriter(&data)
	mime, err := w.CreateHeader(&zip.FileHeader{Name: "mimetype", Method: zip.Store})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := mime.Write([]byte(kritaMediaType)); err != nil {
		t.Fatal(err)
	}
	entry, err := w.CreateRaw(&zip.FileHeader{
		Name:               "mergedimage.png",
		Method:             zip.Store,
		CRC32:              crc32.ChecksumIEEE(pixels) ^ 1,
		CompressedSize64:   uint64(len(pixels)),
		UncompressedSize64: uint64(len(pixels)),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := entry.Write(pixels); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if img, err := (krita.Decoder{}).Decode(data.Bytes()); img != nil || !errors.Is(err, zip.ErrChecksum) {
		t.Fatalf("Decode = %v, %v, want ZIP checksum error", img, err)
	}
	if img, err := picsetgo.DecodeReader(bytes.NewReader(data.Bytes())); img != nil || !errors.Is(err, zip.ErrChecksum) {
		t.Fatalf("seekable DecodeReader = %v, %v, want ZIP checksum error", img, err)
	}
}

func TestKritaThumbnailEntry(t *testing.T) {
	mime := member{name: "mimetype", data: []byte(kritaMediaType)}
	canvas := member{name: "mergedimage.png", data: projection(t, image.NewGray(image.Rect(0, 0, 9, 7)))}
	thumb := member{name: "preview.png", method: zip.Deflate, data: projection(t, image.NewRGBA64(image.Rect(0, 0, 3, 2)))}
	c, err := picsetgo.OpenCollectionBytes(archive(t, mime, canvas, thumb))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	entries := c.Entries()
	if len(entries) != 2 || entries[0].Kind != picsetgo.EntryImage || entries[0].Width != 9 || entries[1].Kind != picsetgo.EntryPreview || entries[1].Name != "thumbnail" || entries[1].Width != 3 {
		t.Fatalf("entries = %+v", entries)
	}
	if _, err := c.DecodeWithLimits(1, picsetgo.DecodeLimits{MaxDecodedBytes: 24}); !errors.Is(err, picsetgo.ErrDecodeLimit) {
		t.Fatalf("expected 16-bit decode limit, got %v", err)
	}
	img, err := c.Decode(1)
	if err != nil || img.Bounds().Size() != image.Pt(3, 2) {
		t.Fatalf("thumbnail = %v, %v", img, err)
	}
	thumb.data = []byte("bad thumbnail")
	c2, err := picsetgo.OpenCollectionBytes(archive(t, mime, canvas, thumb))
	if err != nil {
		t.Fatal(err)
	}
	defer c2.Close()
	if c2.Len() != 1 {
		t.Fatalf("entries = %+v", c2.Entries())
	}
}
