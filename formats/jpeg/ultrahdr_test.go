package jpeg_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	stdjpeg "image/jpeg"
	"math"
	"testing"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/formats/jpeg"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/decoded"
	jpegmeta "github.com/rabenauge/picsetgo/metadata/jpeg"
)

func grayJPEG(t *testing.T, width int, value byte) []byte {
	t.Helper()
	src := image.NewGray(image.Rect(0, 0, width, 1))
	for i := range src.Pix {
		src.Pix[i] = value
	}
	var b bytes.Buffer
	if err := stdjpeg.Encode(&b, src, &stdjpeg.Options{Quality: 100}); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func app(data []byte, id byte, payload string) []byte {
	b := binary.BigEndian.AppendUint16([]byte{255, 216, 255, id}, uint16(len(payload)+2))
	return append(append(b, payload...), data[2:]...)
}

func gainXMP(attrs, body string) string {
	return "http://ns.adobe.com/xap/1.0/\x00" + `<rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#"><rdf:Description xmlns:g="http://ns.adobe.com/hdr-gain-map/1.0/" g:Version="1.0" ` + attrs + `>` + body + `</rdf:Description></rdf:RDF>`
}

func ultraJPEG(t *testing.T) []byte {
	gain := app(grayJPEG(t, 1, 255), 0xe1, gainXMP(`g:HDRCapacityMax="3" g:OffsetSDR="0" g:OffsetHDR="0"`, `<g:GainMapMax><rdf:Seq><rdf:li>1</rdf:li><rdf:li>2</rdf:li><rdf:li>3</rdf:li></rdf:Seq></g:GainMapMax>`))
	directory := fmt.Sprintf(`<c:Directory xmlns:c="http://ns.google.com/photos/1.0/container/" xmlns:i="http://ns.google.com/photos/1.0/container/item/"><rdf:Seq><rdf:li><c:Item i:Semantic="Primary" i:Mime="image/jpeg" i:Padding="2"/></rdf:li><rdf:li><c:Item i:Semantic="GainMap" i:Mime="image/jpeg" i:Length="%d"/></rdf:li></rdf:Seq></c:Directory>`, len(gain))
	base := app(grayJPEG(t, 3, 255), 0xe1, gainXMP("", directory))
	base = app(base, 0xfe, "photo\xff\xd9")
	return append(append(base, 0, 0), gain...)
}

func TestUltraHDRJPEG(t *testing.T) {
	data := ultraJPEG(t)
	img, err := picsetgo.DecodeBySignature(data)
	if err != nil {
		t.Fatal(err)
	}
	if img.Format != "jpeg" || img.At(0, 0) != (color.Gray{Y: 255}) {
		t.Fatal("lost base image")
	}
	h, ok := img.Image.(interface {
		PremultipliedRGBAFloat32At(int, int) (float32, float32, float32, float32)
	})
	if !ok {
		t.Fatal("missing linear HDR access")
	}
	if r, g, b, a := h.PremultipliedRGBAFloat32At(2, 0); r != 2 || g != 4 || b != 8 || a != 1 {
		t.Fatal(r, g, b, a)
	}
	m, err := decoded.FromImage(img)
	if err != nil || m.HDR == nil || m.HDR.IsHDR == nil || !*m.HDR.IsHDR {
		t.Fatalf("decoded HDR: %+v %v", m, err)
	}
}

func TestUltraHDRJPEGMetadata(t *testing.T) {
	data := ultraJPEG(t)
	m, err := (jpegmeta.Adapter{}).Read(t.Context(), bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if m.Variant != "Ultra HDR" || m.HDR == nil || m.HDR.IsHDR == nil || !*m.HDR.IsHDR {
		t.Fatalf("variant=%q HDR=%+v", m.Variant, m.HDR)
	}
	g := m.HDR.GainMap
	if g == nil || g.Standard != "XMP" || g.GainMapMax != [3]float64{1, 2, 3} || g.Gamma != [3]float64{1, 1, 1} || g.Offset+g.Size != len(data) || g.Width != 1 || g.Channels != 1 {
		t.Fatalf("gain metadata %+v", g)
	}
	if b := m.Native[len(m.Native)-1]; b.Source != "GainMap" || b.Standard != "XMP" || !bytes.Contains(b.Data, []byte("GainMapMax")) {
		t.Fatal("missing gain XMP")
	}
}

func TestUltraHDRJPEGCollectionAndBudget(t *testing.T) {
	data := ultraJPEG(t)
	c, err := picsetgo.OpenCollectionBytes(data)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if c.Len() != 2 || c.Entries()[1].Kind != "gainMap" {
		t.Errorf("entries %+v", c.Entries())
	} else {
		g, err := c.Decode(1)
		if err != nil || g.Bounds().Dx() != 1 || g.At(0, 0) != (color.Gray{Y: 255}) {
			t.Fatalf("gain image %v %v", g, err)
		}
	}
	// Each tiny grayscale JPEG retains one padded 8x8 plane.
	if _, err := (jpeg.Decoder{}).DecodeLimited(data, picsetgo.DecodeLimits{MaxDecodedBytes: 127}); !errors.Is(err, picsetgo.ErrDecodeLimit) {
		t.Errorf("aggregate budget: %v", err)
	}
}

func TestUltraHDRJPEGFallback(t *testing.T) {
	data := ultraJPEG(t)
	for _, bad := range [][]byte{data[:len(data)-1], bytes.Replace(data, []byte(`HDRCapacityMax="3"`), []byte(`HDRCapacityMax="0"`), 1)} {
		img, err := picsetgo.DecodeBySignature(bad)
		if err != nil || img.Bounds().Dx() != 3 || len(img.Warnings) == 0 || img.Meta["gainMap"] != nil {
			t.Fatalf("bad auxiliary data: %v %v", img, err)
		}
	}
}

func TestUltraHDRISO(t *testing.T) {
	const iso = "urn:iso:std:iso:ts:21496:-1\x00\x00\x00\x00\x00"
	// ISO 21496-1, one channel, linear 4x gain at white.
	b := []byte(iso + "\x40")
	for _, v := range []int32{0, 2, -1, 2, 1, 0, 0} {
		b = binary.BigEndian.AppendUint32(b, uint32(v))
		b = binary.BigEndian.AppendUint32(b, 1)
	}
	base := app(grayJPEG(t, 3, 255), 0xe2, iso)
	gain := app(grayJPEG(t, 1, 255), 0xe2, string(b))
	gain = app(gain, 0xe1, gainXMP(`g:HDRCapacityMax="3" g:GainMapMax="3"`, ""))
	data := append(base, gain...)
	img, err := picsetgo.DecodeBySignature(data)
	if err != nil {
		t.Fatal(err)
	}
	h, ok := img.Image.(*jpeg.UltraHDRImage)
	if !ok || h.Parameters.Standard != "ISO 21496-1" || h.Parameters.GainMapMin != [3]float64{-1, -1, -1} {
		t.Fatalf("ISO %+v", img.Meta)
	}
	if r, g, b, a := h.RGBAFloat32At(0, 0); r != 4 || g != 4 || b != 4 || a != 1 {
		t.Fatal(r, g, b, a)
	}
}

func TestUltraHDROrientation(t *testing.T) {
	base := app(taggedJPEG(t, binary.BigEndian, 6), 0xe1, gainXMP("", ""))
	gain := app(grayJPEG(t, 1, 255), 0xe1, gainXMP(`g:HDRCapacityMax="2" g:GainMapMax="2"`, ""))
	data := append(base, gain...)
	img, err := picsetgo.DecodeBySignature(data)
	if err != nil {
		t.Fatal(err)
	}
	rotated := img.AutoOrient(data)
	hdr, ok := rotated.Image.(interface {
		PremultipliedRGBAFloat32At(int, int) (float32, float32, float32, float32)
	})
	if !ok || rotated.Bounds().Dx() != 2 || rotated.AutoOrient(data) != rotated {
		t.Fatal("rotation lost HDR")
	}
	r, _, _, _ := hdr.PremultipliedRGBAFloat32At(0, 2)
	if r < 3.4 || r > 3.6 {
		t.Fatalf("rotated white value %v", r)
	}
}

func TestUltraHDRProtectAuxiliaryData(t *testing.T) {
	data := ultraJPEG(t)
	var dst bytes.Buffer
	err := (jpegmeta.Adapter{}).Sanitize(t.Context(), bytes.NewReader(data), &dst, metadata.StripMetadata)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(dst.Bytes(), []byte("photo\xff\xd9")) {
		t.Fatal("private comment retained")
	}
	img, err := picsetgo.DecodeBySignature(dst.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	h, ok := img.Image.(*jpeg.UltraHDRImage)
	if !ok || h.Parameters.GainMapMax != [3]float64{1, 2, 3} || h.Parameters.Offset+h.Parameters.Size != dst.Len() {
		t.Fatalf("lost gain image: %+v", img.Meta)
	}
}

func TestUltraHDRInterpolatesBeforeGamma(t *testing.T) {
	base := image.NewGray(image.Rect(0, 0, 3, 1))
	base.Pix[1] = 255
	gain := image.NewGray(image.Rect(0, 0, 2, 1))
	gain.Pix[1] = 255
	h := jpeg.UltraHDRImage{Image: base, GainMap: gain, Parameters: metadata.GainMapMetadata{GainMapMax: [3]float64{2, 2, 2}, Gamma: [3]float64{0.5, 1, 2}}}
	r, g, b, a := h.RGBAFloat32At(1, 0)
	if math.Abs(float64(r)-math.Sqrt2) > 1e-5 || g != 2 || math.Abs(float64(b)-math.Exp2(math.Sqrt2)) > 1e-5 || a != 1 {
		t.Fatal(r, g, b, a)
	}
}

func TestUltraHDRMPF(t *testing.T) {
	gain := app(grayJPEG(t, 1, 255), 0xe1, gainXMP(`g:HDRCapacityMax="2" g:GainMapMax="2"`, ""))
	// A TIFF MP Entry table points past padding following the first EOI.
	for _, order := range []binary.ByteOrder{binary.LittleEndian, binary.BigEndian} {
		raw := grayJPEG(t, 2, 128)
		b := make([]byte, 58)
		copy(b, "II")
		if order == binary.BigEndian {
			copy(b, "MM")
		}
		order.PutUint16(b[2:], 42)
		order.PutUint32(b[4:], 8)
		order.PutUint16(b[8:], 1)
		order.PutUint16(b[10:], 0xb002)
		order.PutUint16(b[12:], 7)
		order.PutUint32(b[14:], 32)
		order.PutUint32(b[18:], 26)
		order.PutUint32(b[46:], uint32(len(gain)))
		order.PutUint32(b[50:], uint32(len(raw)-2+len(b)+3))
		base := app(raw, 0xe2, "MPF\x00"+string(b))
		data := append(append(base, 0, 0, 0), gain...)
		img, err := picsetgo.DecodeBySignature(data)
		if err != nil || img.Meta["gainMap"] == nil {
			t.Fatalf("MPF %v: %v %v", order, img, err)
		}
	}
}

func TestUltraHDRRGBGain(t *testing.T) {
	var buf bytes.Buffer
	src := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for y := range 8 {
		for x := range 8 {
			src.SetRGBA(x, y, color.RGBA{R: 255, G: 128, B: 0, A: 255})
		}
	}
	if err := stdjpeg.Encode(&buf, src, &stdjpeg.Options{Quality: 100}); err != nil {
		t.Fatal(err)
	}
	base := app(grayJPEG(t, 8, 255), 0xe1, gainXMP("", ""))
	gain := app(buf.Bytes(), 0xe1, gainXMP(`g:HDRCapacityMax="2" g:GainMapMax="2" g:OffsetSDR="0" g:OffsetHDR="0"`, ""))
	img, err := picsetgo.DecodeBySignature(append(base, gain...))
	if err != nil {
		t.Fatal(err)
	}
	h, ok := img.Image.(*jpeg.UltraHDRImage)
	if !ok || h.Parameters.Channels != 3 {
		t.Fatalf("RGB gain %+v", img.Meta)
	}
	if r, g, b, a := h.RGBAFloat32At(3, 0); r < 3.9 || math.Abs(float64(g)-2) > 0.05 || b > 1.05 || a != 1 {
		t.Fatal(r, g, b, a)
	}
}

func TestUltraHDRNoFalsePositive(t *testing.T) {
	base := grayJPEG(t, 3, 200)
	gain := grayJPEG(t, 1, 128)
	for _, data := range [][]byte{base, append(bytes.Clone(base), gain...), app(base, 0xfe, "http://ns.adobe.com/hdr-gain-map/1.0/")} {
		img, err := picsetgo.DecodeBySignature(data)
		if err != nil || len(img.Warnings) != 0 || img.Meta["gainMap"] != nil {
			t.Fatalf("ordinary JPEG %+v %v", img, err)
		}
	}
}
