package c64raw

import (
	"context"
	"strings"
	"testing"
	"unsafe"
)

func TestRawHeaderOwnsModeAndTimingStrings(t *testing.T) {
	backing := strings.Repeat("x", 1<<20) + "standard-charpal"
	o := Options{ModeID: backing[len(backing)-16 : len(backing)-3], VideoStandard: backing[len(backing)-3:]}
	d, err := DecodeContext(context.Background(), make([]byte, 512), o)
	if err != nil {
		t.Fatal(err)
	}
	if d.Header.ModeID != o.ModeID || unsafe.StringData(d.Header.ModeID) == unsafe.StringData(o.ModeID) {
		t.Error("decoded mode retains caller backing")
	}
	if d.Header.VideoStandard != o.VideoStandard || unsafe.StringData(d.Header.VideoStandard) == unsafe.StringData(o.VideoStandard) {
		t.Error("decoded timing retains caller backing")
	}
}
