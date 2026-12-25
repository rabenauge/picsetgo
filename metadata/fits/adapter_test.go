package fits

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/rabenauge/picsetgo/internal/testfixture"
	"github.com/rabenauge/picsetgo/metadata"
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

func TestRewrite(t *testing.T) {
	b := testfixture.FITS()
	var out bytes.Buffer
	a := Adapter{}
	patch := metadata.Patch{{Op: metadata.Set, Field: metadata.Title, Values: []string{"Barnard's Loop"}}, {Op: metadata.Add, Field: metadata.Comments, Values: []string{"three"}}}
	if err := a.Rewrite(t.Context(), bytes.NewReader(b), &out, patch); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(b[4*2880:], out.Bytes()[4*2880:]) || !bytes.Equal(b[:3*2880], out.Bytes()[:3*2880]) {
		t.Fatal("unrelated data changed")
	}
	m, err := a.Read(t.Context(), &out)
	if err != nil || m.Fields[metadata.Title][0] != "Barnard's Loop" || len(m.Fields[metadata.Comments]) != 3 {
		t.Fatal(m, err)
	}
}

func TestCardLimits(t *testing.T) {
	a := Adapter{}
	if a.Capabilities().FieldConstraints[metadata.Title].MaxBytes != 68 {
		t.Error("missing card limit")
	}
	for _, v := range []string{"a\nb", "München", strings.Repeat("'", 35)} {
		if err := a.ValidatePatch(metadata.Patch{{Op: metadata.Set, Field: metadata.Title, Values: []string{v}}}); !errors.Is(err, metadata.ErrInvalidPatch) {
			t.Fatal(v, err)
		}
	}
}
