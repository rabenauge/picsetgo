package netpbm

import (
	"bytes"
	"image/color"
	"math"
	"slices"
	"testing"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/metadata"
)

func TestPHMGrayscaleImport(t *testing.T) {
	header := []byte("Ph\r\n#scene\r\n1 2\r\n#linear\r\n-2.0\r\n")
	cfg, err := DecodeConfig(bytes.NewReader(header))
	if err != nil || cfg.Width != 1 || cfg.Height != 2 || cfg.ColorModel != color.NRGBAModel {
		t.Fatalf("config %+v, %v", cfg, err)
	}
	// File rows are bottom first. Scale 2 maps the top value 0.5 to linear 1.
	data := append(header, 0, 0xbc, 0, 0x38)
	img, err := picsetgo.DecodeReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	comments, _ := img.Meta["comments"].([]string)
	if img.Format != "phm" || img.Meta["variant"] != "Ph" || img.Meta["scaleFactor"] != 2.0 || img.Meta["byteOrder"] != "little-endian" || !slices.Equal(comments, []string{"scene", "linear"}) {
		t.Fatalf("image %s %+v", img.Format, img.Meta)
	}
	if img.At(0, 0) != (color.NRGBA{188, 188, 188, 255}) || img.At(0, 1) != (color.NRGBA{A: 255}) || len(img.Warnings) != 1 {
		t.Fatalf("preview %v %v %v", img.At(0, 0), img.At(0, 1), img.Warnings)
	}
	report := picsetgo.AnalyzeImport(img, picsetgo.ImportSource{})
	if report.Status != picsetgo.ImportLimited || report.Source.SampleType != metadata.SampleHalfFloat || report.Source.SampleBits != 16 {
		t.Fatalf("report %+v", report)
	}
	s, err := DecodeSamplesContext(t.Context(), data, PreviewOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(s.Floats, []float32{0.5, -1}) || len(s.Warnings) != 1 || s.Warnings[0].Code != "PHM_NEGATIVE_PREVIEW_CLIPPED" || s.Header.MetadataBytes == 0 || !slices.Equal(s.Comments, []string{"scene", "linear"}) {
		t.Fatalf("samples %+v", s)
	}
}

func TestPHMRGBSamples(t *testing.T) {
	// Big endian. A leading '#' in the binary raster is sample data.
	data := []byte("PH\n2 1\n1\n\x23\x00\x00\x01\x80\x00\x3c\x00\x7b\xff\x00\x00")
	h, err := InspectSamples(data)
	if err != nil {
		t.Fatal(err)
	}
	if h.FormatID != "netpbm.phm" || h.SampleType != "float16" || h.ChannelModel != "rgb" || h.Channels != 3 || h.ByteOrder != "big-endian" {
		t.Fatalf("header %+v", h)
	}
	s, err := DecodeSamplesContext(t.Context(), data, PreviewOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(s.Floats, []float32{0x1.cp-7, 0x1p-24, 0, 1, 65504, 0}) || !math.Signbit(float64(s.Floats[2])) {
		t.Fatalf("samples %v", s.Floats)
	}
	preview, err := RenderSamplesContext(t.Context(), s, PreviewOptions{ToneMapping: "clip"})
	if err != nil || preview.NRGBAAt(1, 0) != (color.NRGBA{255, 255, 0, 255}) {
		t.Fatalf("preview %v %v", preview, err)
	}
	var out bytes.Buffer
	if err := EncodeSamplesContext(t.Context(), &out, s, SampleEncodeOptions{FormatID: "netpbm.pfm"}); err != nil {
		t.Fatal(err)
	}
	back, err := DecodeSamplesContext(t.Context(), out.Bytes(), PreviewOptions{})
	if err != nil || !slices.Equal(back.Floats, s.Floats) {
		t.Fatalf("PFM samples %v %v", back, err)
	}
}

func TestPHMRejectsInvalidInput(t *testing.T) {
	for _, data := range []string{"Ph\n1 1\n0\n\x00\x00", "Ph\n1 1\n1\n\x7c\x00", "Ph\n1 1\n1\n\x7e\x00", "Ph\n1 1\n1\n\x00", "PH\n1 1\n1\n\x00\x00", "Ph\n1 1\n1\n\x00\x00\x00"} {
		if _, err := (Decoder{}).Decode([]byte(data)); err == nil {
			t.Errorf("accepted %q", data)
		}
	}
	if _, err := DecodeConfig(bytes.NewBufferString("PH\n4096 4096\n1\n")); err == nil {
		t.Error("accepted oversized raster")
	}
}

func TestFloatMapHeaderBoundaries(t *testing.T) {
	// Config probes historically accept a PFM header ending at the scale.
	if _, err := DecodeConfig(bytes.NewBufferString("Pf\n1 1\n-1")); err != nil {
		t.Error(err)
	}
	// The short magic must not claim unrelated files with a common prefix.
	if (Decoder{}).Match([]byte("Photoshop")) {
		t.Fatal("matched an unrelated prefix")
	}
	data := []byte("Ph\n#K\xfcste\n1 1\n1\n\x20\x00")
	h, comments, err := ReadHeader(bytes.NewReader(data))
	if err != nil || h.Magic() != "Ph" || !slices.Equal(comments, []string{"Küste"}) {
		t.Fatalf("header %+v %q %v", h, comments, err)
	}
	if _, err := InspectSamples(data); err != nil {
		t.Error(err)
	}
}
