package psd

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"github.com/rabenauge/picsetgo"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"slices"
	"testing"
)

// These fixtures are generated here from the Adobe resource layout. They
// contain no third-party image or metadata bytes.
func testImageResource(id uint16, name string, payload []byte) []byte {
	be := binary.BigEndian
	buf := be.AppendUint16([]byte("8BIM"), id)
	buf = append(buf, byte(len(name)))
	buf = append(buf, name...)
	if len(buf)%2 != 0 {
		buf = append(buf, 0)
	}
	buf = be.AppendUint32(buf, uint32(len(payload)))
	buf = append(buf, payload...)
	if len(buf)%2 != 0 {
		buf = append(buf, 0)
	}
	return buf
}

func resourceDocument(resources []byte, composite bool) []byte {
	be := binary.BigEndian
	buf := append([]byte("8BPS"), 0, 1, 0, 0, 0, 0, 0, 0)
	buf = be.AppendUint16(buf, 3)
	buf = be.AppendUint32(buf, 1)
	buf = be.AppendUint32(buf, 1)
	buf = be.AppendUint16(buf, 8)
	buf = be.AppendUint16(buf, 3)
	buf = be.AppendUint32(buf, 0)
	buf = be.AppendUint32(buf, uint32(len(resources)))
	buf = append(buf, resources...)
	if composite {
		buf = append(buf, 0, 0, 0, 0, 0, 0, 1, 2, 3)
	}
	return buf
}

func testThumbnailData(format, width, height uint32, data []byte) []byte {
	be := binary.BigEndian
	stride := (width*3 + 3) &^ 3
	var buf []byte
	for _, v := range []uint32{format, width, height, stride, stride * height, uint32(len(data))} {
		buf = be.AppendUint32(buf, v)
	}
	buf = be.AppendUint16(buf, 24)
	buf = be.AppendUint16(buf, 1)
	return append(buf, data...)
}

func TestThumbnailRawSelection(t *testing.T) {
	old := testImageResource(1033, "rgb", testThumbnailData(0, 1, 2, []byte{3, 2, 1, 254, 6, 5, 4, 255}))
	current := testImageResource(1036, "xy", testThumbnailData(0, 1, 2, []byte{7, 8, 9, 254, 10, 11, 12, 255}))
	small := testImageResource(1036, "", testThumbnailData(0, 1, 1, []byte{99, 99, 99, 0}))
	for _, tc := range []struct {
		resources []byte
		want      color.NRGBA
	}{
		{old, color.NRGBA{4, 5, 6, 255}},
		{slices.Concat(old, small), color.NRGBA{4, 5, 6, 255}},
		{slices.Concat(old, current), color.NRGBA{10, 11, 12, 255}},
		{slices.Concat(current, old), color.NRGBA{10, 11, 12, 255}},
	} {
		img, err := DecodeThumbnail(bytes.NewBuffer(resourceDocument(tc.resources, false)))
		if err != nil {
			t.Fatal(err)
		}
		if got := color.NRGBAModel.Convert(img.At(0, 1)); got != tc.want {
			t.Fatalf("got %v, want %v", got, tc.want)
		}
	}
}

func TestRawThumbnailPaddedRows(t *testing.T) {
	// Five packed pixels occupy 15 bytes plus a nonzero row padding byte.
	pixels := make([]byte, 2*16)
	for i := range pixels {
		pixels[i] = byte(i)
	}
	for _, id := range []uint16{1033, 1036} {
		img, err := DecodeThumbnail(bytes.NewReader(resourceDocument(testImageResource(id, "", testThumbnailData(0, 5, 2, pixels)), false)))
		if err != nil {
			t.Fatal(err)
		}
		for y := 0; y < 2; y++ {
			for x := 0; x < 5; x++ {
				i := y*16 + 3*x
				r, g, b := pixels[i], pixels[i+1], pixels[i+2]
				if id == 1033 {
					r, b = b, r
				}
				if got := color.NRGBAModel.Convert(img.At(x, y)); got != (color.NRGBA{r, g, b, 255}) {
					t.Fatalf("ID %d (%d,%d) = %v", id, x, y, got)
				}
			}
		}
	}
}

func TestResourceMetadata(t *testing.T) {
	be := binary.BigEndian
	dpi := []byte{0, 72, 128, 0, 0, 2, 0, 1, 1, 44, 0, 0, 0, 1, 0, 1}
	version := []byte{0, 0, 0, 1, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1}
	resources := slices.Concat(
		testImageResource(1005, "ab", dpi),
		testImageResource(1057, "", version),
		testImageResource(1047, "", be.AppendUint16(nil, 7)),
		testImageResource(1053, "", []byte{0, 0, 0, 1}),
		testImageResource(1039, "", []byte("ICC")), testImageResource(1028, "", []byte("IPTC")),
		testImageResource(1058, "", []byte("EXIF")), testImageResource(1059, "", []byte("EXIF3")),
		testImageResource(1060, "", []byte("XMP")), testImageResource(65534, "", []byte{123}),
		testImageResource(1036, "", testThumbnailData(0, 1, 1, []byte{1, 2, 3, 0})),
	)
	img, err := (Decoder{}).Decode(resourceDocument(resources, true))
	if err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]any{"dpiX": 72.5, "dpiY": 300.0, "iccProfileSize": 3, "hasRealMergedData": true, "transparencyIndex": 7, "hasThumbnail": true, "thumbnailWidth": 1, "thumbnailHeight": 1} {
		if got := img.Meta[key]; got != want {
			t.Errorf("%s = %v, want %v", key, got, want)
		}
	}
	for key, want := range map[string]string{"iccProfile": "ICC", "exif": "EXIF", "exif3": "EXIF3", "iptc": "IPTC", "xmp": "XMP"} {
		if got, ok := img.Meta[key].([]byte); !ok || string(got) != want {
			t.Errorf("%s = %#v, want %q", key, got, want)
		}
	}
	if ids, ok := img.Meta["alphaIdentifiers"].([]uint32); !ok || !slices.Equal(ids, []uint32{1}) {
		t.Errorf("alphaIdentifiers = %v", img.Meta["alphaIdentifiers"])
	}
}

func TestResourceMetadataBudget(t *testing.T) {
	// Leave just three bytes in the aggregate budget. The first large field is
	// skipped and its size remains available. Later small fields still fit.
	s := resourceState{meta: make(map[string]any), metadataBytes: maxMetadataBytes - 3}
	data := slices.Concat(testImageResource(1039, "", []byte("omitted")), testImageResource(1060, "", []byte("XML")), testImageResource(1028, "", []byte("omitted")))
	r, err := openCursor(context.Background(), bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	for r.remaining() > 0 {
		if err := s.readBlock(r); err != nil {
			t.Fatal(err)
		}
	}
	if s.metadataBytes != maxMetadataBytes || s.meta["iccProfile"] != nil || s.meta["iptc"] != nil ||
		s.meta["metadataOmitted"] != true || s.meta["iccProfileSize"] != 7 || string(s.meta["xmp"].([]byte)) != "XML" {
		t.Errorf("metadata = %v, retained = %d", s.meta, s.metadataBytes)
	}
}

func TestResourceThumbnailsSurviveBadAlternate(t *testing.T) {
	raw := testImageResource(1033, "", testThumbnailData(0, 1, 1, []byte{2, 3, 4, 0}))
	badJPEG := testImageResource(1036, "", testThumbnailData(1, 128, 128, []byte{0, 1, 2}))
	for _, resources := range [][]byte{slices.Concat(raw, badJPEG), slices.Concat(badJPEG, raw)} {
		img, err := DecodeThumbnail(bytes.NewReader(resourceDocument(resources, false)))
		if err != nil {
			t.Fatal(err)
		}
		if got := color.NRGBAModel.Convert(img.At(0, 0)); got != (color.NRGBA{4, 3, 2, 255}) {
			t.Errorf("wrong alternate preview: %v", got)
		}
	}
}

func TestMalformedThumbnailDoesNotHideComposite(t *testing.T) {
	resource := testImageResource(1036, "", []byte{0})
	img, err := (Decoder{}).Decode(resourceDocument(resource, true))
	if err != nil {
		t.Fatal(err)
	}
	if img.Meta["hasThumbnail"] != true || img.Meta["thumbnailWidth"] != nil {
		t.Errorf("resource present with unknown dimensions, got %v", img.Meta)
	}
}

func TestBrokenResourceMetadata(t *testing.T) {
	for _, resource := range [][]byte{
		testImageResource(1057, "", []byte{0, 0, 0, 1, 1, 0xff, 0xff, 0xff, 0xff}),
		testImageResource(1057, "", []byte{0, 0, 0, 1, 13, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1}),
		testImageResource(1053, "", []byte{1}),
		testImageResource(1053, "", make([]byte, 57*4)),
		testImageResource(1047, "", []byte{0}),
		testImageResource(1005, "", make([]byte, 14)),
	} {
		if _, err := (Decoder{}).Decode(resourceDocument(resource, true)); err == nil {
			t.Fatal("accepted malformed metadata")
		}
	}
}

func jpegThumbnailFixture(t testing.TB) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 1))
	img.SetRGBA(0, 0, color.RGBA{R: 215, G: 25, B: 35, A: 255})
	img.SetRGBA(1, 0, color.RGBA{R: 215, G: 25, B: 35, A: 255})
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 100}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestJPEGThumbnail(t *testing.T) {
	payload := jpegThumbnailFixture(t)
	collection, err := picsetgo.OpenCollectionBytes(resourceDocument(testImageResource(1036, "", testThumbnailData(1, 2, 1, payload)), false))
	if err != nil || collection.Len() < 2 {
		t.Fatalf("collection: %v", err)
	}
	selected, err := collection.Decode(1)
	if err != nil || selected.Bounds().Dx() != 2 {
		t.Fatal(selected, err)
	}
	for _, id := range []uint16{1033, 1036} {
		img, err := DecodeThumbnail(bytes.NewReader(resourceDocument(testImageResource(id, "", testThumbnailData(1, 2, 1, payload)), false)))
		if err != nil {
			t.Fatal(err)
		}
		r, _, b, _ := img.At(0, 0).RGBA()
		if (r > b) != (id == 1036) {
			t.Errorf("resource %d R=%d, B=%d", id, r, b)
		}
	}
}

func TestBadThumbnailResources(t *testing.T) {
	data := testThumbnailData(0, 1, 1, []byte{1, 2, 3, 0})
	for _, offset := range []int{0, 4, 8, 12, 16, 20, 24, 26} {
		corrupt := bytes.Clone(data)
		corrupt[offset] = 0xff
		doc := resourceDocument(testImageResource(1036, "", corrupt), false)
		if _, err := DecodeThumbnail(bytes.NewReader(doc)); err == nil || errors.Is(err, ErrNoThumbnail) {
			t.Errorf("bad field %d: %v", offset, err)
		}
	}
	j := jpegThumbnailFixture(t)
	for _, d := range [][]byte{testThumbnailData(1, 1, 1, j), testThumbnailData(1, 2, 1, j[:len(j)/2]), data[:27]} {
		_, err := DecodeThumbnail(bytes.NewReader(resourceDocument(testImageResource(1036, "", d), false)))
		if err == nil || errors.Is(err, ErrNoThumbnail) {
			t.Errorf("damaged thumbnail: %v", err)
		}
	}
}

func TestMissingThumbnailAndMalformedResources(t *testing.T) {
	r := testImageResource(4321, "odd", []byte{1, 2, 3})
	if _, err := DecodeThumbnail(bytes.NewReader(resourceDocument(r, false))); !errors.Is(err, ErrNoThumbnail) {
		t.Errorf("missing: %v", err)
	}
	for n := 1; n < len(r); n++ {
		_, err := DecodeThumbnail(bytes.NewReader(resourceDocument(r[:n], false)))
		if err == nil || errors.Is(err, ErrNoThumbnail) {
			t.Errorf("truncated at %d: %v", n, err)
		}
	}
	bad := bytes.Clone(r)
	bad[0] = 0
	if _, err := DecodeThumbnail(bytes.NewReader(resourceDocument(bad, false))); err == nil {
		t.Fatal("bad resource signature accepted")
	}
}

type thumbnailCountReader struct {
	*bytes.Reader
	read int
}

func (r *thumbnailCountReader) Read(p []byte) (int, error) {
	n, err := r.Reader.Read(p)
	r.read += n
	return n, err
}

func (r *thumbnailCountReader) ReadAt(p []byte, off int64) (int, error) {
	n, err := r.Reader.ReadAt(p, off)
	r.read += n
	return n, err
}

func BenchmarkThumbnailExtraction(b *testing.B) {
	const width, height = 160, 128
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	raw := make([]byte, height*width*3)
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			px := color.RGBA{R: uint8(x), G: uint8(y), B: byte(x ^ y), A: 255}
			img.SetRGBA(x, y, px)
			offset := (y*width + x) * 3
			raw[offset], raw[offset+1], raw[offset+2] = px.R, px.G, px.B
		}
	}
	var encoded bytes.Buffer
	if err := jpeg.Encode(&encoded, img, nil); err != nil {
		b.Fatal(err)
	}
	xmp := testImageResource(1060, "", make([]byte, 1<<20))
	for _, tc := range []struct {
		name   string
		format uint32
		data   []byte
	}{{"JPEG", 1, encoded.Bytes()}, {"Raw", 0, raw}} {
		b.Run(tc.name, func(b *testing.B) {
			doc := resourceDocument(slices.Concat(xmp, testImageResource(1036, "", testThumbnailData(tc.format, width, height, tc.data))), false)
			b.ReportAllocs()
			read := int64(0)
			for b.Loop() {
				r := &thumbnailCountReader{Reader: bytes.NewReader(doc)}
				if _, err := DecodeThumbnail(r); err != nil {
					b.Fatal(err)
				}
				read += int64(r.read)
			}
			b.ReportMetric(float64(read)/float64(b.N), "read-B/op")
		})
	}
}

func TestThumbnailSkipsUnneededResources(t *testing.T) {
	resources := slices.Concat(testImageResource(1060, "", make([]byte, 1<<20)), testImageResource(1036, "", testThumbnailData(0, 1, 1, []byte{1, 2, 3, 0})))
	for _, run := range []func(io.Reader) error{
		func(r io.Reader) error { _, err := DecodeThumbnail(r); return err },
		func(r io.Reader) error { _, err := DecodeConfig(r); return err },
	} {
		r := &thumbnailCountReader{Reader: bytes.NewReader(resourceDocument(resources, true))}
		if err := run(r); err != nil {
			t.Fatal(err)
		}
		if r.read > 128 {
			t.Errorf("read %d bytes for config/thumbnail alongside large XMP", r.read)
		}
	}
}

func FuzzThumbnailResources(f *testing.F) {
	f.Add(testImageResource(1036, "", testThumbnailData(0, 1, 1, []byte{1, 2, 3, 0})))
	f.Add(testImageResource(65534, "ab", []byte{123}))
	f.Fuzz(func(t *testing.T, resources []byte) {
		if len(resources) > 1<<20 {
			t.Skip()
		}
		_, _ = DecodeThumbnail(io.LimitReader(bytes.NewReader(resourceDocument(resources, false)), int64(len(resources))+34))
	})
}
