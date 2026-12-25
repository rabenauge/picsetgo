package all_test

import (
	"bytes"
	"context"
	"testing"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/testfixture"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/all"
	"github.com/rabenauge/picsetgo/metadata/decoded"
)

func TestFITSImportMetadata(t *testing.T) {
	b := testfixture.FITS()
	key, err := all.Detect(context.Background(), bytes.NewReader(b), int64(len(b)))
	if err != nil || key != "fits" {
		t.Fatal(key, err)
	}
	img, err := picsetgo.DecodeBySignature(b)
	if err != nil || img == nil || img.Format != "fits" {
		t.Fatal(img, err)
	}
	c, err := picsetgo.OpenCollectionBytes(b)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	m, err := c.Metadata(0)
	if err != nil {
		t.Fatal(err)
	}
	d, err := decoded.FromImage(img)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range []*metadata.Metadata{m.Metadata, d} {
		if v.FITS == nil || v.FITS.HDU != 2 || v.FITS.BZero != 32768 || v.FITS.PrimaryKeywords["TELESCOP"][0] != "Example 1" || v.FITS.Keywords["HISTORY"][0] != "reduced" {
			t.Fatal(v.FITS)
		}
		if v.Technical.BitDepth != 16 || v.Technical.MIMEType != "image/fits" || len(v.Fields[metadata.Comments]) != 2 || v.Fields[metadata.Title][0] != "M 31 / O'Brien" || v.Camera == nil || v.Camera.ExposureTime == nil || *v.Camera.ExposureTime != 15 {
			t.Fatalf("%+v", v)
		}
	}
	if len(m.Native) != 2 || !bytes.Equal(m.Native[1].Data, b[3*2880:4*2880]) {
		t.Fatal("native cards")
	}
	second, err := c.Metadata(1)
	if err != nil || second.FITS.HDU != 3 || second.Technical.ChannelCount != 3 || second.FITS.Keywords["EXTNAME"][0] != "RGB" {
		t.Fatal(second, err)
	}
}
