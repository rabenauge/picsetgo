package amigaicon

import (
	"bytes"
	"encoding/binary"
	"image/color"
	"image/png"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func iconString(s []byte) []byte {
	b := make([]byte, 4)
	binary.BigEndian.PutUint32(b, uint32(len(s)+1))
	b = append(b, s...)
	return append(b, 0)
}

func colorIconFixture(classic bool, toolTypes [][]byte, glow []byte) []byte {
	data := smallClassicIcon()
	data[48] = 3
	if !classic {
		data = data[:78]
		clear(data[22:30])
	}
	if len(toolTypes) > 0 {
		binary.BigEndian.PutUint32(data[54:], 0x81234567)
		size := make([]byte, 4)
		binary.BigEndian.PutUint32(size, uint32((len(toolTypes)+1)*4))
		data = append(data, size...)
		for _, line := range toolTypes {
			data = append(data, iconString(line)...)
		}
	}
	return append(data, glow...)
}

func newIconToolTypes(prefix string) [][]byte {
	return [][]byte{append([]byte(prefix), []byte("B$\"!$   /\xc9   \xd0` ")...), []byte(prefix + ",")}
}

func tinyGlow() []byte {
	return glowForm(glowChunk("FACE", []byte{0, 0, 0, 0x11, 0, 2}), glowIMAG(0, 1, 2, 0, 0, 1, []byte{0}, []byte{200, 50, 100}))
}

func TestDecodePrefersColorExtensionsAndPreservesPNG(t *testing.T) {
	for _, tc := range []struct {
		name    string
		data    []byte
		variant string
		width   int
		want    color.NRGBA
	}{
		{"newicon over classic", colorIconFixture(true, newIconToolTypes("IM1="), nil), "newicon", 3, color.NRGBA{}},
		{"newicon without classic", colorIconFixture(false, newIconToolTypes("IM1="), nil), "newicon", 3, color.NRGBA{}},
		{"glow over newicon", colorIconFixture(true, newIconToolTypes("IM1="), tinyGlow()), "glowicon", 1, color.NRGBA{200, 50, 100, 255}},
		{"glow without classic", colorIconFixture(false, nil, tinyGlow()), "glowicon", 1, color.NRGBA{200, 50, 100, 255}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			original := bytes.Clone(tc.data)
			img, err := (Decoder{}).Decode(tc.data)
			if err != nil {
				t.Fatal(err)
			}
			if img.Meta["variant"] != tc.variant || img.Meta["type"] != byte(3) || img.Bounds().Dx() != tc.width || len(img.Frames) != 0 {
				t.Fatalf("image=%+v", img)
			}
			if got := color.NRGBAModel.Convert(img.At(0, 0)); got != tc.want {
				t.Fatalf("pixel=%v want %v", got, tc.want)
			}
			encoded, err := picsetgo.EncodePNG(img)
			if err != nil {
				t.Fatal(err)
			}
			pngImg, err := png.Decode(bytes.NewReader(encoded))
			if err != nil {
				t.Fatal(err)
			}
			for y := 0; y < img.Bounds().Dy(); y++ {
				for x := 0; x < img.Bounds().Dx(); x++ {
					if got, want := color.NRGBAModel.Convert(pngImg.At(x, y)), color.NRGBAModel.Convert(img.At(x, y)); got != want {
						t.Fatalf("PNG pixel(%d,%d)=%v want %v", x, y, got, want)
					}
				}
			}
			if !bytes.Equal(tc.data, original) {
				t.Fatal("decode changed input")
			}
		})
	}
}

func TestColorIconFallbackDiagnostics(t *testing.T) {
	badGlow := tinyGlow()[:24]
	badNew := [][]byte{[]byte("IM1=broken")}
	for _, tc := range []struct {
		name         string
		data         []byte
		variant      string
		warningCount int
	}{
		{"glow to new", colorIconFixture(true, newIconToolTypes("IM1="), badGlow), "newicon", 1},
		{"glow to classic", colorIconFixture(true, nil, badGlow), "classic", 1},
		{"new to classic", colorIconFixture(true, badNew, nil), "classic", 1},
		{"both to classic", colorIconFixture(true, badNew, badGlow), "classic", 2},
		{"selected newicon", colorIconFixture(true, newIconToolTypes("IM2="), nil), "newicon", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			img, err := (Decoder{}).Decode(tc.data)
			if err != nil {
				t.Fatal(err)
			}
			if img.Meta["variant"] != tc.variant || len(img.Warnings) != tc.warningCount || len(img.Frames) != 0 {
				t.Fatalf("image=%+v", img)
			}
		})
	}
	for _, data := range [][]byte{colorIconFixture(false, nil, badGlow), colorIconFixture(false, badNew, nil)} {
		if img, err := (Decoder{}).Decode(data); err == nil || img != nil {
			t.Fatalf("accepted broken color image without fallback: image=%v err=%v", img, err)
		}
	}
}

func TestColorExtensionsOnlyAtSerializedBoundaries(t *testing.T) {
	// A valid-looking FORM inside a ToolTypes string must not supersede the
	// real classic image. Prefix-like text in DefaultTool is not NewIcon data.
	data := colorIconFixture(true, [][]byte{append([]byte("COMMENT="), tinyGlow()...)}, nil)
	img, err := (Decoder{}).Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds().Dx() != 1 || color.NRGBAModel.Convert(img.At(0, 0)) != (color.NRGBA{A: 255}) {
		t.Fatalf("embedded signature selected: %+v", img)
	}
	data = smallClassicIcon()
	binary.BigEndian.PutUint32(data[50:], 1)
	data = append(data, iconString([]byte("IM1=B$\"!$"))...)
	img, err = (Decoder{}).Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds().Dx() != 1 || len(img.Warnings) != 0 {
		t.Fatalf("default tool was treated as NewIcon: %+v", img)
	}
}

func TestColorExtensionsAfterAllOptionalSections(t *testing.T) {
	base := smallClassicIcon()
	data := append([]byte(nil), base[:78]...)
	binary.BigEndian.PutUint32(data[66:], 1) // DrawerData
	binary.BigEndian.PutUint32(data[44:], 1) // DrawerData2 revision
	binary.BigEndian.PutUint32(data[50:], 1) // DefaultTool
	binary.BigEndian.PutUint32(data[70:], 1) // ToolWindow
	binary.BigEndian.PutUint32(data[26:], 1) // selected classic image
	data = append(data, make([]byte, 56)...)
	data = append(data, base[78:]...)
	data = append(data, base[78:]...)
	data = append(data, iconString([]byte("SYS:Utilities/Example"))...)
	data = append(data, iconString([]byte("CON:0/0/100/100/Test"))...)
	data = append(data, make([]byte, 6)...)
	data = append(data, tinyGlow()...)
	img, err := (Decoder{}).Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if img.Meta["variant"] != "glowicon" || color.NRGBAModel.Convert(img.At(0, 0)) != (color.NRGBA{200, 50, 100, 255}) {
		t.Fatalf("image=%+v", img)
	}
}

func TestMalformedToolTypesLengthsDoNotEscapeBounds(t *testing.T) {
	data := colorIconFixture(false, newIconToolTypes("IM1="), nil)
	for _, offset := range []int{78, 82} {
		for _, size := range []uint32{0, 1, 3, 0x7fffffff, 0xffffffff} {
			bad := bytes.Clone(data)
			binary.BigEndian.PutUint32(bad[offset:], size)
			if img, err := (Decoder{}).Decode(bad); err == nil || img != nil {
				t.Fatalf("offset%d size%d image=%v err=%v", offset, size, img, err)
			}
		}
	}
}

func TestNewIconMetadataStoredPaletteCount(t *testing.T) {
	// 96 colors use high digit1 and low digit32. This catches arithmetic
	// accidentally combining encoded digits before subtracting 0x21.
	lines := [][]byte{append([]byte("IM1="), []byte{'C', 0x22, 0x22, 0x22, 0x41}...)}
	for _, count := range []int{105, 105, 78} {
		lines = append(lines, append([]byte("IM1="), newIconTestPack(make([]uint16, count), 8)...))
	}
	lines = append(lines, []byte("IM1= "))
	img, err := (Decoder{}).Decode(colorIconFixture(false, lines, nil))
	if err != nil {
		t.Fatal(err)
	}
	if img.Meta["colors"] != 96 || img.Meta["depth"] != 7 {
		t.Fatalf("metadata=%v", img.Meta)
	}
}

func TestClassicIconMetadataTypeUsesDiskObjectField(t *testing.T) {
	data := smallClassicIcon()
	data[48], data[76] = 3, 0xab
	img, err := (Decoder{}).Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if img.Meta["type"] != byte(3) {
		t.Fatalf("metadata=%v", img.Meta)
	}
}

func TestColoredIconReaderPreservesMetadataAndWarnings(t *testing.T) {
	data := colorIconFixture(true, newIconToolTypes("IM1="), tinyGlow()[:24])
	img, err := Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	wrapped, ok := img.(*picsetgo.Image)
	if !ok || wrapped.Meta["variant"] != "newicon" || len(wrapped.Warnings) != 1 || len(wrapped.Frames) != 0 {
		t.Fatalf("reader image=%+v", img)
	}
	if got := color.NRGBAModel.Convert(img.At(1, 0)); got != (color.NRGBA{255, 0, 0, 255}) {
		t.Fatalf("reader pixel=%v", got)
	}
}

func TestColorIconGadgetFlagsCanIndicateSerializedImages(t *testing.T) {
	for _, flags := range []uint16{4, 6} {
		base := smallClassicIcon()
		data := append([]byte(nil), base[:78]...)
		clear(data[22:30])
		binary.BigEndian.PutUint16(data[16:], flags)
		data = append(data, base[78:]...)
		if flags == 6 {
			data = append(data, base[78:]...)
		}
		data = append(data, tinyGlow()...)
		img, err := (Decoder{}).Decode(data)
		if err != nil {
			t.Fatal(err)
		}
		if img.Meta["variant"] != "glowicon" {
			t.Fatalf("flags%d image=%+v", flags, img)
		}
	}
}
