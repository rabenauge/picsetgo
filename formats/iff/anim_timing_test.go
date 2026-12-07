package iff

import (
	"bytes"
	"image/gif"
	"math"
	"slices"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func timedANIMForTest(t *testing.T, firstHeader []byte, laterTicks ...uint32) []byte {
	t.Helper()
	var extra []testChunk
	if firstHeader != nil {
		extra = append(extra, testChunk{"ANHD", firstHeader})
	}
	base := makeIFFBitmapForTestWithChunks(t, "ILBM", 8, 1, 1, 0, 0, 0, 0, nil, extra, []byte{0, 0})
	forms := [][]byte{base}
	for _, ticks := range laterTicks {
		forms = append(forms, animTestForm("ILBM", testChunk{"ANHD", animTestHeader(1, ticks)}, testChunk{"DLTA", animTestDelta()}))
	}
	return animTestFile(forms...)
}

func TestANIMRoundsElapsedTimeThroughGIF(t *testing.T) {
	for _, tc := range []struct {
		name        string
		ticks       uint32
		wantTotal   int
		wantPattern []int
	}{
		{"one tick", 1, 100, []int{2, 1, 2}},
		{"two ticks", 2, 200, []int{3, 4, 3}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			first := animTestHeader(0, tc.ticks)
			first[0] = 0
			ticks := make([]uint32, 59)
			for i := range ticks {
				ticks[i] = tc.ticks
			}
			img, err := picsetgo.Decode(timedANIMForTest(t, first, ticks...))
			if err != nil {
				t.Fatal(err)
			}
			data, err := picsetgo.EncodeGIF(img)
			if err != nil {
				t.Fatal(err)
			}
			got, err := gif.DecodeAll(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			total := 0
			for _, delay := range got.Delay {
				total += delay
			}
			if total != tc.wantTotal || !slices.Equal(got.Delay, slices.Repeat(tc.wantPattern, 20)) {
				t.Fatalf("60 frames at %d ticks: total %d cs, want %d cs; frame delays %v", tc.ticks, total, tc.wantTotal, got.Delay)
			}
		})
	}
}

func TestANIMDefaultDelayPreservesFractionalTime(t *testing.T) {
	img, err := picsetgo.Decode(timedANIMForTest(t, nil, 1, 0, 1, 3, 1))
	if err != nil {
		t.Fatal(err)
	}
	var got []int
	for _, f := range img.Frames {
		got = append(got, f.Delay)
	}
	if want := []int{10, 2, 10, 1, 5, 2}; !slices.Equal(got, want) {
		t.Fatalf("delays = %v, want %v", got, want)
	}
}

func TestANIMMaximumRelativeTime(t *testing.T) {
	const want uint64 = 7_158_278_825
	img, err := picsetgo.Decode(timedANIMForTest(t, nil, math.MaxUint32))
	if want > math.MaxInt {
		if err == nil {
			t.Fatalf("accepted frame delay too long for int: %d", img.Frames[1].Delay)
		}
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	if got := img.Frames[1].Delay; uint64(got) != want {
		t.Fatalf("maximum relative time decoded to %d cs, want %d", got, want)
	}
}

func TestANIMLongDelaysThroughGIF(t *testing.T) {
	for _, tc := range []struct {
		ticks uint32
		delay int
	}{
		{39_321, 65_535},
		{39_322, 65_537},
	} {
		img, err := picsetgo.Decode(timedANIMForTest(t, nil, tc.ticks))
		if err != nil {
			t.Fatal(err)
		}
		if got := img.Frames[1].Delay; got != tc.delay {
			t.Fatalf("%d ticks decoded to %d cs, want %d", tc.ticks, got, tc.delay)
		}
		data, err := picsetgo.EncodeGIF(img)
		if tc.delay > math.MaxUint16 {
			if err == nil {
				t.Fatalf("GIF export accepted unrepresentable delay %d cs", tc.delay)
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		g, err := gif.DecodeAll(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		if g.Delay[1] != tc.delay {
			t.Fatalf("exported GIF delay = %d cs, want %d", g.Delay[1], tc.delay)
		}
	}
}
