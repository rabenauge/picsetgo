package sct_test

import (
	"bytes"
	"testing"

	"github.com/rabenauge/picsetgo/formats/sct"
	"github.com/rabenauge/picsetgo/internal/testfixture"
)

func TestHeader(t *testing.T) {
	b := testfixture.ScitexCT()
	cfg, err := sct.DecodeConfig(bytes.NewReader(b[:2048]))
	if err != nil || cfg.Width != 3 || cfg.Height != 2 {
		t.Fatal(cfg, err)
	}
	for pos, value := range map[int]string{80: "LW", 1025: "\x02", 1056: "000000000000", 1068: "999999999999"} {
		bad := bytes.Clone(b)
		copy(bad[pos:], value)
		if _, err := sct.Decode(bytes.NewReader(bad)); err == nil {
			t.Fatal("accepted invalid header at", pos)
		}
	}
}
