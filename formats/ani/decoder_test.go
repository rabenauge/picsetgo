package ani

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/png"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/ani"
)

func words(v ...uint32) []byte {
	var out []byte
	for _, w := range v {
		out = binary.LittleEndian.AppendUint32(out, w)
	}
	return out
}

func chunk(id string, payload []byte) []byte {
	b := append([]byte(id), words(uint32(len(payload)))...)
	b = append(b, payload...)
	if len(payload)%2 != 0 {
		b = append(b, 0)
	}
	return b
}

func form(kind string, chunks ...[]byte) []byte {
	return append([]byte(kind), bytes.Join(chunks, nil)...)
}

func aheader(n, steps, rate, flags uint32) []byte {
	return chunk("anih", words(36, n, steps, 0, 0, 0, 0, rate, flags))
}

func icon(t *testing.T, width int, hotspot int, c color.NRGBA) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, width, width))
	img.SetNRGBA(0, 0, c)
	return iconFromImage(t, img, hotspot)
}

func iconFromImage(t *testing.T, img image.Image, hotspot int) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	dir := []byte{0, 0, 2, 0, 1, 0, byte(img.Bounds().Dx()), byte(img.Bounds().Dy()), 0, 0, byte(hotspot), 0, 0, 0}
	if hotspot < 0 {
		dir[2], dir[10], dir[12] = 1, 1, 32
	}
	dir = append(dir, words(uint32(b.Len()), 22)...)
	return chunk("icon", append(dir, b.Bytes()...))
}

func animation(header []byte, frames [][]byte, extras ...[]byte) []byte {
	list := chunk("LIST", form("fram", frames...))
	return chunk("RIFF", form("ACON", append(append([][]byte{header}, extras...), list)...))
}

func TestSequenceAndStepTiming(t *testing.T) {
	red, blue := color.NRGBA{R: 255, A: 255}, color.NRGBA{B: 255, A: 255}
	icons := [][]byte{icon(t, 2, -1, red), chunk("JUNK", []byte{1}), icon(t, 2, 1, blue)}
	for _, flags := range []uint32{1, 3} {
		data := animation(aheader(2, 4, 6, flags), icons, chunk("seq ", words(1, 0, 1, 1)), chunk("rate", words(1, 1, 1, 6)))
		cfg, err := DecodeConfig(bytes.NewReader(data))
		if err != nil || cfg.Width != 2 || cfg.Height != 2 {
			t.Fatalf("DecodeConfig = %v, %v", cfg, err)
		}
		raw, err := Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		img := raw.(*picsetgo.Image)
		if len(img.Frames) != 4 || img.Format != "ani" || img.Image != img.Frames[0].Image {
			t.Fatalf("unexpected primary or animation: %+v", img)
		}
		for i, want := range []color.NRGBA{blue, red, blue, blue} {
			pixel := color.NRGBAModel.Convert(img.Frames[i].Image.At(0, 0))
			if pixel != want || img.Frames[i].Delay != []int{2, 1, 2, 10}[i] {
				t.Fatalf("step %d: pixel %v delay %d", i, pixel, img.Frames[i].Delay)
			}
		}
		meta := img.Meta
		if meta["frameCount"] != 4 || meta["sourceFrameCount"] != 2 || meta["hotspotX"] != 1 || meta["hotspotY"] != 0 || !slices.Equal(meta["sequence"].([]int), []int{1, 0, 1, 1}) || !slices.Equal(meta["ratesJiffies"].([]uint32), []uint32{1, 1, 1, 6}) {
			t.Fatalf("metadata = %v", meta)
		}
		sources := meta["sourceFrames"].([]map[string]any)
		if sources[0]["format"] != "ico" || sources[0]["hotspotX"] != nil || sources[1]["format"] != "cur" || sources[1]["hotspotX"] != 1 {
			t.Fatalf("source metadata = %v", sources)
		}
	}
}

func TestDefaultTimingAndSourceOrder(t *testing.T) {
	a := icon(t, 2, 0, color.NRGBA{G: 255, A: 255})
	b := icon(t, 2, 1, color.NRGBA{B: 255, A: 255})
	data := animation(aheader(2, 2, 2, 1), [][]byte{a, b})
	img, err := picsetgo.DecodeBySignature(data)
	if err != nil || img == nil {
		t.Fatalf("decode = %v, %v", img, err)
	}
	if img.Frames[0].Delay != 3 || img.Frames[1].Delay != 4 || img.Meta["defaultRateJiffies"] != uint32(2) || img.Meta["hotspotX"] != 0 || !slices.Equal(img.Meta["sequence"].([]int), []int{0, 1}) {
		t.Fatalf("delays or metadata = %v, %v", img.Frames, img.Meta)
	}
	if (Decoder{}).MatchSignature(chunk("RIFF", []byte("WEBP"))) || (Decoder{}).MatchSignature([]byte("RIFF")) {
		t.Fatal("matched another RIFF form or incomplete signature")
	}
}

func TestRejectInvalidAnimations(t *testing.T) {
	i := icon(t, 2, 0, color.NRGBA{A: 255})
	icons := [][]byte{i}
	head := aheader(1, 1, 6, 1)
	valid := animation(head, icons)
	limits := slices.Clone(valid)
	binary.LittleEndian.PutUint32(limits[4:], uint32(len(valid))-10)
	badPad := chunk("JUNK", []byte{5})[:9]
	cases := map[string][]byte{
		"short RIFF":                   valid[:len(valid)-1],
		"RIFF size":                    limits,
		"wrong header size":            animation(chunk("anih", words(35, 1, 1, 0, 0, 0, 0, 6, 1)), icons),
		"missing frames":               animation(head, nil),
		"zero steps":                   animation(aheader(1, 0, 6, 1), icons),
		"extra icons":                  animation(head, [][]byte{i, i}),
		"raw bitmap variant":           animation(aheader(1, 1, 6, 0), icons),
		"no sequence for steps":        animation(aheader(1, 2, 6, 1), icons),
		"sequence flagged but missing": animation(aheader(1, 1, 6, 3), icons),
		"out of range sequence":        animation(head, icons, chunk("seq ", words(math.MaxUint32))),
		"short sequence":               animation(head, icons, chunk("seq ", nil)),
		"long rate":                    animation(head, icons, chunk("rate", words(1, 2))),
		"duplicate header":             animation(head, icons, head),
		"duplicate rate":               animation(head, icons, chunk("rate", words(1)), chunk("rate", words(2))),
		"too many steps":               animation(aheader(1, math.MaxUint32, 6, 1), icons),
		"bad icon":                     animation(head, [][]byte{chunk("icon", []byte{0, 0})}),
		"missing subchunk pad":         animation(head, [][]byte{i, badPad}),
	}
	for name, input := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := (Decoder{}).Decode(input); err == nil {
				t.Fatal("Decode accepted invalid animation")
			}
			if _, err := DecodeConfig(bytes.NewReader(input)); err == nil {
				t.Fatal("DecodeConfig accepted invalid animation")
			}
		})
	}
}

func TestAggregatePixelLimits(t *testing.T) {
	i := icon(t, 256, 0, color.NRGBA{A: 255})
	const count = 1526 // 1526 * 256 * 256 exceeds the 100M aggregate pixel limit.
	seq := chunk("seq ", make([]byte, count*4))
	sources := make([][]byte, count)
	for j := range sources {
		sources[j] = i
	}
	for _, data := range [][]byte{
		animation(aheader(1, count, 6, 3), [][]byte{i}, seq),
		animation(aheader(count, 1, 6, 3), sources, chunk("seq ", words(0))),
	} {
		if _, err := (Decoder{}).Decode(data); err == nil || !strings.Contains(err.Error(), "limit") {
			t.Fatalf("expected pixel limit failure; got %v", err)
		}
	}
}

func TestMixedSizesPreserveCoordinatesOnTransparentCanvas(t *testing.T) {
	red := color.NRGBA{R: 255, A: 255}
	data := animation(aheader(2, 2, 6, 1), [][]byte{icon(t, 2, 0, red), icon(t, 3, 2, red)})
	cfg, err := DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width != 3 || cfg.Height != 3 {
		t.Fatalf("config = %+v, %v", cfg, err)
	}
	img, err := (Decoder{}).Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds() != image.Rect(0, 0, 3, 3) || img.Frames[1].Image.Bounds() != img.Bounds() || color.NRGBAModel.Convert(img.At(0, 0)) != red {
		t.Fatalf("bad padded canvas: %v, %v", img.Bounds(), img.Frames)
	}
	if _, _, _, a := img.At(2, 2).RGBA(); a != 0 {
		t.Fatal("opaque canvas padding")
	}
}

func TestPaddedHighPrecisionFrame(t *testing.T) {
	src := image.NewNRGBA64(image.Rect(0, 0, 1, 1))
	want := color.NRGBA64{R: 0x1234, G: 0x5678, B: 0xfedd, A: 0xffff}
	src.SetNRGBA64(0, 0, want)
	data := animation(aheader(2, 2, 6, 1), [][]byte{iconFromImage(t, src, 0), icon(t, 2, 0, color.NRGBA{})})
	cfg, err := DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.ColorModel != color.NRGBA64Model {
		t.Fatalf("config %+v, error %v", cfg, err)
	}
	img, err := (Decoder{}).Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		t.Fatal(err)
	}
	back, err := png.Decode(&out)
	if err != nil {
		t.Fatal(err)
	}
	if got := color.NRGBA64Model.Convert(back.At(0, 0)); got != want {
		t.Fatalf("PNG sample %v, want %v", got, want)
	}
}

func TestUsesActualFallbackGeometryAndHotspot(t *testing.T) {
	large := icon(t, 3, 2, color.NRGBA{A: 255})
	small := icon(t, 2, 1, color.NRGBA{B: 255, A: 255})
	largePNG := slices.Clone(large[30 : 30+binary.LittleEndian.Uint32(large[22:])])
	// Keep the PNG configuration valid but damage the compressed image.
	largePNG[bytes.Index(largePNG, []byte("IDAT"))+4] ^= 0xff
	smallPNG := small[30 : 30+binary.LittleEndian.Uint32(small[22:])]
	dir := append([]byte{0, 0, 2, 0, 2, 0}, large[14:30]...)
	dir = append(dir, small[14:30]...)
	binary.LittleEndian.PutUint32(dir[18:], 38)
	binary.LittleEndian.PutUint32(dir[34:], uint32(38+len(largePNG)))
	cur := append(append(dir, largePNG...), smallPNG...)
	data := animation(aheader(1, 1, 6, 1), [][]byte{chunk("icon", cur)})
	cfg, err := DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width != 3 {
		t.Fatalf("config = %+v, %v", cfg, err)
	}
	img, err := (Decoder{}).Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds() != image.Rect(0, 0, 2, 2) || len(img.Warnings) != 1 || img.Meta["hotspotX"] != 1 {
		t.Fatalf("fallback = %v, %v, %v", img.Bounds(), img.Warnings, img.Meta)
	}
}

func TestAuthoredZeroRate(t *testing.T) {
	data := animation(aheader(1, 3, 6, 3), [][]byte{icon(t, 2, 0, color.NRGBA{})}, chunk("seq ", words(0, 0, 0)), chunk("rate", words(1, 0, 1)))
	img, err := (Decoder{}).Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if img.Frames[0].Delay != 2 || img.Frames[1].Delay != 0 || img.Frames[2].Delay != 1 {
		t.Fatalf("delays = %v", img.Frames)
	}
}

func TestMetadataStepRates(t *testing.T) {
	icons := [][]byte{icon(t, 2, -1, color.NRGBA{}), icon(t, 1, 0, color.NRGBA{})}
	for _, existing := range []bool{false, true} {
		extra := [][]byte{chunk("seq ", words(1, 0, 1)), chunk("JUNK", []byte{1})}
		if existing {
			extra = append(extra, chunk("rate", words(6, 6, 6)))
		}
		src := append(animation(aheader(2, 3, 6, 3), icons, extra...), []byte("tail")...)
		var out bytes.Buffer
		a := ani.Adapter{}
		if err := a.Rewrite(t.Context(), bytes.NewReader(src), &out, metadata.Patch{{Op: metadata.Set, Frame: new(2), Field: "frameDuration", Values: []string{"1/60s"}}}); err != nil {
			t.Fatal(err)
		}
		if !bytes.Contains(out.Bytes(), bytes.Join(icons, nil)) || !bytes.HasSuffix(out.Bytes(), []byte("tail")) || bytes.Count(out.Bytes(), []byte("rate")) != 1 {
			t.Fatal("icon or chunk changed")
		}
		f, err := parse(out.Bytes())
		if err != nil || !slices.Equal(f.Rates, []uint32{6, 6, 1}) {
			t.Fatal(f, err)
		}
		m, err := a.Read(t.Context(), &out)
		if err != nil || m.Width != 2 || m.Animation == nil || m.Animation.FrameCount != 3 || *m.Animation.FrameMetadata[0].SourceIndex != 1 || m.Animation.FrameDurations[2] != 1000.0/60 {
			t.Fatal(m, err)
		}
	}
}

func TestAnimationStorageLimits(t *testing.T) {
	a := icon(t, 2, 0, color.NRGBA{A: 255})
	b := animation(aheader(2, 2, 2, 1), [][]byte{a, a})
	cfg, err := DecodeConfig(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	n := 4 * cfg.Width * cfg.Height
	if _, err := picsetgo.DecodeWithLimits(b, picsetgo.DecodeLimits{MaxDecodedBytes: n}); !errors.Is(err, picsetgo.ErrDecodeLimit) {
		t.Fatal(err)
	}
	if im, err := picsetgo.DecodePreviewBytes(t.Context(), b, picsetgo.PreviewOptions{MaxDecodedBytes: n}); err != nil || len(im.Frames) != 0 {
		t.Fatal(err)
	}
}

func TestRepeatedStepsShareStorage(t *testing.T) {
	a := icon(t, 2, 0, color.NRGBA{A: 255})
	b := animation(aheader(1, 3, 2, 3), [][]byte{a}, chunk("seq ", words(0, 0, 0)))
	cfg, err := DecodeConfig(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	im, err := picsetgo.DecodeWithLimits(b, picsetgo.DecodeLimits{MaxDecodedBytes: 4 * cfg.Width * cfg.Height})
	if err != nil || len(im.Frames) != 3 || im.Frames[0].Image != im.Frames[2].Image {
		t.Fatalf("shared frame: %v", err)
	}
}

func TestCollectionPlayback(t *testing.T) {
	data := animation(aheader(2, 3, 6, 3), [][]byte{icon(t, 2, 0, color.NRGBA{G: 255, A: 255}), icon(t, 3, 1, color.NRGBA{R: 255, A: 255})}, chunk("seq ", words(1, 0, 1)))
	c, err := picsetgo.OpenCollectionBytes(data)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	info, err := c.Info(2)
	if err != nil || info.Delay != 10 || c.Len() != 3 {
		t.Fatal(info, err)
	}
	img, err := c.Decode(1)
	if err != nil || img.Bounds().Dx() != 3 || len(img.Frames) != 0 {
		t.Fatal(img, err)
	}
}
