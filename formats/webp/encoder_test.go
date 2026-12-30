package webp

import (
	"errors"
	"image"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func TestExportRejectsInvalidWebPOptions(t *testing.T) {
	img := &picsetgo.Image{Image: image.NewNRGBA(image.Rect(0, 0, 2, 1))}
	for _, invalid := range []any{
		&EncodeOptions{Quality: -1}, &EncodeOptions{Quality: 101},
		&EncodeOptions{Quality: 75, LowMemory: true}, &EncodeOptions{Quality: 75, Fast: true},
		&EncodeOptions{Fast: true, LowMemory: true}, 75,
	} {
		data, err := picsetgo.EncodeBytes(img, "webp", &picsetgo.EncodeOptions{FormatOptions: invalid})
		if !errors.Is(err, picsetgo.ErrInvalidEncodeOptions) || data != nil {
			t.Errorf("options %+v: got %d bytes and error %v", invalid, len(data), err)
		}
	}
}
