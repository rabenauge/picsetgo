package fits

import (
	"bytes"
	"context"
	"errors"
	"testing"

	"github.com/rabenauge/picsetgo/internal/testfixture"
)

func TestHeaderOnly(t *testing.T) {
	b := testfixture.FITS()[:4*2880]
	m, err := (Adapter{}).Read(t.Context(), bytes.NewBuffer(b))
	if err != nil || m.FITS.HDU != 2 || m.FITS.Keywords["OBJECT"][0] != "M 31 / O'Brien" {
		t.Fatal(m, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := (Adapter{}).Read(ctx, bytes.NewReader(b)); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestMultipleHeaderBlocks(t *testing.T) {
	cards := []string{"SIMPLE  = T", "BITPIX  = 8", "NAXIS   = 2", "NAXIS1  = 1", "NAXIS2  = 1"}
	for range 36 {
		cards = append(cards, "HISTORY calibrated")
	}
	cards = append(cards, "COMMENT = observation / edited", "OBJECT  = 'IC 434'")
	b := testfixture.FITSHDU(nil, cards...)
	m, err := (Adapter{}).Read(t.Context(), bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	k := m.FITS.Keywords
	if len(k["HISTORY"]) != 36 || k["OBJECT"][0] != "IC 434" || k["COMMENT"][0] != "= observation / edited" || !bytes.Equal(m.Native[0].Data, b) {
		t.Fatal(k)
	}
}
