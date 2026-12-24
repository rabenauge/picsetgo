package all_test

import (
	"errors"
	"image"
	"image/color"
	"os"
	"testing"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/formats/netpbm"
	"github.com/rabenauge/picsetgo/formats/tga"
)

func TestNetPBMSignatureWinsOverTGAHeuristic(t *testing.T) {
	data, err := os.ReadFile("../../testimgs/netpbm/tga-collision.ppm")
	if err != nil {
		t.Fatal(err)
	}
	if !(tga.Decoder{}).Match(data) {
		t.Fatal("fixture must also satisfy the TGA heuristic")
	}
	// The explicit decoder establishes that this is valid PPM input, even
	// though its header and pixels also look like a TGA header.
	if _, err := (netpbm.Decoder{}).Decode(data); err != nil {
		t.Fatalf("invalid PPM fixture: %v", err)
	}
	decoded, err := picsetgo.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if decoded.Format != "ppm" || decoded.Bounds() != image.Rect(0, 0, 3, 1) {
		t.Fatalf("format=%s bounds=%v", decoded.Format, decoded.Bounds())
	}
	for x, want := range []color.NRGBA{{1, 2, 3, 255}, {4, 5, 24, 255}, {7, 8, 9, 255}} {
		if got := color.NRGBAModel.Convert(decoded.At(x, 0)); got != want {
			t.Errorf("pixel %d=%v, want %v", x, got, want)
		}
	}

	// Corrupt recognized PPM input must report NetPBM's error, not fall
	// through to the same competing TGA heuristic.
	truncated := data[:18]
	if !(tga.Decoder{}).Match(truncated) {
		t.Fatal("truncated fixture must retain the TGA collision")
	}
	decoded, err = picsetgo.Decode(truncated)
	var decodeErr *picsetgo.DecodeError
	if decoded != nil || !errors.As(err, &decodeErr) || decodeErr.Format != "netpbm" {
		t.Fatalf("truncated PPM: image=%v error=%v", decoded, err)
	}
}

func TestPHMCollectionUsesNetPBMMetadata(t *testing.T) {
	c, err := picsetgo.OpenCollectionBytes([]byte("Ph\n# Coast\n1 1\n-1\n\x00\x3c"))
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	info, err := c.Info(0)
	if err != nil || info.Format != "phm" {
		t.Fatalf("PHM entry %+v, %v", info, err)
	}
	m, err := c.GlobalMetadata()
	if err != nil || m.Variant != "Ph" || len(m.Fields["comments"]) != 1 || m.Fields["comments"][0] != "Coast" {
		t.Fatalf("PHM metadata %+v, %v", m, err)
	}
}
