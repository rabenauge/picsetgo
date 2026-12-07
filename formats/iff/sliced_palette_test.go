package iff

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func slicedTable(id string, rows ...[16]uint16) []byte {
	var data []byte
	if id == "SHAM" {
		data = []byte{0, 0}
	}
	for _, row := range rows {
		for _, word := range row {
			data = binary.BigEndian.AppendUint16(data, word)
		}
	}
	return data
}

func TestLegacyScanlinePalettes(t *testing.T) {
	for _, tc := range []struct {
		name, id string
		mode     uint32
		planes   int
		rows     []int
	}{
		{"sliced HAM", "SHAM", camgHAM, 6, []int{0, 1, 2}},
		{"interlaced sliced HAM", "SHAM", camgHAM | 4, 6, []int{0, 0, 1, 1, 2}},
		{"dynamic hires interlaced", "CTBL", 0x8004, 4, []int{0, 1, 2}},
		{"dynamic HAM", "CTBL", camgHAM, 6, []int{0, 1, 2}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			table := slicedTable(tc.id, [16]uint16{0: 0xf00, 1: 0xf10}, [16]uint16{0: 0x0f0, 1: 0x0f2}, [16]uint16{0: 0x00f, 1: 0x30f})
			row := make([]byte, 2*tc.planes)
			setPixelValue(row, 2, tc.planes, 1, 1)
			if tc.mode&camgHAM != 0 {
				setPixelValue(row, 2, tc.planes, 2, 0x1a)
			}
			chunks := []testChunk{{tc.id, table}}
			if tc.id == "CTBL" {
				chunks = append(chunks, testChunk{"DYCP", []byte{0, 0, 0, 1, 0, 0, 0, 2, 0, 0, 0, 3}})
			}
			data := makeIFFBitmapForTestWithChunks(t, "ILBM", 3, len(tc.rows), tc.planes, 0, 0, tc.mode, 0, make([]byte, 48), chunks, bytes.Repeat(row, len(tc.rows)))
			im, err := picsetgo.Decode(data)
			if err != nil {
				t.Fatal(err)
			}
			check := func(im *picsetgo.Image) {
				t.Helper()
				for y, which := range tc.rows {
					ink := [3]color.NRGBA{{R: 255, G: 17, A: 255}, {G: 255, B: 34, A: 255}, {R: 51, B: 255, A: 255}}[which]
					if got := color.NRGBAModel.Convert(im.At(1, y)); got != ink {
						t.Fatalf("register 1 on line %d = %v, want %v", y, got, ink)
					}
					zero := color.NRGBA{A: 255}
					if tc.id == "CTBL" {
						zero = [3]color.NRGBA{{R: 255, A: 255}, {G: 255, A: 255}, {B: 255, A: 255}}[which]
					}
					if got := color.NRGBAModel.Convert(im.At(0, y)); got != zero {
						t.Fatalf("register 0 on line %d = %v, want %v", y, got, zero)
					}
					if tc.mode&camgHAM != 0 {
						ink.B = 170
						if got := color.NRGBAModel.Convert(im.At(2, y)); got != ink {
							t.Fatalf("HAM on line %d = %v, want %v", y, got, ink)
						}
					}
				}
			}
			check(im)
			if cfg, err := DecodeConfig(bytes.NewReader(data)); err != nil || cfg.ColorModel != im.ColorModel() {
				t.Fatalf("config: %+v, %v", cfg, err)
			}
			clear(data)
			out, err := picsetgo.EncodeBytes(im, "ilbm", nil)
			if err != nil {
				t.Fatal(err)
			}
			written := exportChunks(t, out)
			for _, chunk := range chunks {
				if !bytes.Equal(written[chunk.id], chunk.payload) {
					t.Fatalf("%s changed on save", chunk.id)
				}
			}
			saved, err := picsetgo.Decode(out)
			if err != nil {
				t.Fatal(err)
			}
			check(saved)
		})
	}
}

func TestLegacyPaletteChunkPriority(t *testing.T) {
	sham := testChunk{"SHAM", slicedTable("SHAM", [16]uint16{1: 0x00f})}
	ctbl := testChunk{"CTBL", slicedTable("CTBL", [16]uint16{1: 0x0f0})}
	pchg := testChunk{"PCHG", scanlineFixture()}
	for _, chunks := range [][]testChunk{{ctbl, sham}, {sham, ctbl}, {pchg, ctbl, sham}, {sham, ctbl, pchg}} {
		data := makeIFFBitmapForTestWithChunks(t, "ILBM", 1, 1, 1, 0, 0, 0, 0, nil, chunks, []byte{0x80, 0})
		im, err := picsetgo.Decode(data)
		if err != nil {
			t.Fatal(err)
		}
		want := color.NRGBA{G: 255, A: 255}
		if len(chunks) == 3 {
			want = color.NRGBA{R: 255, A: 255}
		}
		if got := color.NRGBAModel.Convert(im.At(0, 0)); got != want {
			t.Fatalf("color with %s first = %v, want %v", chunks[0].id, got, want)
		}
		out, err := picsetgo.EncodeBytes(im, "ilbm", nil)
		if err != nil {
			t.Fatal(err)
		}
		written := exportChunks(t, out)
		for _, ch := range chunks {
			if !bytes.Equal(written[ch.id], ch.payload) {
				t.Fatalf("lost %s on save", ch.id)
			}
		}
	}
}

func TestMalformedLegacyScanlineTables(t *testing.T) {
	for _, chunk := range []testChunk{{"SHAM", []byte{0}}, {"SHAM", append([]byte{0, 1}, make([]byte, 32)...)}, {"CTBL", []byte{1, 2}}, {"SHAM", []byte{0, 0}}} {
		data := makeIFFBitmapForTestWithChunks(t, "ILBM", 1, 1, 1, 0, 0, 0, 0, nil, []testChunk{chunk}, []byte{0, 0})
		if _, err := (Decoder{}).Decode(data); err == nil {
			t.Errorf("accepted invalid %s (%d bytes)", chunk.id, len(chunk.payload))
		}
	}
}

func TestSaveEditedScanlinePalettes(t *testing.T) {
	for _, tc := range []struct {
		id     string
		table  []byte
		planes int
		camg   uint32
		color  color.NRGBA
	}{
		{"CTBL", slicedTable("CTBL", [16]uint16{1: 0xf00, 2: 0x00f}), 4, 0x8000, color.NRGBA{B: 255, A: 255}},
		{"SHAM", slicedTable("SHAM", [16]uint16{1: 0xf00, 2: 0x0f0}), 6, camgHAM, color.NRGBA{B: 170, A: 255}},
		{"PCHG", scanlineFixture(), 1, 0, color.NRGBA{R: 255, A: 255}},
	} {
		t.Run(tc.id, func(t *testing.T) {
			row := make([]byte, 2*(tc.planes+1))
			row[2*tc.planes] = 0x80 // second pixel retains its mask
			if tc.id == "SHAM" {
				// This command inherits blue from the preceding pixel and
				// must be replaced after editing that pixel.
				setPixelValue(row, 2, tc.planes, 1, 0x3f)
			}
			data := makeIFFBitmapForTestWithChunks(t, "ILBM", 2, 1, tc.planes, maskHasMask, 0, tc.camg, 0, nil, []testChunk{{tc.id, tc.table}}, row)
			im, err := picsetgo.Decode(data)
			if err != nil {
				t.Fatal(err)
			}
			raster := im.Image.(*image.NRGBA)
			original, neighbor := raster.NRGBAAt(0, 0), raster.NRGBAAt(1, 0)
			raster.SetNRGBA(0, 0, tc.color)
			for _, compression := range []string{"none", "byterun1"} {
				out, err := picsetgo.EncodeBytes(im, "ilbm", &picsetgo.EncodeOptions{FormatOptions: &picsetgo.ILBMEncodeOptions{Compression: compression}})
				if err != nil {
					t.Fatal(err)
				}
				if !bytes.Equal(exportChunks(t, out)[tc.id], tc.table) {
					t.Fatal("original palette chunk changed")
				}
				got, err := picsetgo.Decode(out)
				if err != nil {
					t.Fatal(err)
				}
				if got.At(0, 0) != tc.color || got.At(1, 0) != neighbor {
					t.Fatalf("edited pixel or mask changed: %v, %v", got.At(0, 0), got.At(1, 0))
				}
			}
			raster.SetNRGBA(0, 0, original)
			out, err := picsetgo.EncodeBytes(im, "ilbm", nil)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(exportChunks(t, out)["BODY"], row) {
				t.Fatal("saving the edit mutated the source bitplanes")
			}
		})
	}
}
