package exiforient

import (
	"bytes"
	"testing"

	"github.com/rabenauge/picsetgo/internal/testfixture"
)

func TestTruncatedAndDamagedOrientation(t *testing.T) {
	b := testfixture.OrientedPNG(t, 6)
	pos := bytes.Index(b, []byte("eXIf"))
	if pos < 4 || Read("png", b) != 6 {
		t.Fatal("missing orientation")
	}
	for n := 0; n < pos+34; n++ {
		if got := Read("png", b[:n]); got != 1 {
			t.Fatalf("truncated at %d: %d", n, got)
		}
	}
	b[pos+22] = 8 // Change a valid tag without updating its CRC.
	if Read("png", b) != 1 {
		t.Fatal("accepted corrupt EXIF")
	}
	for _, format := range []string{"jpeg", "png", "tiff", "webp"} {
		for _, data := range []string{"II*\x00\xff\xff\xff\xff", "\x89PNG\r\n\x1a\n\xff\xff\xff\xffeXIf0000", "RIFF\x0c\x00\x00\x00WEBPEXIF\xff\xff\xff\xff", "\xff\xd8\xff\xe1\xff\xff"} {
			if Read(format, []byte(data)) != 1 {
				t.Fatal(format)
			}
		}
	}
}
