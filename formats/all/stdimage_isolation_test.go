package all_test

import (
	"bytes"
	"errors"
	"image"
	"testing"
)

func TestAllDoesNotEnableExtraStandardRegistrations(t *testing.T) {
	for _, prefix := range []string{"RIFF\x04\x00\x00\x00ACON", "\x53\x80\xf6\x34", "qoif", "farbfeld", "icns", "DDS ", "TIM2", "\xff\x0a", "II\xbc\x01", "\xabKTX 20\xbb\r\n\x1a\n", "#?RADIANCE\n"} {
		if _, _, err := image.Decode(bytes.NewBufferString(prefix)); !errors.Is(err, image.ErrFormat) {
			t.Fatalf("formats/all registered %q with image: %v", prefix, err)
		}
	}
}
