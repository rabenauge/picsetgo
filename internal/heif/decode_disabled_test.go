//go:build !libheif || !cgo

package heif_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/rabenauge/picsetgo"
	_ "github.com/rabenauge/picsetgo/formats/all"
	"github.com/rabenauge/picsetgo/formats/avif"
	"github.com/rabenauge/picsetgo/formats/heic"
)

func TestDisabledNativeDecoderExplainsSetup(t *testing.T) {
	for _, format := range []string{"heic"} {
		data := []byte("\x00\x00\x00\x18ftyp" + format + "\x00\x00\x00\x00mif1" + format)
		decoded, err := picsetgo.Decode(data)
		var typed *picsetgo.DecodeError
		if decoded != nil || !errors.As(err, &typed) || typed.Format != format {
			t.Fatalf("Decode=(%v,%v), want recognized %s error", decoded, err, format)
		}
		if !strings.Contains(err.Error(), "-tags libheif") || !strings.Contains(err.Error(), "CGO_ENABLED=1") {
			t.Fatalf("missing setup instructions: %v", err)
		}
	}
}

func TestDirectDecodersRejectOtherFormats(t *testing.T) {
	for _, decoder := range []picsetgo.Decoder{heic.Decoder{}, avif.Decoder{}} {
		for _, input := range [][]byte{nil, []byte("not an image")} {
			if decoder.Match(input) {
				t.Fatalf("%s matched unrelated input", decoder.Format())
			}
			if decoded, err := decoder.Decode(input); decoded != nil || err == nil {
				t.Fatalf("%s accepted unrelated input: %v,%v", decoder.Format(), decoded, err)
			}
		}
	}
}

func TestDisabledDecoderCapabilities(t *testing.T) {
	c, ok := picsetgo.LookupCodecCapabilities("heic")
	if !ok || c.Decoder == nil || c.CanDecode {
		t.Fatalf("HEIC should be recognized without pixel decoding: %+v", c)
	}
}
