package tim2

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"strings"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func aligned(n, alignment int) int { return (n + alignment - 1) / alignment * alignment }

func buildPicture(w, h int, imageType, clutType byte, colors int, pixels, palette []byte, alignment int) []byte {
	headerSize := aligned(48, alignment)
	imageSize, clutSize := aligned(len(pixels), alignment), aligned(len(palette), alignment)
	d := make([]byte, headerSize+imageSize+clutSize)
	binary.LittleEndian.PutUint32(d, uint32(len(d)))
	binary.LittleEndian.PutUint32(d[4:], uint32(clutSize))
	binary.LittleEndian.PutUint32(d[8:], uint32(imageSize))
	binary.LittleEndian.PutUint16(d[12:], uint16(headerSize))
	binary.LittleEndian.PutUint16(d[14:], uint16(colors))
	d[17], d[18], d[19] = 1, clutType, imageType
	binary.LittleEndian.PutUint16(d[20:], uint16(w))
	binary.LittleEndian.PutUint16(d[22:], uint16(h))
	copy(d[headerSize:], pixels)
	copy(d[headerSize+imageSize:], palette)
	return d
}

func buildFile(alignment int, pictures ...[]byte) []byte {
	d := make([]byte, alignment)
	copy(d, "TIM2")
	d[4] = 4
	if alignment == 128 {
		d[5] = 1
	}
	binary.LittleEndian.PutUint16(d[6:], uint16(len(pictures)))
	for _, p := range pictures {
		d = append(d, p...)
	}
	return d
}

func rgba16(values ...uint16) []byte {
	d := make([]byte, len(values)*2)
	for i, v := range values {
		binary.LittleEndian.PutUint16(d[2*i:], v)
	}
	return d
}

func checkPixels(t *testing.T, data []byte, w, h int, want []color.NRGBA) *picsetgo.Image {
	t.Helper()
	before := bytes.Clone(data)
	decoded, err := (Decoder{}).Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if decoded.Format != "tim2" || decoded.Bounds() != image.Rect(0, 0, w, h) {
		t.Fatalf("format=%s bounds=%v", decoded.Format, decoded.Bounds())
	}
	if decoded.Meta["width"] != w || decoded.Meta["height"] != h {
		t.Fatalf("metadata=%v", decoded.Meta)
	}
	for i, c := range want {
		if got := color.NRGBAModel.Convert(decoded.Image.At(i%w, i/w)); got != c {
			t.Fatalf("pixel(%d,%d)=%v, want %v", i%w, i/w, got, c)
		}
	}
	encoded, err := picsetgo.EncodePNG(decoded)
	if err != nil {
		t.Fatal(err)
	}
	out, err := png.Decode(bytes.NewReader(encoded))
	if err != nil {
		t.Fatal(err)
	}
	for i, c := range want {
		if got := color.NRGBAModel.Convert(out.At(i%w, i/w)); got != c {
			t.Fatalf("PNG pixel %d=%v, want %v", i, got, c)
		}
	}
	if !bytes.Equal(before, data) {
		t.Fatal("Decode modified input")
	}
	return decoded
}

func TestDecodeDirectColors(t *testing.T) {
	for _, alignment := range []int{16, 128} {
		for _, tc := range []struct {
			kind   byte
			pixels []byte
			want   []color.NRGBA
		}{
			{1, rgba16(0x801f, 0x03e0, 0xfc00, 0x8000), []color.NRGBA{{R: 248, A: 255}, {G: 248}, {B: 248, A: 255}, {A: 255}}},
			{2, []byte{255, 0, 0, 0, 255, 0, 0, 0, 255, 0, 0, 0}, []color.NRGBA{{R: 255, A: 255}, {G: 255, A: 255}, {B: 255, A: 255}, {A: 255}}},
			{3, []byte{1, 2, 3, 0, 4, 5, 6, 64, 7, 8, 9, 128, 10, 11, 12, 255}, []color.NRGBA{{R: 1, G: 2, B: 3}, {R: 4, G: 5, B: 6, A: 128}, {R: 7, G: 8, B: 9, A: 255}, {R: 10, G: 11, B: 12, A: 255}}},
		} {
			t.Run(fmt.Sprintf("type=%d/alignment=%d", tc.kind, alignment), func(t *testing.T) {
				p := buildPicture(2, 2, tc.kind, 0, 0, tc.pixels, nil, alignment)
				binary.LittleEndian.PutUint64(p[24:], 0x123456789abcdef0)
				decoded := checkPixels(t, buildFile(alignment, p), 2, 2, tc.want)
				if decoded.Meta["bitDepth"] != []int{0, 16, 24, 32}[tc.kind] || decoded.Meta["alignment"] != alignment || decoded.Meta["gsTex0"] != uint64(0x123456789abcdef0) {
					t.Fatalf("metadata=%v", decoded.Meta)
				}
				if len(decoded.Warnings) != 0 {
					t.Fatalf("warnings=%v", decoded.Warnings)
				}
			})
		}
	}
}

func paletteBytes(kind byte, entries int) []byte {
	d := make([]byte, entries*[]int{0, 2, 3, 4}[kind])
	for i := 0; i < entries; i++ {
		switch kind {
		case 1:
			binary.LittleEndian.PutUint16(d[2*i:], uint16(0x8000|i&31))
		case 2:
			d[3*i], d[3*i+1], d[3*i+2] = byte(i), 42, 84
		case 3:
			d[4*i], d[4*i+1], d[4*i+2], d[4*i+3] = byte(i), 42, 84, 128
		}
	}
	return d
}

func TestIndexedPaletteTypesAndOrder(t *testing.T) {
	// Stored positions 8..15 and 16..23 exchange places in compound mode.
	for _, imageType := range []byte{4, 5} {
		for _, paletteType := range []byte{1, 2, 3} {
			for _, storage := range []byte{0, 0x40, 0x80} {
				if imageType == 5 && storage == 0x40 {
					continue
				}
				t.Run(fmt.Sprintf("image=%d/clut=%x", imageType, paletteType|storage), func(t *testing.T) {
					entries := 16
					pixels := []byte{0x80, 0xf7, 0x18, 0x2f}
					indices := []int{0, 8, 7, 15, 8, 1, 15, 2}
					if storage == 0x40 {
						entries = 32
					}
					if imageType == 5 {
						entries = 256
						pixels = []byte{0, 8, 16, 24, 31, 32, 127, 255}
						indices = []int{0, 8, 16, 24, 31, 32, 127, 255}
					}
					palette := paletteBytes(paletteType, entries)
					want := make([]color.NRGBA, 8)
					for i, n := range indices {
						if storage == 0x40 || (imageType == 5 && storage == 0) {
							switch n % 32 {
							case 8, 9, 10, 11, 12, 13, 14, 15:
								n += 8
							case 16, 17, 18, 19, 20, 21, 22, 23:
								n -= 8
							}
						}
						if paletteType == 1 {
							want[i] = color.NRGBA{R: byte(n%32) * 8, A: 255}
						} else {
							want[i] = color.NRGBA{R: byte(n), G: 42, B: 84, A: 255}
						}
					}
					decoded := checkPixels(t, buildFile(16, buildPicture(4, 2, imageType, paletteType|storage, entries, pixels, palette, 16)), 4, 2, want)
					if decoded.Meta["paletteCount"] != entries/[]int{4: 16, 5: 256}[imageType] || decoded.Meta["selectedPalette"] != 0 {
						t.Fatalf("metadata=%v", decoded.Meta)
					}
				})
			}
		}
	}
}

func TestMultiplePicturesAndPalettes(t *testing.T) {
	palette := paletteBytes(3, 32)
	p := buildPicture(4, 1, 4, 3, 32, []byte{0x11, 0x11}, palette, 16)
	p2 := buildPicture(1, 1, 2, 0, 0, []byte{255, 255, 255}, nil, 16)
	c := color.NRGBA{R: 1, G: 42, B: 84, A: 255}
	decoded := checkPixels(t, buildFile(16, p, p2), 4, 1, []color.NRGBA{c, c, c, c})
	if decoded.Meta["pictureCount"] != 2 || decoded.Meta["paletteCount"] != 2 || decoded.Meta["selectedPicture"] != 0 || len(decoded.Frames) != 0 {
		t.Fatalf("metadata=%v frames=%v", decoded.Meta, decoded.Frames)
	}
	warnings := strings.Join(decoded.Warnings, " ")
	if !strings.Contains(warnings, "first picture") || !strings.Contains(warnings, "first palette") {
		t.Fatalf("warnings=%v", decoded.Warnings)
	}
}

func mipmappedPicture() []byte {
	base := buildPicture(4, 4, 3, 0, 0, bytes.Repeat([]byte{1, 2, 3, 128}, 16), nil, 16)
	p := make([]byte, 80)
	copy(p, base[:48])
	p[17] = 2
	binary.LittleEndian.PutUint16(p[12:], 80)
	binary.LittleEndian.PutUint32(p[8:], 80)
	binary.LittleEndian.PutUint32(p[64:], 64)
	binary.LittleEndian.PutUint32(p[68:], 16)
	p = append(p, base[48:]...)
	p = append(p, bytes.Repeat([]byte{255, 0, 0, 128}, 4)...)
	binary.LittleEndian.PutUint32(p, uint32(len(p)))
	return p
}

func TestMipmapsAndUserHeader(t *testing.T) {
	c := color.NRGBA{R: 1, G: 2, B: 3, A: 255}
	decoded := checkPixels(t, buildFile(16, mipmappedPicture()), 4, 4, []color.NRGBA{c, c, c, c, c, c, c, c, c, c, c, c, c, c, c, c})
	if decoded.Meta["mipmapCount"] != 2 || !strings.Contains(strings.Join(decoded.Warnings, " "), "base level") {
		t.Fatalf("metadata=%v warnings=%v", decoded.Meta, decoded.Warnings)
	}
	p := buildPicture(1, 1, 2, 0, 0, []byte{7, 8, 9}, nil, 128)
	copy(p[48:], "eXt\x00")
	binary.LittleEndian.PutUint32(p[52:], 16)
	checkPixels(t, buildFile(128, p), 1, 1, []color.NRGBA{{R: 7, G: 8, B: 9, A: 255}})
}

func TestMipmapOddHeightUsesShiftedLevelHeight(t *testing.T) {
	// TIM2 restricts mipmap widths, while heights are shifted down per level.
	// A 4x3 base becomes 2x1 at level one; its padded size is still 16 bytes.
	p := mipmappedPicture()
	p = append(p[:80+48:80+48], bytes.Repeat([]byte{255, 0, 0, 128}, 4)...)
	binary.LittleEndian.PutUint16(p[22:], 3)
	binary.LittleEndian.PutUint32(p, uint32(len(p)))
	binary.LittleEndian.PutUint32(p[8:], 64)
	binary.LittleEndian.PutUint32(p[64:], 48)
	c := color.NRGBA{R: 1, G: 2, B: 3, A: 255}
	checkPixels(t, buildFile(16, p), 4, 3, []color.NRGBA{c, c, c, c, c, c, c, c, c, c, c, c})
	// Each declared level must still contain at least one row.
	binary.LittleEndian.PutUint16(p[22:], 1)
	if img, err := (Decoder{}).Decode(buildFile(16, p)); img != nil || err == nil || !strings.Contains(err.Error(), "dimensions") {
		t.Fatalf("accepted empty mipmap level: %v,%v", img, err)
	}
}

func TestMalformedInputs(t *testing.T) {
	base := buildFile(16, buildPicture(2, 2, 3, 0, 0, make([]byte, 16), nil, 16))
	change32 := func(off int, v uint32) []byte {
		d := bytes.Clone(base)
		binary.LittleEndian.PutUint32(d[off:], v)
		return d
	}
	change16 := func(off int, v uint16) []byte {
		d := bytes.Clone(base)
		binary.LittleEndian.PutUint16(d[off:], v)
		return d
	}
	change8 := func(off int, v byte) []byte { d := bytes.Clone(base); d[off] = v; return d }
	for _, tc := range []struct {
		name    string
		data    []byte
		message string
	}{
		{"magic", append([]byte("BAD2"), base[4:]...), "not a TIM2"},
		{"revision", change8(4, 2), "version"},
		{"alignment", change8(5, 2), "alignment"},
		{"empty container", change16(6, 0), "picture count"},
		{"missing second picture", change16(6, 2), "truncated"},
		{"total size", change32(16, 0xffffffff), "truncated"},
		{"short total size", change32(16, 32), "size"},
		{"header too small", change16(28, 32), "header"},
		{"header beyond picture", change16(28, 128), "size"},
		{"image size beyond picture", change32(24, 0xffffffff), "size"},
		{"CLUT size beyond picture", change32(20, 0xffffffff), "size"},
		{"zero dimensions", change16(36, 0), "dimensions"},
		{"oversized dimensions", change32(36, 0xffffffff), "dimensions"},
		{"pixel limit", change32(36, 5001<<16|20000), "limit"},
		{"unsupported picture layout", change8(32, 1), "picture format"},
		{"unknown color type", change8(35, 6), "image type"},
		{"CLUT-only picture", change8(33, 0), "mipmap"},
		{"too many mipmaps", change8(33, 8), "mipmap"},
		{"missing mipmap header", change8(33, 2), "mipmap"},
		{"short raster", buildFile(16, buildPicture(4, 2, 3, 0, 0, make([]byte, 16), nil, 16)), "image data"},
		{"missing indexed CLUT", buildFile(16, buildPicture(4, 2, 4, 0, 0, []byte{0, 0, 0, 0}, nil, 16)), "CLUT"},
		{"incomplete palette", buildFile(16, buildPicture(4, 2, 4, 3, 15, make([]byte, 4), make([]byte, 60), 16)), "CLUT"},
		{"short palette bytes", buildFile(16, buildPicture(4, 2, 4, 3, 16, make([]byte, 4), make([]byte, 16), 16)), "CLUT"},
		{"invalid compound CSM2", buildFile(16, buildPicture(4, 1, 4, 0xc3, 32, make([]byte, 2), make([]byte, 128), 16)), "CLUT"},
		{"invalid compound 8bit", buildFile(16, buildPicture(2, 1, 5, 0x43, 256, make([]byte, 2), make([]byte, 1024), 16)), "CLUT"},
		{"short compound CLUT", buildFile(16, buildPicture(4, 1, 4, 0x43, 16, make([]byte, 2), make([]byte, 64), 16)), "CLUT"},
		{"invalid palette type", buildFile(16, buildPicture(4, 1, 4, 4, 16, make([]byte, 2), make([]byte, 64), 16)), "CLUT"},
		{"direct color with CLUT", buildFile(16, buildPicture(1, 1, 3, 3, 16, make([]byte, 4), make([]byte, 64), 16)), "CLUT"},
		{"odd indexed width", buildFile(16, buildPicture(3, 1, 5, 0x83, 256, make([]byte, 3), make([]byte, 1024), 16)), "width"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			img, err := (Decoder{}).Decode(tc.data)
			if img != nil || err == nil || !strings.Contains(err.Error(), tc.message) {
				t.Fatalf("Decode=(%v,%v), want %q", img, err, tc.message)
			}
		})
	}
	for _, tc := range []struct {
		off   int
		value uint32
	}{{64, 0}, {64, 48}, {68, 32}, {64, 0xffffffff}} {
		p := mipmappedPicture()
		binary.LittleEndian.PutUint32(p[tc.off:], tc.value)
		if img, err := (Decoder{}).Decode(buildFile(16, p)); img != nil || err == nil {
			t.Fatalf("accepted malformed mipmap table at %d", tc.off)
		}
	}
}

func TestTruncatedPrefixes(t *testing.T) {
	for _, data := range [][]byte{
		buildFile(16, buildPicture(2, 2, 3, 0, 0, make([]byte, 16), nil, 16)),
		buildFile(128, buildPicture(4, 2, 4, 3, 16, make([]byte, 4), make([]byte, 64), 128)),
		buildFile(16, mipmappedPicture()),
	} {
		for n := 0; n < len(data); n++ {
			if img, err := (Decoder{}).Decode(data[:n]); img != nil || err == nil {
				t.Fatalf("accepted prefix %d/%d", n, len(data))
			}
		}
	}
}

func TestSignatureAndMetadata(t *testing.T) {
	d := Decoder{}
	for _, data := range [][]byte{nil, []byte("TIM"), []byte("CLT2"), {0x10, 0, 0, 0}} {
		if d.Match(data) || d.MatchSignature(data) {
			t.Fatalf("matched %x", data)
		}
	}
	if !d.Match([]byte("TIM2")) || !d.MatchSignature([]byte("TIM2")) {
		t.Fatal("missing signature")
	}
	info := d.FormatInfo()
	if d.Format() != "tim2" || info.Format != "tim2" || info.Description == "" || len(info.Extensions) != 2 || info.Extensions[0] != ".tm2" || info.Extensions[1] != ".tim2" {
		t.Fatalf("info=%+v", info)
	}
}

func TestWarningsAndStillGIFExport(t *testing.T) {
	p := buildPicture(2, 1, 2, 0, 0, []byte{255, 0, 0, 0, 255, 0}, nil, 16)
	data := buildFile(16, p)
	data[8] = 1
	data = append(data, 0xaa, 0xbb)
	decoded := checkPixels(t, data, 2, 1, []color.NRGBA{{R: 255, A: 255}, {G: 255, A: 255}})
	warnings := strings.Join(decoded.Warnings, " ")
	if !strings.Contains(warnings, "reserved") || !strings.Contains(warnings, "trailing") {
		t.Fatalf("warnings=%v", decoded.Warnings)
	}
	encoded, err := picsetgo.EncodeGIF(decoded)
	if err != nil {
		t.Fatal(err)
	}
	out, err := gif.DecodeAll(bytes.NewReader(encoded))
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Image) != 1 || out.Image[0].Bounds() != image.Rect(0, 0, 2, 1) {
		t.Fatalf("GIF=%+v", out)
	}
	for x, want := range []color.NRGBA{{R: 255, A: 255}, {G: 255, A: 255}} {
		if got := color.NRGBAModel.Convert(out.Image[0].At(x, 0)); got != want {
			t.Fatalf("GIF pixel%d=%v, want %v", x, got, want)
		}
	}
}

func TestPictureAlignmentAndTruncatedExtraPicture(t *testing.T) {
	p := buildPicture(1, 1, 3, 0, 0, []byte{1, 2, 3, 128}, nil, 16)
	unpadded := bytes.Clone(p[:52])
	binary.LittleEndian.PutUint32(unpadded, 52)
	binary.LittleEndian.PutUint32(unpadded[8:], 4)
	if img, err := (Decoder{}).Decode(buildFile(16, unpadded)); img != nil || err == nil || !strings.Contains(err.Error(), "alignment") {
		t.Fatalf("Decode=(%v,%v)", img, err)
	}
	data := buildFile(16, p, p)
	if img, err := (Decoder{}).Decode(data[:len(data)-1]); img != nil || err == nil || !strings.Contains(err.Error(), "truncated") {
		t.Fatalf("accepted incomplete second picture: %v,%v", img, err)
	}
}

func BenchmarkDecodeTIM2(b *testing.B) {
	const width, height = 256, 256
	for _, kind := range []byte{1, 2, 3, 4, 5} {
		b.Run([]string{"", "RGB16", "RGB24", "RGB32", "indexed4", "indexed8"}[kind], func(b *testing.B) {
			size, err := rasterBytes(width, height, kind)
			if err != nil {
				b.Fatal(err)
			}
			pixels := make([]byte, size)
			for i := range pixels {
				pixels[i] = byte(i*37 ^ i>>3)
			}
			var clutType byte
			var palette []byte
			if kind >= 4 {
				clutType = 3
				entries := 16
				if kind == 5 {
					entries = 256
				}
				palette = paletteBytes(clutType, entries)
			}
			data := buildFile(16, buildPicture(width, height, kind, clutType, len(palette)/4, pixels, palette, 16))
			b.ReportAllocs()
			for b.Loop() {
				if _, err := picsetgo.Decode(data); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
