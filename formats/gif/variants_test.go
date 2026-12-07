package gif

import (
	"bytes"
	"compress/lzw"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	stdgif "image/gif"
	"testing"

	"github.com/rabenauge/picsetgo"
)

type gifFixture struct {
	screen       image.Point
	frame        image.Rectangle
	pixels       []byte
	extensions   []byte
	localPalette bool
	interlaced   bool
	blockSize    int
}

// Write the container explicitly so fixtures can exercise interlacing and
// excess pixel data, which image/gif.Encode cannot produce.
func makeGIFFixture(t *testing.T, f gifFixture) []byte {
	t.Helper()
	data := append([]byte("GIF89a"), make([]byte, 7)...)
	binary.LittleEndian.PutUint16(data[6:8], uint16(f.screen.X))
	binary.LittleEndian.PutUint16(data[8:10], uint16(f.screen.Y))
	data[10] = 0x80 // Two global colors: red and green.
	data = append(data, 255, 0, 0, 0, 255, 0)
	data = append(data, f.extensions...)
	descriptor := make([]byte, 10)
	descriptor[0] = 0x2c
	binary.LittleEndian.PutUint16(descriptor[1:3], uint16(f.frame.Min.X))
	binary.LittleEndian.PutUint16(descriptor[3:5], uint16(f.frame.Min.Y))
	binary.LittleEndian.PutUint16(descriptor[5:7], uint16(f.frame.Dx()))
	binary.LittleEndian.PutUint16(descriptor[7:9], uint16(f.frame.Dy()))
	if f.localPalette {
		descriptor[9] |= 0x80
	}
	if f.interlaced {
		descriptor[9] |= 0x40
	}
	data = append(data, descriptor...)
	if f.localPalette {
		data = append(data, 0, 0, 255, 255, 255, 0)
	} // Blue and yellow.
	data = append(data, 2) // LZW minimum code size.
	var compressed bytes.Buffer
	w := lzw.NewWriter(&compressed, lzw.LSB, 2)
	if _, err := w.Write(f.pixels); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	blockSize := f.blockSize
	if blockSize == 0 {
		blockSize = 255
	}
	for payload := compressed.Bytes(); len(payload) > 0; {
		n := min(blockSize, len(payload))
		data = append(data, byte(n))
		data = append(data, payload[:n]...)
		payload = payload[n:]
	}
	return append(data, 0, 0x3b)
}

func TestDecodeGIFPaletteTransparencyAndFrameBounds(t *testing.T) {
	for _, local := range []bool{false, true} {
		for _, transparent := range []bool{false, true} {
			for _, trailing := range []bool{false, true} {
				t.Run(fmt.Sprintf("local=%v/transparent=%v/trailing=%v", local, transparent, trailing), func(t *testing.T) {
					// A comment split over sub-blocks must not disturb the following GCE.
					extensions := []byte{0x21, 0xfe, 2, 'a', 'b', 1, 'c', 0, 0x21, 0xf9, 4, 0, 0x34, 0x12, 1, 0}
					if transparent {
						extensions[11] = 1
					}
					pixels := []byte{0, 1, 1, 0}
					if trailing {
						pixels = append(pixels, 1)
					}
					frame := image.Rect(2, 1, 4, 3)
					data := makeGIFFixture(t, gifFixture{
						screen: image.Pt(5, 4), frame: frame, pixels: pixels, extensions: extensions,
						localPalette: local, blockSize: 1,
					})
					if trailing {
						// Prove that this input actually reaches the compatibility fallback.
						if _, err := stdgif.DecodeAll(bytes.NewReader(data)); err == nil || err.Error() != "gif: too much image data" {
							t.Fatalf("standard decoder error = %v, want excess image data", err)
						}
					}
					got, err := (Decoder{}).Decode(data)
					if err != nil {
						t.Fatal(err)
					}
					if got.Format != "gif" || got.Bounds() != frame {
						t.Fatalf("format=%q bounds=%v", got.Format, got.Bounds())
					}
					if got.Meta["width"] != 5 || got.Meta["height"] != 4 || got.Meta["frames"] != 1 {
						t.Fatalf("metadata=%v", got.Meta)
					}
					if len(got.Frames) != 1 || got.Frames[0].Delay != 0x1234 {
						t.Fatalf("frames=%v", got.Frames)
					}
					if trailing {
						if len(got.Warnings) != 1 || got.Warnings[0] != trailingImageDataWarning {
							t.Fatalf("warnings=%v", got.Warnings)
						}
					} else if len(got.Warnings) != 0 {
						t.Fatalf("unexpected warnings=%v", got.Warnings)
					}
					palette := []color.NRGBA{{255, 0, 0, 255}, {0, 255, 0, 255}}
					if local {
						palette = []color.NRGBA{{0, 0, 255, 255}, {255, 255, 0, 255}}
					}
					if transparent {
						palette[1] = color.NRGBA{}
					}
					for i, index := range []byte{0, 1, 1, 0} {
						x, y := frame.Min.X+i%2, frame.Min.Y+i/2
						want := palette[index]
						for _, img := range []image.Image{got.Image, got.Frames[0].Image} {
							if pixel := color.NRGBAModel.Convert(img.At(x, y)); pixel != want {
								t.Errorf("pixel(%d,%d)=%v, want %v", x, y, pixel, want)
							}
						}
					}
				})
			}
		}
	}
}

func TestDecodeGIFInterlacedRows(t *testing.T) {
	// Eleven unique rows exercise all four passes, including uneven pass lengths.
	// Each row stores its row number as four individual binary pixels.
	var pixels []byte
	for _, y := range []int{0, 8, 4, 2, 6, 10, 1, 3, 5, 7, 9} {
		for x := 0; x < 4; x++ {
			pixels = append(pixels, byte(y>>x)&1)
		}
	}
	for _, trailing := range []bool{false, true} {
		t.Run(fmt.Sprintf("trailing=%v", trailing), func(t *testing.T) {
			stream := bytes.Clone(pixels)
			if trailing {
				stream = append(stream, 0)
			}
			frame := image.Rect(1, 2, 5, 13)
			data := makeGIFFixture(t, gifFixture{screen: image.Pt(6, 14), frame: frame, pixels: stream, interlaced: true, blockSize: 1})
			got, err := (Decoder{}).Decode(data)
			if err != nil {
				t.Fatal(err)
			}
			if got.Bounds() != frame {
				t.Fatalf("bounds=%v, want %v", got.Bounds(), frame)
			}
			if trailing && len(got.Warnings) != 1 {
				t.Fatalf("warnings=%v, want compatibility warning", got.Warnings)
			}
			for y := 0; y < 11; y++ {
				for x := 0; x < 4; x++ {
					want := color.NRGBA{255, 0, 0, 255}
					if y&(1<<x) != 0 {
						want = color.NRGBA{0, 255, 0, 255}
					}
					if pixel := color.NRGBAModel.Convert(got.Image.At(x+1, y+2)); pixel != want {
						t.Errorf("row %d column %d = %v, want %v", y, x, pixel, want)
					}
				}
			}
		})
	}
}

func TestDecodeGIFAnimationLocalPalettesAndOffsets(t *testing.T) {
	first := image.NewPaletted(image.Rect(0, 0, 3, 2), color.Palette{color.RGBA{255, 0, 0, 255}, color.RGBA{0, 255, 0, 255}})
	copy(first.Pix, []byte{0, 1, 0, 1, 0, 1})
	second := image.NewPaletted(image.Rect(1, 1, 3, 2), color.Palette{color.RGBA{0, 0, 255, 255}, color.RGBA{}})
	copy(second.Pix, []byte{0, 1})
	var buf bytes.Buffer
	if err := stdgif.EncodeAll(&buf, &stdgif.GIF{
		Image: []*image.Paletted{first, second}, Delay: []int{0, 257},
		Disposal: []byte{stdgif.DisposalNone, stdgif.DisposalBackground},
		Config:   image.Config{Width: 4, Height: 3}, LoopCount: 2,
	}); err != nil {
		t.Fatal(err)
	}
	got, err := (Decoder{}).Decode(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Frames) != 2 {
		t.Fatalf("frames=%d", len(got.Frames))
	}
	if got.Meta["width"] != 4 || got.Meta["height"] != 3 || got.Meta["frames"] != 2 {
		t.Fatalf("metadata=%v", got.Meta)
	}
	if len(got.Warnings) != 0 {
		t.Fatalf("warnings=%v", got.Warnings)
	}
	for i, want := range []*image.Paletted{first, second} {
		frame := got.Frames[i]
		if frame.Delay != []int{0, 257}[i] || frame.Image.Bounds() != want.Bounds() {
			t.Fatalf("frame %d: delay=%d bounds=%v", i, frame.Delay, frame.Image.Bounds())
		}
		for y := want.Rect.Min.Y; y < want.Rect.Max.Y; y++ {
			for x := want.Rect.Min.X; x < want.Rect.Max.X; x++ {
				expected := color.NRGBAModel.Convert(want.At(x, y))
				if pixel := color.NRGBAModel.Convert(frame.Image.At(x, y)); pixel != expected {
					t.Errorf("frame %d pixel(%d,%d)=%v, want %v", i, x, y, pixel, expected)
				}
			}
		}
	}

	exported, err := picsetgo.EncodeGIF(got)
	if err != nil {
		t.Fatal(err)
	}
	roundtrip, err := stdgif.DecodeAll(bytes.NewReader(exported))
	if err != nil {
		t.Fatal(err)
	}
	if roundtrip.Config.Width != 4 || roundtrip.Config.Height != 3 {
		t.Fatalf("exported GIF screen = %dx%d, want 4x3", roundtrip.Config.Width, roundtrip.Config.Height)
	}
	if len(roundtrip.Image) != 2 || roundtrip.Image[0].Bounds() != first.Bounds() || roundtrip.Image[1].Bounds() != second.Bounds() {
		t.Fatalf("exported frame bounds = %v", roundtrip.Image)
	}
	for i, want := range []*image.Paletted{first, second} {
		if roundtrip.Delay[i] != []int{10, 257}[i] {
			t.Fatalf("exported delay %d = %d", i, roundtrip.Delay[i])
		}
		for y := want.Rect.Min.Y; y < want.Rect.Max.Y; y++ {
			for x := want.Rect.Min.X; x < want.Rect.Max.X; x++ {
				if pixel := color.NRGBAModel.Convert(roundtrip.Image[i].At(x, y)); pixel != color.NRGBAModel.Convert(want.At(x, y)) {
					t.Errorf("exported frame %d pixel(%d,%d)=%v, want %v", i, x, y, pixel, want.At(x, y))
				}
			}
		}
	}
}
