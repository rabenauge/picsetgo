package jpeg2000_test

import (
	"bytes"
	"context"
	"errors"
	"image"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func TestPreviewBudgetAndFullSize(t *testing.T) {
	for _, name := range []string{"jp2", "j2k"} {
		src := image.NewGray(image.Rect(0, 0, 256, 128))
		for i := range src.Pix {
			src.Pix[i] = byte(i*11 + i/256)
		}
		data, err := picsetgo.EncodeBytes(&picsetgo.Image{Image: src}, name, nil)
		if err != nil {
			t.Fatal(err)
		}
		opts := picsetgo.PreviewOptions{MaxWidth: 31, MaxHeight: 20}
		img, err := picsetgo.DecodePreviewBytes(context.Background(), data, opts)
		if err != nil || img.Bounds().Size() != image.Pt(31, 15) || img.Meta["width"] != 256 || img.Meta["height"] != 128 {
			t.Fatalf("%s preview: %v %v", name, img, err)
		}
		opts.MaxDecodedBytes = 256 * 128 * 4
		reduced, err := picsetgo.DecodePreviewBytes(t.Context(), data, opts)
		if err != nil || !bytes.Equal(reduced.Image.(*image.NRGBA).Pix, img.Image.(*image.NRGBA).Pix) {
			t.Fatalf("%s reduced workspace: %v", name, err)
		}
		opts.FullSize = true
		if _, err := picsetgo.DecodePreviewBytes(t.Context(), data, opts); !errors.Is(err, picsetgo.ErrDecodeLimit) {
			t.Fatalf("%s full budget: %v", name, err)
		}
		opts.FullSize = false
		opts.MaxPixels = 256*128 - 1
		if _, err := picsetgo.DecodePreviewBytes(t.Context(), data, opts); !errors.Is(err, picsetgo.ErrDecodeLimit) {
			t.Fatalf("%s pixel budget: %v", name, err)
		}
		opts.MaxPixels = 0
		opts.MaxDecodedBytes = 256*128*4 - 1
		if _, err := picsetgo.DecodePreviewBytes(context.Background(), data, opts); !errors.Is(err, picsetgo.ErrDecodeLimit) {
			t.Fatalf("%s budget: %v", name, err)
		}
		opts.FullSize = true
		opts.MaxDecodedBytes = 0
		img, err = picsetgo.DecodePreviewBytes(context.Background(), data, opts)
		if err != nil || img.Bounds() != src.Bounds() || !bytes.Equal(img.Image.(*image.Gray).Pix, src.Pix) {
			t.Fatalf("%s full size: %v", name, err)
		}
	}
}
