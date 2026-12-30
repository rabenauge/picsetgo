//go:build libheif && cgo

package heif_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"strings"
	"testing"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/formats/heic"
	"github.com/rabenauge/picsetgo/internal/heif/internal/testversion"
)

func TestDecodeConfigWithoutRaster(t *testing.T) {
	d := heic.Decoder{}
	data := fixture(t, "rotated", "heic")
	cfg, err := heic.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width != 2 || cfg.Height != 3 {
		t.Fatal("transformed HEIC metadata", cfg, err)
	}
	if _, err = d.DecodeConfig(data, &heic.DecodeOptions{MaxPixels: 5}); err == nil {
		t.Fatal("coded size ignored behind crop")
	}
}

func TestDecodeOptionsDefaultsAndInvalidValues(t *testing.T) {
	d := heic.Decoder{}
	data := fixture(t, "opaque", "heic")
	for _, opts := range []*heic.DecodeOptions{nil, {}, {MaxWidth: 1 << 30, MaxHeight: 1 << 30, MaxPixels: 1 << 30}, {MaxWidth: 3, MaxHeight: 2, MaxPixels: 4096}} {
		cfg, err := d.DecodeConfig(data, opts)
		if err != nil || cfg.Width != 3 || cfg.Height != 2 {
			t.Fatal("config", cfg, err)
		}
		img, err := d.DecodeWithOptions(data, opts)
		if err != nil || img == nil || img.Bounds() != image.Rect(0, 0, 3, 2) {
			t.Fatal("default/positive decode", err)
		}
	}
	for _, opts := range []*heic.DecodeOptions{{MaxWidth: -1}, {MaxHeight: -1}, {MaxPixels: -1}, {MaxMemoryBytes: -1}, {MaxWidth: 2}, {MaxHeight: 1}, {MaxPixels: 5}} {
		if _, err := d.DecodeConfig(data, opts); err == nil {
			t.Fatal("invalid metadata bounds accepted", opts)
		}
		if img, err := d.DecodeWithOptions(data, opts); img != nil || err == nil {
			t.Fatal("invalid decode bounds accepted", opts)
		}
	}
}

func TestDecodeCodedDimensionsBeforeAllocation(t *testing.T) {
	data := fixture(t, "opaque", "heic")
	at := bytes.Index(data, []byte("ispe"))
	if at < 0 {
		t.Fatal("missing ispe")
	}
	binary.BigEndian.PutUint32(data[at+8:], 4096)
	binary.BigEndian.PutUint32(data[at+12:], 4096)
	d := heic.Decoder{}
	opts := &heic.DecodeOptions{MaxPixels: 2048 * 2048}
	if _, err := d.DecodeConfig(data, opts); err == nil {
		t.Fatal("large coded image hidden by crop")
	}
	if img, err := d.DecodeWithOptions(data, opts); img != nil || err == nil {
		t.Fatal("large coded image decoded")
	}
}

func TestDecodeRasterBudgetSeparateFromMetadata(t *testing.T) {
	d := heic.Decoder{}
	data := fixture(t, "opaque", "heic")
	if !testversion.MemoryLimits {
		for _, cap := range []int{128, 2 << 20, 1 << 30} {
			opts := &heic.DecodeOptions{MaxMemoryBytes: cap}
			_, configErr := d.DecodeConfig(data, opts)
			img, decodeErr := d.DecodeWithOptions(data, opts)
			if img != nil {
				t.Fatal("unsupported explicit memory limit decoded")
			}
			for _, err := range []error{configErr, decodeErr} {
				if err == nil || !strings.Contains(err.Error(), "require libheif >= 1.20") {
					t.Fatal("old SDK must reject unsupported memory limits", err)
				}
			}
		}
		return
	}
	// The visible 3x2 raster needs 24 bytes. With a 128-byte cap metadata
	// fits, but the native codec must reject its allocation before reaching
	// the later Go plane-size checks.
	opts := &heic.DecodeOptions{MaxMemoryBytes: 128}
	cfg, err := d.DecodeConfig(data, opts)
	if err != nil || cfg.Width != 3 || cfg.Height != 2 {
		t.Fatal("metadata required native raster allocation", cfg, err)
	}
	img, err := d.DecodeWithOptions(data, opts)
	if img != nil || !errors.Is(err, picsetgo.ErrDecodeLimit) || !strings.Contains(err.Error(), "libheif decode") {
		t.Fatal("native codec allocation was not bounded", err)
	}
	for _, cap := range []int{2 << 20, 1 << 30} {
		img, err = d.DecodeWithOptions(data, &heic.DecodeOptions{MaxMemoryBytes: cap})
		if err != nil || img == nil || img.Bounds() != image.Rect(0, 0, 3, 2) {
			t.Fatal("sufficient native allowance rejected", err)
		}
	}
}

func TestDecodeConfigRejectsTruncatedInput(t *testing.T) {
	d := heic.Decoder{}
	data := fixture(t, "opaque", "heic")
	for _, n := range []int{0, 12, 24} {
		if _, err := d.DecodeConfig(data[:n], nil); err == nil {
			t.Fatal("truncated config accepted", n)
		}
		if img, err := d.DecodeWithOptions(data[:n], nil); img != nil || err == nil {
			t.Fatal("truncated raster accepted", n)
		}
	}
	if _, err := heic.DecodeConfig(nil); err == nil {
		t.Fatal("nil metadata reader accepted")
	}
}

func TestPublicRasterLimits(t *testing.T) {
	data := fixture(t, "opaque", "heic")
	for _, limits := range []picsetgo.DecodeLimits{{MaxWidth: 1}, {MaxPixels: 1}, {MaxDecodedBytes: 1}} {
		if _, err := picsetgo.DecodeWithLimits(data, limits); !errors.Is(err, picsetgo.ErrDecodeLimit) {
			t.Fatalf("limits %+v: %v", limits, err)
		}
	}
}
