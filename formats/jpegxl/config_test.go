package jpegxl

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"io"
	"testing"
	"testing/iotest"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

const testConfigSignature = "\x00\x00\x00\x0cJXL \x0d\x0a\x87\x0a"
const testConfigFileType = "\x00\x00\x00\x14ftypjxl \x00\x00\x00\x00jxl "

func TestConfigReadsOnlyJPEGXLHeader(t *testing.T) {
	for _, tc := range []struct {
		fixture       string
		width, height int
		model         color.Model
		maxRead       int
	}{
		{"rgba8.jxl", 51, 41, color.NRGBAModel, 16},
		{"gray16.jxl", 51, 41, color.Gray16Model, 65},
		{"gray16-rotated.jxl", 41, 51, color.Gray16Model, 94},
		{"alpha-premultiplied.jxl", 1024, 1024, color.RGBA64Model, 81},
	} {
		t.Run(tc.fixture, func(t *testing.T) {
			data := readFixture(t, tc.fixture)
			r := bytes.NewReader(data)
			cfg, err := DecodeConfig(iotest.OneByteReader(r))
			if err != nil || cfg != (image.Config{ColorModel: tc.model, Width: tc.width, Height: tc.height}) {
				t.Fatalf("DecodeConfig = %+v, %v", cfg, err)
			}
			if got := len(data) - r.Len(); got > tc.maxRead {
				t.Fatalf("DecodeConfig consumed %d bytes, want at most %d", got, tc.maxRead)
			}
		})
	}
}

func TestConfigJPEGXLBoxSizes(t *testing.T) {
	raw := readFixture(t, "rgba8.jxl")
	for _, tc := range []struct {
		name string
		box  []byte
	}{
		{"ordinary", configTestBox("jxlc", raw)},
		{"extended", append(binary.BigEndian.AppendUint64([]byte("\x00\x00\x00\x01jxlc"), uint64(len(raw)+16)), raw...)},
		{"to EOF", append([]byte("\x00\x00\x00\x00jxlc"), raw...)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			base := []byte(testConfigSignature + testConfigFileType)
			base = append(base, configTestBox("Exif", []byte{0, 0, 0, 0, 'I', 'I'})...)
			r := bytes.NewReader(append(base, tc.box...))
			cfg, err := DecodeConfig(r)
			if err != nil || cfg != (image.Config{ColorModel: color.NRGBAModel, Width: 51, Height: 41}) {
				t.Fatalf("DecodeConfig = %+v, %v", cfg, err)
			}
			if r.Len() < len(raw)-16 {
				t.Fatalf("only %d of %d codestream bytes remain", r.Len(), len(raw))
			}
		})
	}
}

func TestConfigJPEGXLFragmentedHeader(t *testing.T) {
	raw := readFixture(t, "rgba8.jxl")
	data := []byte(testConfigSignature + testConfigFileType)
	// Split the magic, other header fields and sample payload across boxes.
	data = append(data, configTestPart(0, raw[:1])...)
	data = append(data, configTestPart(1, nil)...)
	data = append(data, configTestBox("xml ", []byte("<metadata/>"))...)
	data = append(data, configTestPart(2, raw[1:6])...)
	data = append(data, configTestPart(3, raw[6:])...)
	data = append(data, configTestPart(0x80000004, nil)...)
	r := bytes.NewReader(data)
	cfg, err := DecodeConfig(iotest.HalfReader(r))
	if err != nil || cfg != (image.Config{ColorModel: color.NRGBAModel, Width: 51, Height: 41}) {
		t.Fatalf("DecodeConfig = %+v, %v", cfg, err)
	}
	if r.Len() < len(raw)-16 {
		t.Fatalf("only %d of %d codestream bytes remain", r.Len(), len(raw))
	}
}

func TestConfigRejectsInvalidJPEGXLBoxes(t *testing.T) {
	raw := readFixture(t, "rgba8.jxl")
	for _, tc := range []struct {
		name  string
		boxes []byte
		want  error
	}{
		{"short box", []byte("\x00\x00\x00\x07Exif"), nil},
		{"short extended box", binary.BigEndian.AppendUint64([]byte("\x00\x00\x00\x01Exif"), 15), nil},
		{"short extended header", []byte("\x00\x00\x00\x01jxlc\x00\x00"), io.ErrUnexpectedEOF},
		{"large extended box", binary.BigEndian.AppendUint64([]byte("\x00\x00\x00\x01jxlc"), ^uint64(0)), imagelimit.ErrInputTooLarge},
		{"absolute box end exceeds limit", append(binary.BigEndian.AppendUint32(nil, imagelimit.MaxBytes), "jxlc"...), imagelimit.ErrInputTooLarge},
		{"oversized ignored box", append(binary.BigEndian.AppendUint32(nil, imagelimit.MaxBytes), "free"...), imagelimit.ErrInputTooLarge},
		{"no codestream", configTestBox("Exif", []byte{0}), nil},
		{"unbounded unknown box", append([]byte("\x00\x00\x00\x00free"), configTestBox("jxlc", raw)...), nil},
		{"short fragment index", configTestBox("jxlp", []byte{0, 0, 0}), nil},
		{"invalid level box", configTestBox("jxll", []byte{5, 0}), nil},
		{"unbounded non-final fragment", append([]byte("\x00\x00\x00\x00jxlp\x00\x00\x00\x00"), raw...), nil},
		{"out of order start", configTestPart(1, raw), nil},
		{"out of order continuation", append(configTestPart(0, raw[:2]), configTestPart(2, raw[2:])...), nil},
		{"part after final index", append(configTestPart(0x80000000, raw[:2]), configTestPart(1, raw[2:])...), io.ErrUnexpectedEOF},
		{"fragment followed by full box", append(configTestPart(0, raw[:2]), configTestBox("jxlc", raw[2:])...), nil},
		{"declared box ends inside header", append(configTestBox("jxlc", raw[:2]), raw[2:]...), io.ErrUnexpectedEOF},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := append([]byte(testConfigSignature+testConfigFileType), tc.boxes...)
			cfg, err := DecodeConfig(bytes.NewReader(data))
			if cfg != (image.Config{}) || err == nil || (tc.want != nil && !errors.Is(err, tc.want)) {
				t.Fatalf("DecodeConfig = %+v, %v, want error %v", cfg, err, tc.want)
			}
		})
	}
}

func TestConfigRejectsHugeJPEGXLDimensions(t *testing.T) {
	// 0x0aff, small=0, 30-bit height 999999, square aspect ratio,
	// default image metadata and default transform data, all LSB-first.
	packed := uint64(0x0aff) | 3<<17 | 999999<<19 | 1<<49 | 1<<52 | 1<<53
	data := binary.LittleEndian.AppendUint64(nil, packed)
	cfg, err := DecodeConfig(bytes.NewReader(data))
	if cfg != (image.Config{}) || !errors.Is(err, ErrLimit) {
		t.Fatalf("DecodeConfig = %+v, %v, want %v", cfg, err, ErrLimit)
	}
}

func TestConfigLimitsJPEGXLHeaderBytes(t *testing.T) {
	// This 8x8 codestream has a metadata extension declaring 1 MiB + 1
	// bytes, with its transform header still to follow the extension.
	prefix := []byte("\xff\x0a\x41\x40\x0e\x46\x80\x00\x11\x00")
	data := append(prefix, make([]byte, (1<<20)+1)...)
	r := bytes.NewReader(data)
	cfg, err := DecodeConfig(r)
	if cfg != (image.Config{}) || !errors.Is(err, ErrLimit) {
		t.Fatalf("DecodeConfig = %+v, %v, want %v", cfg, err, ErrLimit)
	}
	if got := len(data) - r.Len(); got > 1<<20 {
		t.Fatalf("DecodeConfig read %d bytes, want at most 1 MiB", got)
	}
}

func TestConfigPropagatesJPEGXLReadErrors(t *testing.T) {
	cause := errors.New("read failure")
	for _, prefix := range []string{"", "\xff\x0a", testConfigSignature, testConfigSignature + testConfigFileType + "\x00\x00\x00\x10jxlc\xff\x0a"} {
		r := io.MultiReader(bytes.NewBufferString(prefix), configTestErrorReader{cause})
		if _, err := DecodeConfig(r); !errors.Is(err, cause) {
			t.Errorf("DecodeConfig after %q: %v, want %v", prefix, err, cause)
		}
	}
	if _, err := DecodeConfig(configTestErrorReader{}); !errors.Is(err, io.ErrNoProgress) {
		t.Errorf("DecodeConfig for stalled reader: %v, want %v", err, io.ErrNoProgress)
	}
}

func FuzzConfigJPEGXL(f *testing.F) {
	for _, name := range []string{"rgba8.jxl", "gray16.jxl", "alpha-premultiplied.jxl"} {
		f.Add(readFixture(f, name))
	}
	f.Add([]byte(testConfigSignature + testConfigFileType))
	f.Fuzz(func(t *testing.T, data []byte) {
		cfg, err := DecodeConfig(bytes.NewReader(data))
		if err == nil && (cfg.Width <= 0 || cfg.Height <= 0 || cfg.ColorModel == nil) {
			t.Fatalf("successful DecodeConfig returned invalid header %+v", cfg)
		}
	})
}

func configTestBox(kind string, payload []byte) []byte {
	header := binary.BigEndian.AppendUint32(nil, uint32(8+len(payload)))
	header = append(header, kind...)
	return append(header, payload...)
}

func configTestPart(index uint32, part []byte) []byte {
	return configTestBox("jxlp", append(binary.BigEndian.AppendUint32(nil, index), part...))
}

type configTestErrorReader struct{ err error }

func (r configTestErrorReader) Read([]byte) (int, error) { return 0, r.err }
