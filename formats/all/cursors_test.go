package all_test

import (
	"bytes"
	"image/color"
	"image/gif"
	"os"
	"slices"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func TestWindowsCursorFiles(t *testing.T) {
	cursor, err := picsetgo.DecodeFile("../../testimgs/cursors/dot.cur")
	if err != nil {
		t.Fatal(err)
	}
	red := color.NRGBA{234, 32, 14, 255}
	blue := color.NRGBA{39, 101, 207, 255}
	if cursor.Format != "cur" || cursor.Meta["hotspotX"] != 1 || cursor.Meta["hotspotY"] != 2 ||
		color.NRGBAModel.Convert(cursor.At(1, 1)) != red {
		t.Fatalf("cursor meta=%v pixel=%v", cursor.Meta, cursor.At(1, 1))
	}

	ani, err := picsetgo.DecodeFile("../../testimgs/cursors/pointer.ani")
	if err != nil {
		t.Fatal(err)
	}
	if ani.Format != "ani" || len(ani.Frames) != 3 || color.NRGBAModel.Convert(ani.At(2, 1)) != blue {
		t.Fatalf("primary image %s, %d frames, initial pixel %v", ani.Format, len(ani.Frames), ani.At(2, 1))
	}
	data, err := picsetgo.EncodeGIF(ani)
	if err != nil {
		t.Fatal(err)
	}
	anim, err := gif.DecodeAll(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(anim.Delay, []int{10, 20, 5}) ||
		!slices.Equal(anim.Disposal, []byte{gif.DisposalPrevious, gif.DisposalPrevious, gif.DisposalPrevious}) {
		t.Fatalf("GIF delays=%v disposals=%v", anim.Delay, anim.Disposal)
	}
	for i, frame := range anim.Image {
		wantX, want := 2, blue
		if i == 1 {
			wantX, want = 1, red
		}
		for x := range 3 {
			got := color.NRGBAModel.Convert(frame.At(x, 1)).(color.NRGBA)
			if (x == wantX && got != want) || (x != wantX && got.A != 0) {
				t.Fatalf("frame %d pixel (%d,1) = %v", i, x, got)
			}
		}
	}
}

func TestANIExplicitZeroDelay(t *testing.T) {
	data, err := os.ReadFile("../../testimgs/cursors/pointer.ani")
	if err != nil {
		t.Fatal(err)
	}
	rate := bytes.Index(data, []byte("rate"))
	if rate < 0 || rate+12 > len(data) {
		t.Fatal("missing fixture rate table")
	}
	clear(data[rate+8 : rate+12])
	img, err := picsetgo.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := picsetgo.EncodeGIF(img)
	if err != nil {
		t.Fatal(err)
	}
	g, err := gif.DecodeAll(bytes.NewReader(encoded))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(g.Delay, []int{0, 20, 5}) {
		t.Fatalf("encoded delays %v", g.Delay)
	}
}
