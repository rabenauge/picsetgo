package stdimage_test

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"io"
	"reflect"
	"testing"

	"github.com/rabenauge/picsetgo/formats/bmp"
	"github.com/rabenauge/picsetgo/formats/dds"
	"github.com/rabenauge/picsetgo/formats/iff"
	"github.com/rabenauge/picsetgo/formats/netpbm"
	"github.com/rabenauge/picsetgo/formats/tim"
	"github.com/rabenauge/picsetgo/formats/tim2"
)

func assertConfigMatches(t *testing.T, data []byte, decode func(io.Reader) (image.Image, error), config func(io.Reader) (image.Config, error)) {
	t.Helper()
	img, err := decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := config(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Width != img.Bounds().Dx() || cfg.Height != img.Bounds().Dy() || !reflect.DeepEqual(cfg.ColorModel, img.ColorModel()) {
		t.Fatalf("config=%+v model=%T, bounds=%v model=%T", cfg, cfg.ColorModel, img.Bounds(), img.ColorModel())
	}
}

func TestBMPCoreIndexedAndBitfieldConfig(t *testing.T) {
	for _, depth := range []uint16{1, 24} {
		paletteSize := 0
		if depth == 1 {
			paletteSize = 6
		}
		offset := 26 + paletteSize
		data := make([]byte, offset+4)
		copy(data, "BM")
		binary.LittleEndian.PutUint32(data[10:], uint32(offset))
		binary.LittleEndian.PutUint32(data[14:], 12)
		binary.LittleEndian.PutUint16(data[18:], 1)
		binary.LittleEndian.PutUint16(data[20:], 1)
		binary.LittleEndian.PutUint16(data[22:], 1)
		binary.LittleEndian.PutUint16(data[24:], depth)
		if depth == 1 {
			copy(data[29:], []byte{255, 128, 64})
			data[offset] = 0x80
		}
		assertConfigMatches(t, data, bmp.Decode, bmp.DecodeConfig)
		if _, err := bmp.DecodeConfig(bytes.NewReader(data[:offset])); err != nil {
			t.Fatal(err)
		}
	}
	for _, depth := range []uint16{4, 8, 16, 32} {
		paletteSize := 0
		maskSize := 0
		if depth <= 8 {
			paletteSize = (1 << depth) * 4
		} else {
			maskSize = 12
		}
		offset := 54 + paletteSize + maskSize
		data := make([]byte, offset+4)
		copy(data, "BM")
		binary.LittleEndian.PutUint32(data[10:], uint32(offset))
		binary.LittleEndian.PutUint32(data[14:], 40)
		binary.LittleEndian.PutUint32(data[18:], 1)
		binary.LittleEndian.PutUint32(data[22:], 1)
		binary.LittleEndian.PutUint16(data[26:], 1)
		binary.LittleEndian.PutUint16(data[28:], depth)
		if depth <= 8 {
			copy(data[58:], []byte{255, 128, 64, 0})
			data[offset] = 1
			if depth == 4 {
				data[offset] = 0x10
			}
		} else {
			binary.LittleEndian.PutUint32(data[30:], 3)
			if depth == 16 {
				binary.LittleEndian.PutUint32(data[54:], 0xf800)
				binary.LittleEndian.PutUint32(data[58:], 0x7e0)
				binary.LittleEndian.PutUint32(data[62:], 0x1f)
			} else {
				binary.LittleEndian.PutUint32(data[54:], 0xff0000)
				binary.LittleEndian.PutUint32(data[58:], 0xff00)
				binary.LittleEndian.PutUint32(data[62:], 0xff)
			}
		}
		assertConfigMatches(t, data, bmp.Decode, bmp.DecodeConfig)
		if _, err := bmp.DecodeConfig(bytes.NewReader(data[:offset])); err != nil {
			t.Fatal(err)
		}
	}
}

func TestDDSDXT1Config(t *testing.T) {
	data := append(sampleCases()[3].data[:128:128], make([]byte, 8)...)
	binary.LittleEndian.PutUint32(data[80:], 4)
	copy(data[84:], "DXT1")
	assertConfigMatches(t, data, dds.Decode, dds.DecodeConfig)
}

func TestDDSAlphaDXTStandardDecode(t *testing.T) {
	for _, fourCC := range []string{"DXT3", "DXT5"} {
		t.Run(fourCC, func(t *testing.T) {
			data := append(sampleCases()[3].data[:128:128], make([]byte, 16)...)
			binary.LittleEndian.PutUint32(data[80:], 4)
			copy(data[84:], fourCC)
			// Red, alpha 0x88 (DXT3) or endpoint 128 (DXT5).
			data[136], data[137] = 0, 0xf8
			wantAlpha := uint8(136)
			if fourCC == "DXT3" {
				data[128] = 8
			} else {
				data[128] = 128
				wantAlpha = 128
			}
			assertConfigMatches(t, data, dds.Decode, dds.DecodeConfig)
			cfg, name, err := image.DecodeConfig(bytes.NewReader(data[:128]))
			if err != nil || name != "dds" || cfg.Width != 1 || cfg.Height != 1 {
				t.Fatalf("standard config=%v name=%s error=%v", cfg, name, err)
			}
			img, name, err := image.Decode(bytes.NewReader(data))
			if err != nil || name != "dds" {
				t.Fatalf("standard decode name=%s error=%v", name, err)
			}
			if got := color.NRGBAModel.Convert(img.At(0, 0)); got != (color.NRGBA{R: 255, A: wantAlpha}) {
				t.Fatalf("pixel=%v", got)
			}
		})
	}
}

func TestDDSConfigRejectsInvalidPitch(t *testing.T) {
	for _, pitch := range []uint32{1, 0xffffffff} {
		data := sampleCases()[3].data
		binary.LittleEndian.PutUint32(data[8:], 8)
		binary.LittleEndian.PutUint32(data[20:], pitch)
		if _, err := dds.DecodeConfig(bytes.NewReader(data)); err == nil {
			t.Fatalf("invalid pitch %d accepted", pitch)
		}
	}
}

func TestTIMIndexedConfig(t *testing.T) {
	for _, mode := range []uint32{0, 1} {
		colors := 16
		if mode == 1 {
			colors = 256
		}
		data := make([]byte, 8+12+colors*2)
		data[0] = 0x10
		binary.LittleEndian.PutUint32(data[4:], mode|8)
		binary.LittleEndian.PutUint32(data[8:], uint32(12+colors*2))
		binary.LittleEndian.PutUint16(data[16:], uint16(colors))
		data[18] = 1
		data = append(data, []byte{16, 0, 0, 0, 0, 0, 0, 0, 2, 0, 1, 0, 0, 0, 0, 0}...)
		assertConfigMatches(t, data, tim.Decode, tim.DecodeConfig)
		if _, err := tim.DecodeConfig(bytes.NewReader(data[:len(data)-4])); err != nil {
			t.Fatal(err)
		}
	}
}

func TestTIM2IndexedAndAlignedConfig(t *testing.T) {
	data := make([]byte, 144)
	copy(data, "TIM2")
	data[4] = 4
	data[6] = 1
	binary.LittleEndian.PutUint32(data[16:], 128)
	binary.LittleEndian.PutUint32(data[20:], 64)
	binary.LittleEndian.PutUint32(data[24:], 16)
	binary.LittleEndian.PutUint16(data[28:], 48)
	data[30] = 16
	data[33] = 1
	data[34] = 3
	data[35] = 4
	data[36] = 4
	data[38] = 1
	assertConfigMatches(t, data, tim2.Decode, tim2.DecodeConfig)
	if _, err := tim2.DecodeConfig(bytes.NewReader(data[:64])); err != nil {
		t.Fatal(err)
	}
	aligned := make([]byte, 384)
	copy(aligned, "TIM2")
	aligned[4] = 4
	aligned[5] = 1
	aligned[6] = 1
	binary.LittleEndian.PutUint32(aligned[128:], 256)
	binary.LittleEndian.PutUint32(aligned[136:], 128)
	binary.LittleEndian.PutUint16(aligned[140:], 128)
	aligned[145] = 1
	aligned[147] = 3
	aligned[148] = 1
	aligned[150] = 1
	assertConfigMatches(t, aligned, tim2.Decode, tim2.DecodeConfig)
	if _, err := tim2.DecodeConfig(bytes.NewReader(aligned[:256])); err != nil {
		t.Fatal(err)
	}
}

func iffFixture(kind string, planes byte, bodyID string, alpha bool) []byte {
	var content bytes.Buffer
	content.WriteString(kind)
	content.WriteString("BMHD")
	binary.Write(&content, binary.BigEndian, uint32(20))
	head := make([]byte, 20)
	head[1] = 1
	head[3] = 1
	head[8] = planes
	if alpha {
		head[9] = 2
		head[13] = 0
	}
	content.Write(head)
	content.WriteString(bodyID)
	bodySize := 2
	if planes == 24 {
		bodySize = 48
	}
	binary.Write(&content, binary.BigEndian, uint32(bodySize))
	content.Write(make([]byte, bodySize))
	// A palette after the raster must still produce the same color model.
	content.WriteString("CMAP")
	binary.Write(&content, binary.BigEndian, uint32(6))
	content.Write([]byte{0, 0, 0, 64, 128, 255})
	var data bytes.Buffer
	data.WriteString("FORM")
	binary.Write(&data, binary.BigEndian, uint32(content.Len()))
	data.Write(content.Bytes())
	return data.Bytes()
}

func TestIFFOtherFormsAndLateMetadata(t *testing.T) {
	for _, tc := range []struct {
		kind   string
		planes byte
		body   string
	}{
		{"ILBM", 1, "BODY"}, {"PBM ", 8, "BODY"}, {"ACBM", 1, "ABIT"},
	} {
		for _, alpha := range []bool{false, true} {
			data := iffFixture(tc.kind, tc.planes, tc.body, alpha)
			assertConfigMatches(t, data, iff.Decode, iff.DecodeConfig)
			img, _, err := image.Decode(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			if alpha && img.ColorModel() != color.NRGBAModel {
				t.Fatal("transparent IFF model lost")
			}
		}
	}
}

func TestNetPBMConfigCommentsPrecisionAndPAMModels(t *testing.T) {
	for _, s := range []string{
		"P2 # comment\n1 1\n65535\n4660",
		"P7\nHEIGHT 1\n# comment\nWIDTH 1\nDEPTH 1\nMAXVAL 65535\nENDHDR\n\x12\x34",
		"P7\nWIDTH 1\nHEIGHT 1\nDEPTH 3\nMAXVAL 255\nENDHDR\n\x40\x80\xff",
	} {
		assertConfigMatches(t, []byte(s), netpbm.Decode, netpbm.DecodeConfig)
	}
}

func TestPAMConfigRejectsUnsupportedDepth(t *testing.T) {
	data := "P7\nWIDTH 1\nHEIGHT 1\nDEPTH 5\nMAXVAL 255\nENDHDR\n"
	if _, err := netpbm.DecodeConfig(bytes.NewBufferString(data)); err == nil {
		t.Fatal("unsupported PAM depth 5 accepted")
	}
}
