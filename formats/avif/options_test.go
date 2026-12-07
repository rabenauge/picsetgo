package avif_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"io"
	"os"
	"testing"

	"github.com/rabenauge/picsetgo/formats/avif"
	"github.com/gen2brain/gav1d/av1"
)

func TestDecodeConfigWithoutRaster(t *testing.T) {
	data := fixture(t, "opaque", "avif")
	start := bytes.Index(data, []byte("mdat"))
	if start < 0 {
		t.Fatal("missing raster box")
	}
	clear(data[start+4:]) // Valid container metadata, deliberately invalid AV1.
	config, err := avif.DecodeConfig(bytes.NewReader(data))
	if err != nil || config.Width != 3 || config.Height != 2 {
		t.Fatalf("metadata: %v, %v", config, err)
	}
	if img, err := (avif.Decoder{}).Decode(data); img != nil || err == nil {
		t.Fatal("invalid raster decoded", err)
	}
	// Config follows gav1d's coded geometry, before AutoRotate.
	config, err = avif.DecodeConfig(bytes.NewReader(fixture(t, "rotated", "avif")))
	if err != nil || config.Width != 3 || config.Height != 2 {
		t.Fatal("coded rotated config", config, err)
	}
}

func TestDecodeOptionsDefaultsAndInvalidValues(t *testing.T) {
	d := avif.Decoder{}
	data := fixture(t, "opaque", "avif")
	for _, opts := range []*avif.DecodeOptions{nil, {}, {MaxWidth: 1 << 30, MaxHeight: 1 << 30, MaxPixels: 1 << 30, MaxDecodedBytes: 1 << 30}} {
		img, err := d.DecodeWithOptions(data, opts)
		if err != nil || img == nil || img.Bounds() != image.Rect(0, 0, 3, 2) {
			t.Fatal("default-compatible decode", err)
		}
	}
	for _, opts := range []*avif.DecodeOptions{{MaxWidth: -1}, {MaxHeight: -1}, {MaxPixels: -1}, {MaxDecodedBytes: -1}} {
		if _, err := d.DecodeConfig(data, opts); err == nil {
			t.Fatal("negative metadata option accepted", opts)
		}
		if img, err := d.DecodeWithOptions(data, opts); img != nil || err == nil {
			t.Fatal("negative decode option accepted", opts)
		}
	}
	for _, opts := range []*avif.DecodeOptions{{MaxWidth: 2}, {MaxHeight: 1}, {MaxPixels: 5}, {MaxDecodedBytes: 47}} {
		if img, err := d.DecodeWithOptions(data, opts); img != nil || err == nil {
			t.Fatal("undersized limit accepted", opts)
		}
	}
	img, err := d.DecodeWithOptions(data, &avif.DecodeOptions{MaxWidth: 3, MaxHeight: 2, MaxPixels: 6, MaxDecodedBytes: 48})
	if err != nil || img == nil {
		t.Fatal("exact sufficient bounds", err)
	}
}

func TestDecodeCodedDimensionsBeforeAllocation(t *testing.T) {
	data := fixture(t, "opaque", "avif")
	at := bytes.Index(data, []byte("ispe"))
	if at < 0 {
		t.Fatal("missing coded dimensions")
	}
	binary.BigEndian.PutUint32(data[at+8:], 4096)
	binary.BigEndian.PutUint32(data[at+12:], 4096)
	d := avif.Decoder{}
	opts := &avif.DecodeOptions{MaxPixels: 2048 * 2048}
	if _, err := d.DecodeConfig(data, opts); err == nil {
		t.Fatal("oversized coded config accepted")
	}
	if img, err := d.DecodeWithOptions(data, opts); img != nil || err == nil {
		t.Fatal("oversized coded raster accepted")
	}
}

func TestDecodeFrameLimitRejectsMisleadingContainer(t *testing.T) {
	data, err := os.ReadFile("../../internal/heif/testdata/compressed512.avif")
	if err != nil {
		t.Fatal(err)
	}
	at := bytes.Index(data, []byte("ispe"))
	if at < 0 {
		t.Fatal("missing coded dimensions")
	}
	// The real AV1 frame stays 512x512; only its container claims 16x16.
	binary.BigEndian.PutUint32(data[at+8:], 16)
	binary.BigEndian.PutUint32(data[at+12:], 16)
	d := avif.Decoder{}
	for _, opts := range []*avif.DecodeOptions{{MaxPixels: 4096}, {MaxDecodedBytes: 4096 * 8}} {
		cfg, err := d.DecodeConfig(data, opts)
		if err != nil || cfg.Width != 16 || cfg.Height != 16 {
			t.Fatal("small signalled config", cfg, err)
		}
		img, err := d.DecodeWithOptions(data, opts)
		if img != nil || !errors.Is(err, av1.ErrFrameTooLarge) {
			t.Fatal("actual AV1 frame must fail at the codec allocation gate", err)
		}
	}
}

func TestDecodeRasterBudgetSeparateFromMetadata(t *testing.T) {
	data, err := os.ReadFile("../../internal/heif/testdata/compressed512.avif")
	if err != nil {
		t.Fatal(err)
	}
	d := avif.Decoder{}
	opts := &avif.DecodeOptions{MaxPixels: 512 * 512, MaxDecodedBytes: 256 << 10}
	cfg, err := d.DecodeConfig(data, opts)
	if err != nil || cfg.Width != 512 || cfg.Height != 512 {
		t.Fatal("metadata required full raster budget", cfg, err)
	}
	if img, err := d.DecodeWithOptions(data, opts); img != nil || err == nil {
		t.Fatal("undersized raster allowance accepted")
	}
	opts.MaxDecodedBytes = 512 * 512 * 8
	if img, err := d.DecodeWithOptions(data, opts); img == nil || err != nil {
		t.Fatal("sufficient raster allowance refused", err)
	}
}

func TestDecodeOptionsPreserve16BitOutput(t *testing.T) {
	data, err := os.ReadFile("testdata/hdr64.avif")
	if err != nil {
		t.Fatal(err)
	}
	d := avif.Decoder{}
	if img, err := d.DecodeWithOptions(data, &avif.DecodeOptions{MaxDecodedBytes: 64*64*8 - 1}); img != nil || err == nil {
		t.Fatal("16bit raster over budget accepted")
	}
	img, err := d.DecodeWithOptions(data, &avif.DecodeOptions{MaxDecodedBytes: 64 * 64 * 8})
	if err != nil || img == nil {
		t.Fatal(err)
	}
	if _, ok := img.Image.(*image.NRGBA64); !ok {
		t.Fatalf("16bit output lost: %T", img.Image)
	}
}

type brokenConfigReader struct{}

func (brokenConfigReader) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

func TestDecodeConfigReaderFailures(t *testing.T) {
	if _, err := avif.DecodeConfig(nil); err == nil {
		t.Fatal("nil reader accepted")
	}
	if _, err := avif.DecodeConfig(brokenConfigReader{}); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatal("reader failure lost", err)
	}
	data := fixture(t, "opaque", "avif")
	for _, n := range []int{0, 12, 24} {
		if _, err := avif.DecodeConfig(bytes.NewReader(data[:n])); err == nil {
			t.Fatal("truncated config accepted", n)
		}
	}
}
