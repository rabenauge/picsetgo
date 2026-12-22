package gif

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	stdgif "image/gif"
	"os"
	"path/filepath"
	"testing"

	"github.com/rabenauge/picsetgo"
)

type animationFixture struct {
	name       string
	loop       int
	background color.NRGBA
	bounds     []image.Rectangle
	delays     []int
	disposal   []byte
	raw, shown [][]string
}

var animationFixtures = []animationFixture{
	{
		name: "disposal-opaque.gif", loop: 2, background: color.NRGBA{20, 210, 40, 255},
		bounds: []image.Rectangle{image.Rect(0, 0, 4, 3), image.Rect(1, 1, 3, 2), image.Rect(0, 0, 1, 2), image.Rect(3, 2, 4, 3)},
		delays: []int{3, 7, 11, 13}, disposal: []byte{1, 3, 2, 1},
		raw:   [][]string{{"RRRR", "RRRR", "RRRR"}, {"YY"}, {"B", "B"}, {"K"}},
		shown: [][]string{{"RRRR", "RRRR", "RRRR"}, {"RRRR", "RYYR", "RRRR"}, {"BRRR", "BRRR", "RRRR"}, {"GRRR", "GRRR", "RRRK"}},
	},
	{
		name: "disposal-transparent.gif", loop: -1,
		bounds: []image.Rectangle{image.Rect(0, 0, 4, 3), image.Rect(0, 0, 2, 1), image.Rect(2, 1, 3, 2), image.Rect(3, 2, 4, 3)},
		delays: []int{2, 5, 9, 17}, disposal: []byte{1, 2, 3, 1},
		raw:   [][]string{{"R...", "....", "...."}, {".Y"}, {"B"}, {"G"}},
		shown: [][]string{{"R...", "....", "...."}, {"RY..", "....", "...."}, {"....", "..B.", "...."}, {"....", "....", "...G"}},
	},
}

func TestGIFAnimationFixtures(t *testing.T) {
	for _, fixture := range animationFixtures {
		t.Run(fixture.name, func(t *testing.T) {
			path := filepath.Join("..", "..", "testimgs", "gif", fixture.name)
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			original := bytes.Clone(data)
			for _, entry := range []string{"bytes", "reader", "file"} {
				t.Run(entry, func(t *testing.T) {
					var decoded *picsetgo.Image
					var err error
					switch entry {
					case "bytes":
						decoded, err = picsetgo.Decode(data)
					case "reader":
						decoded, err = picsetgo.DecodeReader(bytes.NewReader(data))
					case "file":
						decoded, err = picsetgo.DecodeFile(path)
					}
					if err != nil {
						t.Fatal(err)
					}
					if decoded.Format != "gif" || len(decoded.Frames) != 4 || len(decoded.Warnings) != 0 {
						t.Fatalf("format=%q frames=%d warnings=%v", decoded.Format, len(decoded.Frames), decoded.Warnings)
					}
					if decoded.Meta["width"] != 4 || decoded.Meta["height"] != 3 || decoded.Meta["frames"] != 4 {
						t.Fatalf("metadata=%v", decoded.Meta)
					}
					assertGIFGrid(t, decoded.Image, fixture.bounds[0], fixture.raw[0])
					for i, frame := range decoded.Frames {
						if frame.Delay != fixture.delays[i] {
							t.Fatalf("frame %d delay=%d, want %d", i, frame.Delay, fixture.delays[i])
						}
						assertGIFGrid(t, frame.Image, fixture.bounds[i], fixture.raw[i])
					}
				})
			}
			if !bytes.Equal(data, original) {
				t.Fatal("decode changed input bytes")
			}
			current, err := os.ReadFile(path)
			if err != nil || !bytes.Equal(current, original) {
				t.Fatalf("decode changed source file: %v", err)
			}
		})
	}
}

func TestGIFAnimationPlaybackAfterExport(t *testing.T) {
	for _, fixture := range animationFixtures {
		t.Run(fixture.name, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join("..", "..", "testimgs", "gif", fixture.name))
			if err != nil {
				t.Fatal(err)
			}
			original := bytes.Clone(data)
			decoded, err := picsetgo.Decode(data)
			if err != nil {
				t.Fatal(err)
			}
			exported, err := picsetgo.EncodeGIF(decoded)
			if err != nil {
				t.Fatal(err)
			}
			for _, stage := range []struct {
				name string
				data []byte
			}{{"source", data}, {"exported", exported}} {
				t.Run(stage.name, func(t *testing.T) {
					g, err := stdgif.DecodeAll(bytes.NewReader(stage.data))
					if err != nil {
						t.Fatal(err)
					}
					if len(g.Image) != 4 || g.Config.Width != 4 || g.Config.Height != 3 {
						t.Fatalf("frames=%d screen=%dx%d", len(g.Image), g.Config.Width, g.Config.Height)
					}
					if !bytes.Equal(g.Disposal, fixture.disposal) {
						t.Fatalf("disposal=%v, want %v", g.Disposal, fixture.disposal)
					}
					// This player is checked against literal grids also verified by
					// Pillow, not against Picsetgo's own decoded or exported pixels.
					canvas := image.NewNRGBA(image.Rect(0, 0, 4, 3))
					background := color.NRGBA{}
					if palette, ok := g.Config.ColorModel.(color.Palette); ok && int(g.BackgroundIndex) < len(palette) {
						background = color.NRGBAModel.Convert(palette[g.BackgroundIndex]).(color.NRGBA)
					}
					if fixture.background.A != 0 {
						draw.Draw(canvas, canvas.Bounds(), image.NewUniform(background), image.Point{}, draw.Src)
					}
					cycles := 1
					if fixture.loop >= 0 {
						cycles = 2
					}
					for cycle := 0; cycle < cycles; cycle++ {
						for i, frame := range g.Image {
							if g.Delay[i] != fixture.delays[i] {
								t.Fatalf("frame %d delay=%d, want %d", i, g.Delay[i], fixture.delays[i])
							}
							previous := bytes.Clone(canvas.Pix)
							draw.Draw(canvas, frame.Bounds(), frame, frame.Bounds().Min, draw.Over)
							assertGIFGrid(t, canvas, canvas.Bounds(), fixture.shown[i])
							clear := background
							for _, c := range frame.Palette {
								if _, _, _, alpha := c.RGBA(); alpha == 0 {
									clear = color.NRGBA{}
								}
							}
							switch g.Disposal[i] {
							case stdgif.DisposalBackground:
								draw.Draw(canvas, frame.Bounds(), image.NewUniform(clear), image.Point{}, draw.Src)
							case stdgif.DisposalPrevious:
								copy(canvas.Pix, previous)
							}
						}
						// Begin another loop with the existing canvas: a full opaque
						// first frame must reset all prior visible pixels.
					}
					if g.LoopCount != fixture.loop {
						t.Fatalf("loop count=%d, want %d", g.LoopCount, fixture.loop)
					}
				})
			}
			for i, frame := range decoded.Frames {
				assertGIFGrid(t, frame.Image, fixture.bounds[i], fixture.raw[i])
			}
			if !bytes.Equal(data, original) {
				t.Fatal("decode or export changed input")
			}
		})
	}
}

func TestGIFRejectsTruncatedLaterFrames(t *testing.T) {
	data, err := os.ReadFile("../../testimgs/gif/disposal-opaque.gif")
	if err != nil {
		t.Fatal(err)
	}
	// Every prefix lacks either a complete image/extension block or the trailer.
	for end := 0; end < len(data); end++ {
		if decoded, err := (Decoder{}).Decode(data[:end]); err == nil || decoded != nil {
			t.Fatalf("accepted prefix %d/%d: image=%v error=%v", end, len(data), decoded, err)
		}
	}
}

func TestGIFExcessDataInLaterFrameWarnsAndKeepsFirstFrame(t *testing.T) {
	data, err := os.ReadFile("../../testimgs/gif/trailing-second-frame.gif")
	if err != nil {
		t.Fatal(err)
	}
	original := bytes.Clone(data)
	// Verify the intended trigger independently of Picsetgo's fallback.
	if _, err := stdgif.DecodeAll(bytes.NewReader(data)); err == nil || err.Error() != "gif: too much image data" {
		t.Fatalf("standard decoder error=%v, want excess image data", err)
	}
	decoded, err := picsetgo.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	// Compatibility handling intentionally recovers only the first image.
	// It must not silently present the incomplete animation as a full decode.
	if len(decoded.Warnings) != 1 || decoded.Warnings[0] != trailingImageDataWarning {
		t.Fatalf("warnings=%v", decoded.Warnings)
	}
	if decoded.Format != "gif" || len(decoded.Frames) != 1 || decoded.Frames[0].Delay != 3 || decoded.Meta["frames"] != 1 {
		t.Fatalf("format=%q frames=%v metadata=%v", decoded.Format, decoded.Frames, decoded.Meta)
	}
	assertGIFGrid(t, decoded.Image, image.Rect(0, 0, 4, 3), []string{"RRRR", "RRRR", "RRRR"})
	assertGIFGrid(t, decoded.Frames[0].Image, image.Rect(0, 0, 4, 3), []string{"RRRR", "RRRR", "RRRR"})
	if !bytes.Equal(data, original) {
		t.Fatal("compatibility decode changed input")
	}
}

func assertGIFGrid(t *testing.T, img image.Image, bounds image.Rectangle, rows []string) {
	t.Helper()
	if img.Bounds() != bounds || len(rows) != bounds.Dy() {
		t.Fatalf("bounds=%v, want %v (%d rows)", img.Bounds(), bounds, len(rows))
	}
	colors := map[byte]color.NRGBA{
		'.': {}, 'K': {0, 0, 0, 255}, 'R': {240, 20, 30, 255},
		'G': {20, 210, 40, 255}, 'B': {30, 60, 230, 255}, 'Y': {250, 220, 10, 255},
	}
	for y, row := range rows {
		if len(row) != bounds.Dx() {
			t.Fatalf("grid row %d has width %d, want %d", y, len(row), bounds.Dx())
		}
		for x := range row {
			want, ok := colors[row[x]]
			if !ok {
				t.Fatalf("unknown grid color %q", row[x])
			}
			got := color.NRGBAModel.Convert(img.At(bounds.Min.X+x, bounds.Min.Y+y)).(color.NRGBA)
			if got.A == 0 {
				got = color.NRGBA{}
			}
			if got != want {
				t.Fatalf("pixel(%d,%d)=%v, want %v (grid %v)", bounds.Min.X+x, bounds.Min.Y+y, got, want, rows)
			}
		}
	}
}

func TestCollectionDisplayedFrames(t *testing.T) {
	for _, fixture := range animationFixtures {
		t.Run(fixture.name, func(t *testing.T) {
			c, err := picsetgo.OpenCollection(filepath.Join("..", "..", "testimgs", "gif", fixture.name))
			if err != nil {
				t.Fatal(err)
			}
			defer c.Close()
			if c.Len() != len(fixture.shown) {
				t.Fatal(c.Entries())
			}
			// Nonsequential reads must start from the correct playback state.
			for _, i := range []int{3, 0, 2, 1, 3} {
				frame, err := c.Decode(i)
				if err != nil {
					t.Fatal(err)
				}
				assertGIFGrid(t, frame.Image, image.Rect(0, 0, 4, 3), fixture.shown[i])
			}
		})
	}
}

func TestCollectionBrokenSecondFrame(t *testing.T) {
	c, err := picsetgo.OpenCollection("../../testimgs/gif/trailing-second-frame.gif")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if _, err := c.Decode(0); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Decode(1); err == nil {
		t.Fatal("invalid second frame silently replaced")
	}
}
