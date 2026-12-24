package netpbm

import (
	"testing"

	"github.com/rabenauge/picsetgo"
)

func TestSignatureRecognizesSupportedMagicAndSeparator(t *testing.T) {
	matcher, ok := any(Decoder{}).(picsetgo.SignatureMatcher)
	if !ok {
		t.Fatal("NetPBM must identify its signature before heuristic decoders")
	}
	for _, kind := range []byte("1234567FfHh") {
		// A truncated magic is still recognizable; decoding reports the error.
		if !matcher.MatchSignature([]byte{'P', kind}) {
			t.Errorf("missing truncated P%c signature", kind)
		}
		for _, separator := range []byte{' ', '\t', '\n', '\r', '\v', '\f'} {
			if !matcher.MatchSignature([]byte{'P', kind, separator}) {
				t.Errorf("missing P%c signature with separator %q", kind, separator)
			}
		}
	}
	for _, data := range [][]byte{nil, []byte("P"), []byte("P0\n"), []byte("P8\n"), []byte("PFX"), []byte("PHX"), []byte("Photo"), []byte("P6x"), []byte("P70")} {
		if matcher.MatchSignature(data) {
			t.Errorf("unexpected signature match for %q", data)
		}
	}
}
