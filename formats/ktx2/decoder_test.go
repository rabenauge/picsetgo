package ktx2

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"image"
	"image/color"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/rabenauge/picsetgo"

	"github.com/klauspost/compress/zstd"
)

func TestDecodeSelectsMipFromCurrentReaderPosition(t *testing.T) {
	data := ktxFixture(37, 3, 2, 4, 0, nil,
		[][]byte{bytes.Repeat([]byte{101, 33, 55, 177}, 6), {27, 81, 242, 255}}, nil)
	prefixed := bytes.NewReader(append([]byte("prefix"), data...))
	if _, err := prefixed.Seek(6, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	got, err := DecodeMipLevel(prefixed, 1)
	if err != nil {
		t.Fatal(err)
	}
	if got.Bounds() != image.Rect(0, 0, 1, 1) || got.At(0, 0) != (color.NRGBA{27, 81, 242, 255}) {
		t.Fatalf("mip 1: bounds %v, pixel %v", got.Bounds(), got.At(0, 0))
	}
	base, err := Decode(struct{ io.Reader }{bytes.NewReader(data)})
	if err != nil {
		t.Fatal(err)
	}
	if base.Bounds() != image.Rect(0, 0, 3, 2) || base.At(2, 1) != (color.NRGBA{101, 33, 55, 177}) {
		t.Fatalf("base mip: bounds %v, pixel %v", base.Bounds(), base.At(2, 1))
	}
}

func TestDecodeConfigDoesNotConsumePixels(t *testing.T) {
	data := ktxFixture(50, 1, 1, 4, 0, nil, [][]byte{{36, 71, 191, 255}}, nil)
	payload := binary.LittleEndian.Uint64(data[80:])
	r := bytes.NewReader(data[:payload])
	config, err := DecodeConfig(r)
	if err != nil || config.Width != 1 || config.Height != 1 || config.ColorModel != color.NRGBAModel {
		t.Fatalf("config = %+v, error = %v", config, err)
	}
}

func TestDecodeSmallMipOfOversizedBC6HBase(t *testing.T) {
	// The 10,000² base fits the pixel and file limits. Its decoded RGB16F
	// pixels need 600 MB. Store the zero-filled BC6H blocks in a sparse file.
	const width, levelCount = 10000, 14
	data := ktxFixture(143, width, width, 16, 0, nil, make([][]byte, levelCount), nil)
	end := uint64(len(data))
	for level := levelCount - 1; level >= 0; level-- {
		blocks := (max(1, width>>level) + 3) / 4
		length := uint64(blocks * blocks * 16)
		index := data[80+24*level:]
		binary.LittleEndian.PutUint64(index, end)
		binary.LittleEndian.PutUint64(index[8:], length)
		binary.LittleEndian.PutUint64(index[16:], length)
		end += length
	}
	file, err := os.CreateTemp(t.TempDir(), "bc6h")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if _, err := file.WriteAt(data, 0); err != nil {
		t.Fatal(err)
	}
	if err := file.Truncate(int64(end)); err != nil {
		t.Fatal(err)
	}
	small, err := DecodeMipLevel(file, levelCount-1)
	if err != nil {
		t.Fatalf("decode 1×1 mip: %v", err)
	}
	if small.Bounds() != image.Rect(0, 0, 1, 1) {
		t.Fatalf("small mip bounds = %v", small.Bounds())
	}
	if _, err := DecodeMipLevel(file, 0); err == nil {
		t.Error("decoded base larger than byte limit")
	}
}

func TestDecodePackedRGBA8(t *testing.T) {
	for _, format := range []uint32{51, 57} {
		data := ktxFixture(format, 1, 1, 4, 0, nil, [][]byte{{19, 50, 140, 210}}, nil)
		binary.LittleEndian.PutUint32(data[16:], 4)
		img, err := DecodeMipLevel(bytes.NewReader(data), 0)
		if err != nil {
			t.Fatalf("format %d: %v", format, err)
		}
		if got := img.At(0, 0); got != (color.NRGBA{19, 50, 140, 210}) {
			t.Errorf("format %d: pixel = %v", format, got)
		}
		if img.Meta["sRGB"] != (format == 57) {
			t.Errorf("format %d: sRGB = %v", format, img.Meta["sRGB"])
		}
		binary.LittleEndian.PutUint32(data[16:], 1)
		if _, err := Decode(bytes.NewReader(data)); err == nil {
			t.Errorf("format %d: accepted typeSize=1 for a packed 32-bit type", format)
		}
	}
}

func TestBGRRasterAcrossInputChunks(t *testing.T) {
	// BGR texels occupy three bytes. Input chunks can end inside an image row.
	const w, h = 257, 43
	raw := make([]byte, w*h*3)
	for i := range raw {
		raw[i] = byte(i*73 + i/251)
	}
	data := ktxFixture(30, w, h, 3, 0, nil, [][]byte{raw}, nil)
	img, err := (Decoder{}).Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	for i := range w * h {
		p := raw[3*i:][:3]
		want := color.NRGBA{p[2], p[1], p[0], 255}
		if got := img.At(i%w, i/w); got != want {
			t.Fatalf("pixel %d = %v, want %v", i, got, want)
		}
	}
}

func TestDecodeBC1RGBKeepsOpaqueBlack(t *testing.T) {
	block := []byte{0, 0, 255, 255, 255, 255, 255, 255}
	for _, tc := range []struct {
		format uint32
		alpha  byte
	}{{131, 255}, {132, 255}, {133, 0}, {134, 0}} {
		data := ktxFixture(tc.format, 3, 2, 8, 0, nil, [][]byte{block}, nil)
		img, err := Decode(bytes.NewReader(data))
		if err != nil {
			t.Fatalf("format %d: %v", tc.format, err)
		}
		if got := img.At(2, 1); got != (color.NRGBA{A: tc.alpha}) {
			t.Errorf("format %d: pixel = %v, want black with alpha %d", tc.format, got, tc.alpha)
		}
	}
}

func TestDecodeBC2ThroughBC5AndBC7VulkanFormats(t *testing.T) {
	red := []byte{0, 248, 0, 0, 0, 0, 0, 0}
	first, second := []byte{210, 80, 8, 0, 0, 0, 0, 0}, []byte{45, 13, 8, 0, 0, 0, 0, 0}
	signed := []byte{0x81, 0x7f, 8, 0, 0, 0, 0, 0}
	bc7 := decodeHex(t, "40833e917513007f1132547698badcfe")
	for _, tc := range []struct {
		format uint32
		block  []byte
		want   [2]color.NRGBA
	}{
		{135, append([]byte{0x73, 0, 0, 0, 0, 0, 0, 0}, red...), [2]color.NRGBA{{255, 0, 0, 51}, {255, 0, 0, 119}}},
		{136, append([]byte{0x73, 0, 0, 0, 0, 0, 0, 0}, red...), [2]color.NRGBA{{255, 0, 0, 51}, {255, 0, 0, 119}}},
		{137, append(bytes.Clone(first), red...), [2]color.NRGBA{{255, 0, 0, 210}, {255, 0, 0, 80}}},
		{138, append(bytes.Clone(first), red...), [2]color.NRGBA{{255, 0, 0, 210}, {255, 0, 0, 80}}},
		{139, first, [2]color.NRGBA{{210, 0, 0, 255}, {80, 0, 0, 255}}},
		{140, signed, [2]color.NRGBA{{0, 0, 0, 255}, {255, 0, 0, 255}}},
		{141, append(bytes.Clone(first), second...), [2]color.NRGBA{{210, 45, 0, 255}, {80, 13, 0, 255}}},
		{142, append(bytes.Clone(signed), signed...), [2]color.NRGBA{{0, 0, 0, 255}, {255, 255, 0, 255}}},
		{145, bc7, [2]color.NRGBA{{12, 18, 220, 0}, {27, 28, 207, 16}}},
		{146, bc7, [2]color.NRGBA{{12, 18, 220, 0}, {27, 28, 207, 16}}},
	} {
		data := ktxFixture(tc.format, 2, 1, len(tc.block), 0, nil, [][]byte{tc.block}, nil)
		got, err := DecodeMipLevel(bytes.NewReader(data), 0)
		if err != nil {
			t.Fatalf("format %d: %v", tc.format, err)
		}
		for x, want := range tc.want {
			if pixel := got.At(x, 0); pixel != want {
				t.Errorf("format %d pixel %d = %v, want %v", tc.format, x, pixel, want)
			}
		}
	}
}

func TestDecodeBC6HPreservesNativeHalfSamples(t *testing.T) {
	// Reference blocks and samples are also exercised by the DDS test suite.
	for _, tc := range []struct {
		format uint32
		block  string
		want   [6]uint16
	}{
		{143, "038000c0fb5f427c1132547698badcfe", [6]uint16{0x0000, 0x002e, 0x3a2f, 0x07c0, 0x042f, 0x3c4e}},
		{144, "83d000f8e5eb7fc81032547698badcfe", [6]uint16{0xdc27, 0x005d, 0xbf17, 0xd0a2, 0x0051, 0xb515}},
	} {
		data := ktxFixture(tc.format, 2, 1, 16, 0, nil, [][]byte{decodeHex(t, tc.block)}, nil)
		got, err := DecodeMipLevel(bytes.NewReader(data), 0)
		if err != nil {
			t.Fatalf("format %d: %v", tc.format, err)
		}
		hdr, ok := got.Image.(*FloatImage)
		if !ok {
			t.Fatalf("format %d: expected *FloatImage, got %T", tc.format, got.Image)
		}
		if len(hdr.Pix) != len(tc.want) || [6]uint16(hdr.Pix) != tc.want {
			t.Errorf("format %d native samples = %x, want %x", tc.format, hdr.Pix, tc.want)
		}
	}
}

func TestDecodeTextureOrientationAndSwizzle(t *testing.T) {
	data := ktxFixture(16, 2, 2, 2, 0,
		[]string{"KTXorientation\x00lu\x00", "KTXswizzle\x00rrrg\x00"},
		[][]byte{{10, 100, 20, 110, 30, 120, 40, 130}}, nil)
	img, err := Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if got := img.At(0, 0); got != (color.NRGBA{40, 40, 40, 130}) {
		t.Errorf("top-left pixel = %v", got)
	}
	if got := img.At(1, 1); got != (color.NRGBA{10, 10, 10, 100}) {
		t.Errorf("bottom-right pixel = %v", got)
	}
}

func TestDecodeSwizzleBetweenSRGBAndAlpha(t *testing.T) {
	data := ktxFixture(43, 1, 1, 4, 0, []string{"KTXswizzle\x00agbr\x00"},
		[][]byte{{128, 40, 20, 128}}, nil)
	img, err := Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := img.At(0, 0), (color.NRGBA{R: 188, G: 40, B: 20, A: 55}); got != want {
		t.Fatalf("sRGB with alpha swizzle pixel=%v, want %v", got, want)
	}
}

func TestDecodePremultipliedAlpha(t *testing.T) {
	data := ktxFixture(37, 1, 1, 4, 0, nil, [][]byte{{64, 32, 0, 128}}, nil)
	dfd := binary.LittleEndian.Uint32(data[48:])
	data[dfd+15] = 1
	img, err := Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if got := img.At(0, 0); got != (color.NRGBA{128, 64, 0, 128}) {
		t.Errorf("pixel = %v", got)
	}
}

func TestDecodeSupercompressionChecksInflatedSize(t *testing.T) {
	for _, scheme := range []uint32{2, 3} {
		compress := testCompressor(t, scheme)
		for _, raw := range [][]byte{{10, 20, 30, 40}, {10, 20, 30}, {10, 20, 30, 40, 50}} {
			data := ktxFixture(37, 1, 1, 4, scheme, nil, [][]byte{compress(raw)}, []int{4})
			img, err := Decode(bytes.NewReader(data))
			if len(raw) == 4 {
				if err != nil || img.At(0, 0) != (color.NRGBA{10, 20, 30, 40}) {
					t.Fatalf("scheme %d: image = %v, error = %v", scheme, img, err)
				}
				continue
			}
			if err == nil {
				t.Errorf("scheme %d accepted %d inflated bytes for a 4-byte level", scheme, len(raw))
			}
		}
		corrupt := compress([]byte{10, 20, 30, 40})
		corrupt[len(corrupt)-1] ^= 255
		data := ktxFixture(37, 1, 1, 4, scheme, nil, [][]byte{corrupt}, []int{4})
		if _, err := Decode(bytes.NewReader(data)); err == nil {
			t.Errorf("scheme %d accepted a frame with an invalid checksum", scheme)
		}
	}
}

func TestDecodeRejectsUnterminatedMetadataKey(t *testing.T) {
	for _, n := range []int{5, 300} {
		key := strings.Repeat("x", n)
		data := ktxFixture(37, 1, 1, 4, 0, []string{key + "\x00value"}, [][]byte{{1, 2, 3, 4}}, nil)
		if _, err := Decode(bytes.NewReader(data)); err != nil {
			t.Fatalf("failed to skip %d-byte metadata key: %v", n, err)
		}
		kvd := binary.LittleEndian.Uint32(data[56:])
		data[int(kvd)+4+n] = 'x'
		if _, err := Decode(bytes.NewReader(data)); err == nil {
			t.Errorf("accepted %d-byte metadata key without a terminator", n)
		}
	}
}

func TestDecodeRejectsInvalidSectionsAndUnsupportedTextureTypes(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func([]byte)
	}{
		{"KTX1", func(data []byte) { data[5] = '1'; data[6] = '1' }},
		{"array", func(data []byte) { data[32] = 1 }},
		{"cubemap", func(data []byte) { data[36] = 6 }},
		{"3D", func(data []byte) { data[28] = 1 }},
		{"1D", func(data []byte) { data[24] = 0 }},
		{"BasisLZ", func(data []byte) { data[44] = 1 }},
		{"overlapping DFD and level", func(data []byte) { binary.LittleEndian.PutUint64(data[80:], 104) }},
		{"DFD out of bounds", func(data []byte) { binary.LittleEndian.PutUint32(data[52:], 0xfffffff0) }},
		{"level out of bounds", func(data []byte) { binary.LittleEndian.PutUint64(data[80:], 0xfffffffffffffff0) }},
		{"unexpected decoded length", func(data []byte) { data[96] = 8 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := ktxFixture(37, 1, 1, 4, 0, nil, [][]byte{{1, 2, 3, 4}}, nil)
			tc.edit(data)
			if _, err := Decode(bytes.NewReader(data)); err == nil {
				t.Fatal("decode accepted invalid or unsupported file")
			}
		})
	}
}

func TestDecodeRejectsTruncatedRasterFromStream(t *testing.T) {
	data := ktxFixture(37, 1, 1, 4, 0, nil, [][]byte{{1, 2, 3, 4}}, nil)
	if _, err := Decode(strings.NewReader(string(data[:len(data)-1]))); err == nil {
		t.Fatal("decode accepted truncated mip")
	}
	if _, err := Decode(struct{ io.Reader }{bytes.NewReader(data[:len(data)-1])}); err == nil {
		t.Fatal("decode accepted truncated mip from forward-only input")
	}
}

func decodeHex(t *testing.T, value string) []byte {
	t.Helper()
	data, err := hex.DecodeString(value)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// ktxFixture builds a 2D fixture with physical mip levels in smallest-first order.
func ktxFixture(vkFormat uint32, width, height, blockBytes int, scheme uint32, pairs []string, levels [][]byte, inflated []int) []byte {
	const fileIdentifier = "\xabKTX 20\xbb\r\n\x1a\n"
	header := make([]byte, 80+24*len(levels))
	copy(header, fileIdentifier)
	for i, v := range []uint32{vkFormat, 1, uint32(width), uint32(height), 0, 0, 1, uint32(len(levels)), scheme} {
		binary.LittleEndian.PutUint32(header[12+4*i:], v)
	}
	channels := blockBytes
	model, extent := byte(1), byte(0)
	sampleBits := byte(8)
	if vkFormat >= 131 {
		channels, model, extent = 1, 128, 3
		sampleBits = byte(8 * blockBytes)
		switch vkFormat {
		case 135, 136: // BC2
			channels, model, sampleBits = 2, 129, 64
		case 137, 138: // BC3
			channels, model, sampleBits = 2, 130, 64
		case 139, 140: // BC4
			model = 131
		case 141, 142: // BC5
			channels, model, sampleBits = 2, 132, 64
		case 143, 144: // BC6H
			model = 133
		case 145, 146: // BC7
			model = 134
		case 147, 148, 153, 154: // ETC2 RGB and EAC R11
			model = 161
		case 149, 150, 151, 152, 155, 156: // ETC2 A1/RGBA and EAC RG11
			channels, model, sampleBits = 2, 161, 64
		case 1000054000, 1000054001, 1000054004, 1000054005: // PVRTC1
			model = 164
		case 1000054002, 1000054003, 1000054006, 1000054007: // PVRTC2
			model = 165
		}
	}
	dfd := make([]byte, 28+16*channels)
	binary.LittleEndian.PutUint32(dfd, uint32(len(dfd)))
	binary.LittleEndian.PutUint16(dfd[8:], 2)
	binary.LittleEndian.PutUint16(dfd[10:], uint16(len(dfd)-4))
	dfd[12], dfd[13], dfd[14] = model, 1, 1
	switch vkFormat {
	case 15, 22, 29, 36, 43, 50, 57, 132, 134, 136, 138, 146, 1000054004, 1000054005, 1000054006, 1000054007:
		dfd[14] = 2
	}
	dfd[16], dfd[17], dfd[20] = extent, extent, byte(blockBytes)
	switch vkFormat {
	case 1000054000, 1000054002, 1000054004, 1000054006:
		dfd[16] = 7
	} // 8x4 words at 2bpp
	if vkFormat >= 157 && vkFormat <= 184 {
		dim := astcFootprints[(vkFormat-157)/2]
		dfd[12], dfd[16], dfd[17] = 162, byte(dim[0]-1), byte(dim[1]-1)
	}
	if vkFormat >= 147 && vkFormat <= 184 {
		srgb := vkFormat%2 == 0 && (vkFormat < 153 || vkFormat > 156)
		if srgb {
			dfd[14] = 2
		}
	}
	for channel := range channels {
		sample := dfd[28+16*channel:]
		sample[0], sample[2], sample[3], sample[12] = sampleBits*byte(channel), sampleBits-1, byte(channel), 255
		if channel == 3 {
			sample[3] = 15
		}
		switch vkFormat {
		case 30, 36, 44, 50: // BGR(A) channel order
			if channel < 3 {
				sample[3] = byte(2 - channel)
			}
		case 133, 134: // BC1 with alpha
			sample[3] = 1
		case 135, 136, 137, 138: // Alpha block before color
			if channel == 0 {
				sample[3] = 15
			} else {
				sample[3] = 0
			}
		case 140, 142: // Signed BC4/BC5
			sample[3] |= 0x40
		case 147, 148, 149, 150: // ETC2 color, with optional overlapping punch-through alpha
			sample[3] = 2
			if channel == 1 {
				sample[0], sample[3] = 0, 15
			}
		case 151, 152: // ETC2 alpha precedes the color block
			if channel == 0 {
				sample[3] = 15
			} else {
				sample[3] = 2
			}
		case 1000054000, 1000054001, 1000054004, 1000054005:
			binary.LittleEndian.PutUint32(sample[12:], 0xffffffff)
		case 143, 144: // Floating-point BC6H
			sample[3] |= 0x80
			binary.LittleEndian.PutUint32(sample[12:], 0x3f800000)
			if vkFormat == 144 {
				sample[3] |= 0x40
				binary.LittleEndian.PutUint32(sample[8:], 0xbf800000)
			}
		}
		if vkFormat >= 147 && vkFormat <= 184 {
			binary.LittleEndian.PutUint32(sample[12:], 0xffffffff)
			if vkFormat == 154 || vkFormat == 156 {
				sample[3] |= 0x40
				binary.LittleEndian.PutUint32(sample[8:], 0x80000000)
				binary.LittleEndian.PutUint32(sample[12:], 0x7fffffff)
			}
			if sample[3] == 15 && dfd[14] == 2 {
				sample[3] |= 0x10 // Alpha remains linear with sRGB.
			}
		}
	}
	binary.LittleEndian.PutUint32(header[48:], uint32(len(header)))
	binary.LittleEndian.PutUint32(header[52:], uint32(len(dfd)))
	var kvd []byte
	for _, pair := range pairs {
		kvd = binary.LittleEndian.AppendUint32(kvd, uint32(len(pair)))
		kvd = append(kvd, pair...)
		kvd = append(kvd, make([]byte, (4-len(pair)%4)%4)...)
	}
	if len(kvd) != 0 {
		binary.LittleEndian.PutUint32(header[56:], uint32(len(header)+len(dfd)))
		binary.LittleEndian.PutUint32(header[60:], uint32(len(kvd)))
	}
	start := len(header) + len(dfd) + len(kvd)
	alignment := 1
	if scheme == 0 {
		alignment = max(4, blockBytes)
		if blockBytes == 3 {
			alignment = 12
		}
	}
	var payload []byte
	for i := len(levels) - 1; i >= 0; i-- {
		pad := (alignment - (start+len(payload))%alignment) % alignment
		payload = append(payload, make([]byte, pad)...)
		n := len(levels[i])
		if inflated != nil {
			n = inflated[i]
		}
		index := header[80+24*i:]
		binary.LittleEndian.PutUint64(index, uint64(start+len(payload)))
		binary.LittleEndian.PutUint64(index[8:], uint64(len(levels[i])))
		binary.LittleEndian.PutUint64(index[16:], uint64(n))
		payload = append(payload, levels[i]...)
	}
	return append(append(append(header, dfd...), kvd...), payload...)
}

func TestPVRTC1MipAndDisplay(t *testing.T) {
	// The second pixel of this 2x1 mip is a golden value from Imagination's SDK.
	raw := make([]byte, 32)
	for i := range raw {
		raw[i] = byte(17 + 37*i)
	}
	for _, tc := range []struct {
		vk   uint32
		srgb bool
		want color.NRGBA
	}{
		{1000054000, false, color.NRGBA{125, 135, 135, 167}},
		{1000054001, false, color.NRGBA{86, 167, 168, 212}},
		{1000054004, true, color.NRGBA{125, 135, 135, 167}},
		{1000054005, true, color.NRGBA{86, 167, 168, 212}},
	} {
		base := make([]byte, 32)
		for _, scheme := range []uint32{0, 2, 3} {
			encode := testCompressor(t, scheme)
			data := ktxFixture(tc.vk, 4, 2, 8, scheme, []string{"KTXorientation\x00lu\x00", "KTXswizzle\x00bgra\x00"}, [][]byte{encode(base), encode(raw)}, []int{32, 32})
			img, err := DecodeMipLevel(bytes.NewBuffer(data), 1)
			if err != nil {
				t.Fatalf("vk %d scheme %d: %v", tc.vk, scheme, err)
			}
			if got := img.At(0, 0); got != tc.want || img.Meta["sRGB"] != tc.srgb {
				t.Errorf("vk %d scheme %d: got %v sRGB %v", tc.vk, scheme, got, img.Meta["sRGB"])
			}
		}
	}
	for _, data := range [][]byte{
		ktxFixture(1000054000, 1, 1, 8, 0, nil, [][]byte{raw[:8]}, nil),
		ktxFixture(1000054000, 3, 1, 8, 0, nil, [][]byte{raw}, nil),
	} {
		if _, err := DecodeConfig(bytes.NewReader(data)); err == nil {
			t.Error("accepted invalid PVRTC1 dimensions or mip length")
		}
	}
}

func testCompressor(t *testing.T, scheme uint32) func([]byte) []byte {
	t.Helper()
	switch scheme {
	case 2:
		w, err := zstd.NewWriter(nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { w.Close() })
		return func(src []byte) []byte { return w.EncodeAll(src, nil) }
	case 3:
		return func(src []byte) []byte {
			var buf bytes.Buffer
			w := zlib.NewWriter(&buf)
			if _, err := w.Write(src); err != nil {
				t.Fatal(err)
			}
			if err := w.Close(); err != nil {
				t.Fatal(err)
			}
			return buf.Bytes()
		}
	default:
		return func(src []byte) []byte { return src }
	}
}

func TestPVRTC2MipAndDisplay(t *testing.T) {
	// Read a 7x3 mip from a 14x6 texture. It has one red word at 2bpp,
	// or a red and a green word at 4bpp. H selects the local endpoints.
	red := []byte{0, 0, 0, 0, 0, 0xfc, 0, 0x80}
	green := []byte{0, 0, 0, 0, 0xe0, 0x83, 0, 0x80}
	for _, tc := range []struct {
		vk           uint32
		twoBPP, srgb bool
	}{
		{1000054002, true, false}, {1000054003, false, false}, {1000054006, true, true}, {1000054007, false, true},
	} {
		baseWords := 8
		mip := append(bytes.Clone(red), green...)
		want := color.NRGBA{G: 255, A: 255}
		if tc.twoBPP {
			baseWords = 4
			mip = red
			want = color.NRGBA{R: 255, A: 255}
		}
		base := bytes.Repeat(red, baseWords)
		for _, scheme := range []uint32{0, 2, 3} {
			encode := testCompressor(t, scheme)
			data := ktxFixture(tc.vk, 14, 6, 8, scheme, []string{"KTXorientation\x00lu\x00"}, [][]byte{encode(base), encode(mip)}, []int{len(base), len(mip)})
			img, err := DecodeMipLevel(bytes.NewReader(data), 1)
			if err != nil {
				t.Fatal(err)
			}
			if got := img.At(0, 0); got != want || img.Meta["sRGB"] != tc.srgb {
				t.Errorf("vk %d scheme %d: pixel %v, sRGB %v", tc.vk, scheme, got, img.Meta["sRGB"])
			}
		}
		bad := ktxFixture(tc.vk, 7, 3, 8, 0, nil, [][]byte{mip[:len(mip)-1]}, nil)
		if _, err := DecodeConfig(bytes.NewReader(bad)); err == nil {
			t.Error("accepted a short PVRTC2 level")
		}
	}
}

func TestETCAndEAC(t *testing.T) {
	rgb := []byte{0xf0, 0, 0, 0, 0, 0, 0, 0}
	punch := []byte{0, 0, 0, 0, 255, 255, 0, 0}
	rgba := append([]byte{85, 0, 0, 0, 0, 0, 0, 0}, rgb...)
	high := []byte{127, 0xf0, 255, 255, 255, 255, 255, 255}
	low := []byte{0x81, 0xf0, 0, 0, 0, 0, 0, 0}
	blue := color.NRGBA{2, 2, 255, 255}
	const scheme = 2
	compress := testCompressor(t, scheme)
	for _, tc := range []struct {
		id    uint32
		block []byte
		want  color.NRGBA
		srgb  bool
	}{
		{147, rgb, blue, false}, {148, rgb, blue, true},
		{149, punch, color.NRGBA{}, false}, {150, punch, color.NRGBA{}, true},
		{151, rgba, color.NRGBA{2, 2, 255, 85}, false}, {152, rgba, color.NRGBA{2, 2, 255, 85}, true},
		{153, high, color.NRGBA{0, 0, 255, 255}, false},
		{154, low, color.NRGBA{A: 255}, false},
		{155, bytes.Repeat(high, 2), color.NRGBA{0, 255, 255, 255}, false},
		{156, append(bytes.Clone(low), high...), color.NRGBA{0, 255, 0, 255}, false},
	} {
		mip := bytes.Repeat(tc.block, 2)
		base := bytes.Repeat(tc.block, 8)
		data := ktxFixture(tc.id, 14, 6, len(tc.block), scheme, []string{"KTXorientation\x00lu\x00", "KTXswizzle\x00bgra\x00"}, [][]byte{compress(base), compress(mip)}, []int{len(base), len(mip)})
		img, err := DecodeMipLevel(bytes.NewBuffer(data), 1)
		if err != nil {
			t.Fatalf("format %d: %v", tc.id, err)
		}
		if img.At(2, 0) != tc.want || img.Meta["sRGB"] != tc.srgb {
			t.Errorf("format %d: got %v, sRGB %v", tc.id, img.At(2, 0), img.Meta["sRGB"])
		}
		data = ktxFixture(tc.id, 4, 4, len(tc.block), 0, nil, [][]byte{tc.block}, nil)
		binary.LittleEndian.PutUint32(data[40:], 0)
		if _, err := DecodeConfig(bytes.NewReader(data)); err == nil {
			t.Errorf("format %d accepted generated mipmaps", tc.id)
		}
	}
}

var astcFootprints = [][2]int{{4, 4}, {5, 4}, {5, 5}, {6, 5}, {6, 6}, {8, 5}, {8, 6}, {8, 8}, {10, 5}, {10, 6}, {10, 8}, {10, 10}, {12, 10}, {12, 12}}

func TestASTCFootprints(t *testing.T) {
	block := []byte{0xfc, 0xfd, 255, 255, 255, 255, 255, 255, 0, 0, 0, 0, 0, 0, 255, 255}
	var raw []byte
	for n := range 6 {
		block[8], block[9] = byte(n*40), byte(n*40)
		raw = append(raw, block...)
	}
	compressors := map[uint32]func([]byte) []byte{
		0: testCompressor(t, 0), 2: testCompressor(t, 2), 3: testCompressor(t, 3),
	}
	for i, dim := range astcFootprints {
		w, h := 2*dim[0]+1, dim[1]+1
		for variant := range 2 {
			id := uint32(157 + 2*i + variant)
			scheme := []uint32{0, 2, 3}[i%3]
			compress := compressors[scheme]
			data := ktxFixture(id, w, h, 16, scheme, []string{"KTXorientation\x00lu\x00", "KTXswizzle\x00bgra\x00"}, [][]byte{compress(raw), compress(block)}, []int{len(raw), len(block)})
			img, err := DecodeMipLevel(bytes.NewBuffer(data), 0)
			if err != nil {
				t.Fatalf("format %d: %v", id, err)
			}
			if img.Meta["sRGB"] != (variant == 1) || img.Meta["mipmapCount"] != 2 {
				t.Fatalf("format %d: metadata %v", id, img.Meta)
			}
			for y := range h {
				for x := range w {
					b := (w-1-x)/dim[0] + 3*((h-1-y)/dim[1])
					if got := img.At(x, y); got != (color.NRGBA{B: byte(40 * b), A: 255}) {
						t.Fatalf("format %d at (%d,%d): %v", id, x, y, got)
					}
				}
			}
			binary.LittleEndian.PutUint64(data[96:], uint64(len(raw)-1))
			if _, err := DecodeConfig(bytes.NewReader(data)); err == nil {
				t.Errorf("format %d accepted invalid mip length", id)
			}
		}
	}
}

func TestASTCReportsInvalidBlockBeforeReadingRestOfLevel(t *testing.T) {
	// Two chunks of 4x4 blocks. The first chunk contains an invalid block,
	// and the second is absent from this forward-only stream.
	block := []byte{0xfc, 0xfd, 255, 255, 255, 255, 255, 255, 0, 0, 0, 0, 0, 0, 255, 255}
	level := bytes.Repeat(block, 4096)
	clear(level[16:32])
	data := ktxFixture(157, 256, 256, 16, 0, nil, [][]byte{level}, nil)
	_, err := Decode(bytes.NewBuffer(data[:len(data)-len(level)/2]))
	if err == nil || !strings.Contains(err.Error(), "ASTC block (1,0)") || !strings.Contains(err.Error(), "invalid ASTC block") {
		t.Fatalf("malformed block: %v", err)
	}

	copy(level[16:32], block)
	data = ktxFixture(157, 256, 256, 16, 0, nil, [][]byte{level}, nil)
	_, err = Decode(bytes.NewBuffer(data[:len(data)-1]))
	if !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("truncated final block: %v", err)
	}
}

func TestCollectionMip(t *testing.T) {
	data := ktxFixture(37, 3, 2, 4, 0, nil, [][]byte{make([]byte, 24), {27, 81, 242, 255}}, nil)
	c, err := picsetgo.OpenCollectionBytes(data)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	info, err := c.Info(1)
	if err != nil || info.Kind != picsetgo.EntryMipLevel || info.Level != 1 {
		t.Fatal(info, err)
	}
	img, err := c.Decode(1)
	if err != nil || img.Bounds().Size() != image.Pt(info.Width, info.Height) {
		t.Fatal(img, err)
	}
}
