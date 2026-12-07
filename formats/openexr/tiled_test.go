package openexr_test

import (
	"bytes"
	"encoding/binary"
	"image"
	"math"
	"testing"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/formats/openexr"
)

// Hand-built tiles have a partial right edge and a negative data-window origin.
func tiledEXR() ([]byte, int) {
	base, end := rawEXR([]rawChannel{{"Y", 2, []uint32{0, 0}}}, -3, 7)
	data := bytes.Clone(base[:end-1])
	binary.LittleEndian.PutUint32(data[4:], 2|0x200)
	for _, name := range []string{"dataWindow", "displayWindow"} {
		off := bytes.Index(data, []byte(name+"\x00box2i\x00")) + len(name+"\x00box2i\x00") + 4
		binary.LittleEndian.PutUint32(data[off+8:], math.MaxUint32) // max x=-1 => width 3
		binary.LittleEndian.PutUint32(data[off+12:], 8)             // height 2
	}
	data = append(data, []byte("tiles\x00tiledesc\x00")...)
	data = binary.LittleEndian.AppendUint32(data, 9)
	data = binary.LittleEndian.AppendUint32(data, 2)
	data = binary.LittleEndian.AppendUint32(data, 1)
	data = append(data, 0, 0)
	headerLen := len(data)
	data = append(data, make([]byte, 32)...)
	samples := []float32{0, .5, 1, 2, 4, 8}
	for y := 0; y < 2; y++ {
		for x := 0; x < 2; x++ {
			binary.LittleEndian.PutUint64(data[headerLen+8*(y*2+x):], uint64(len(data)))
			for _, v := range []uint32{uint32(x), uint32(y), 0, 0} {
				data = binary.LittleEndian.AppendUint32(data, v)
			}
			width := 2
			if x == 1 {
				width = 1
			}
			data = binary.LittleEndian.AppendUint32(data, uint32(width*4))
			for col := 0; col < width; col++ {
				data = binary.LittleEndian.AppendUint32(data, math.Float32bits(samples[y*3+x*2+col]))
			}
		}
	}
	return data, headerLen
}

func TestTiledImport(t *testing.T) {
	data, end := tiledEXR()
	img, err := picsetgo.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds() != image.Rect(0, 0, 3, 2) || img.Meta["tiled"] != true {
		t.Fatalf("bounds=%v metadata=%v", img.Bounds(), img.Meta)
	}
	raw := img.Image.(*openexr.FloatImage)
	for i, want := range []float32{0, .5, 1, 2, 4, 8} {
		r, g, b, a := raw.RGBAFloat32At(i%3, i/3)
		if r != want || g != want || b != want || a != 1 {
			t.Fatalf("pixel %d=%v", i, [4]float32{r, g, b, a})
		}
	}
	for _, offset := range []int{0, 4, 8, 12} {
		corrupt := bytes.Clone(data)
		chunk := int(binary.LittleEndian.Uint64(data[end:]))
		binary.LittleEndian.PutUint32(corrupt[chunk+offset:], 99)
		if img, err := picsetgo.Decode(corrupt); img != nil || err == nil {
			t.Fatalf("accepted invalid tile coordinate at %d", offset)
		}
	}
}
