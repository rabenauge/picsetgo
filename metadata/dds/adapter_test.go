package dds_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"os"
	"reflect"
	"testing"
	"testing/iotest"

	codec "github.com/rabenauge/picsetgo/formats/dds"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/dds"
)

var le = binary.LittleEndian

func header(width, height, depth, mipmaps, caps2 uint32, fourCC string) []byte {
	b := make([]byte, 128)
	copy(b, "DDS ")
	for offset, value := range map[int]uint32{
		4: 124, 8: 0x1007, 12: height, 16: width, 24: depth, 28: mipmaps,
		76: 32, 80: 4, 108: 0x1000, 112: caps2,
	} {
		le.PutUint32(b[offset:], value)
	}
	copy(b[84:88], fourCC)
	return b
}

func dx10(b []byte, format, dimension, misc, array, alpha uint32) []byte {
	for _, v := range []uint32{format, dimension, misc, array, alpha} {
		b = le.AppendUint32(b, v)
	}
	return b
}

func TestRegistryReadsDX10CubeArrayFromHeaderOnly(t *testing.T) {
	// Typeless BC7 is identifiable from the header and lies outside the
	// current pixel decoder's format and resource support.
	b := dx10(header(64, 64, 0, 4, 0, "DX10"), 97, 3, 4, 3, 4)
	ctx := t.Context()
	reg := &metadata.Registry{}
	if err := reg.Register(dds.Adapter{}); err != nil {
		t.Fatal(err)
	}
	caps, err := reg.Capabilities("dds")
	if err != nil || !caps.CanRead || !caps.CanRewriteLosslessly || !caps.Fields["alphaMode"].Set || !caps.Fields["sRGB"].Set {
		t.Fatalf("capabilities = %+v, %v", caps, err)
	}

	r := bytes.NewReader(append(bytes.Clone(b), "texture payload"...))
	m, err := reg.Read(ctx, "dds", r)
	if err != nil {
		t.Fatal(err)
	}
	if r.Len() != len("texture payload") || m.Format != "dds" || m.Variant != "DX10" ||
		m.Width != 64 || m.Height != 64 || m.Texture == nil {
		t.Fatalf("metadata = %+v, remaining bytes = %d", m, r.Len())
	}
	x := m.Texture
	if x.TextureFormat != "BC7_TYPELESS" || x.BitsPerBlock != 128 || x.BitsPerPixel != 8 || x.NativeFlags["miscFlag"] != 4 || !x.IsArray {
		t.Fatal(x)
	}
	if x.Type != "cubemap" || x.ArraySize != 3 || x.FaceCount != 6 || x.Depth != 0 ||
		x.DXGIFormat == nil || *x.DXGIFormat != 97 || x.GPUCompression != "BC7" ||
		x.BytesPerBlock != 16 || x.BlockWidth != 4 || x.BlockHeight != 4 || x.AlphaMode != "Custom" {
		t.Fatalf("texture = %+v", x)
	}
	if want := []metadata.TextureLevel{
		{Width: 64, Height: 64}, {Width: 32, Height: 32},
		{Width: 16, Height: 16}, {Width: 8, Height: 8},
	}; !reflect.DeepEqual(x.MipmapLevels, want) || x.MipmapCount != 4 {
		t.Fatalf("mipmaps = %+v", x.MipmapLevels)
	}
	if want := []string{"+X", "-X", "+Y", "-Y", "+Z", "-Z"}; !reflect.DeepEqual(x.CubeFaces, want) {
		t.Fatalf("cube faces = %v", x.CubeFaces)
	}
	if len(m.Native) != 2 || m.Native[0].Name != "DDS_HEADER" || !bytes.Equal(m.Native[0].Data, b[4:128]) ||
		m.Native[1].Name != "DDS_HEADER_DXT10" || !bytes.Equal(m.Native[1].Data, b[128:]) {
		t.Fatalf("native headers = %+v", m.Native)
	}
	if err := reg.Update(ctx, "dds", bytes.NewReader(b), io.Discard, nil); err == nil {
		t.Fatalf("accepted a header without its texture payload: %v", err)
	}
}

func TestLegacyPartialCubemapAndPremultipliedAlpha(t *testing.T) {
	b := header(8, 8, 0, 3, 0x200|0x400|0x2000|0x4000, "DXT4")
	m, err := (dds.Adapter{}).Read(t.Context(), iotest.OneByteReader(bytes.NewReader(b)))
	if err != nil {
		t.Fatal(err)
	}
	x := m.Texture
	if m.Variant != "legacy" || x.Type != "cubemap" || x.FaceCount != 3 ||
		!reflect.DeepEqual(x.CubeFaces, []string{"+X", "-Y", "+Z"}) ||
		x.FourCC != "DXT4" || x.GPUCompression != "BC3" || x.AlphaMode != "Premultiplied" ||
		x.DXGIFormat != nil || x.ArraySize != 0 {
		t.Fatalf("legacy texture = %+v", x)
	}
}

func TestDDS1DAndVolumeMipmaps(t *testing.T) {
	one := dx10(header(9, 1, 0, 4, 0, "DX10"), 61, 2, 0, 2, 3)
	noHeight := bytes.Clone(one)
	le.PutUint32(noHeight[8:], le.Uint32(noHeight[8:])&^2)
	le.PutUint32(noHeight[12:], 0)
	three := dx10(header(8, 4, 16, 5, 0x200000, "DX10"), 28, 4, 0, 1, 1)
	le.PutUint32(three[8:], le.Uint32(three[8:])|0x800000)
	legacy := header(8, 4, 16, 5, 0x200000, "DXT1")
	oneLevels := []metadata.TextureLevel{{Width: 9, Height: 1}, {Width: 4, Height: 1}, {Width: 2, Height: 1}, {Width: 1, Height: 1}}
	volumeLevels := []metadata.TextureLevel{{Width: 8, Height: 4, Depth: 16}, {Width: 4, Height: 2, Depth: 8}, {Width: 2, Height: 1, Depth: 4}, {Width: 1, Height: 1, Depth: 2}, {Width: 1, Height: 1, Depth: 1}}
	for _, tc := range []struct {
		name   string
		src    []byte
		typ    string
		depth  uint32
		array  uint32
		levels []metadata.TextureLevel
	}{
		{"1d array", one, "1D", 0, 2, oneLevels},
		{"1d array without height", noHeight, "1D", 0, 2, oneLevels},
		{"DX10 volume", three, "3D", 16, 1, volumeLevels},
		{"legacy volume", legacy, "3D", 16, 0, volumeLevels},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, err := (dds.Adapter{}).Read(t.Context(), bytes.NewReader(tc.src))
			if err != nil {
				t.Fatal(err)
			}
			x := m.Texture
			if x.Type != tc.typ || x.Depth != tc.depth || x.ArraySize != tc.array ||
				!reflect.DeepEqual(x.MipmapLevels, tc.levels) {
				t.Fatalf("texture = %+v", x)
			}
		})
	}
}

func TestUncompressedMasksRemainExact(t *testing.T) {
	b := header(16, 4, 0, 0, 0, "")
	for offset, value := range map[int]uint32{
		8: 0x100f, 20: 32, 80: 0x40, 88: 16, 92: 0xf800, 96: 0x07e0, 100: 0x001f,
	} {
		le.PutUint32(b[offset:], value)
	}
	m, err := (dds.Adapter{}).Read(t.Context(), bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	if m.Technical == nil || m.Technical.ColorModel != "RGB" || !reflect.DeepEqual(m.Technical.BitsPerChannel, []int{5, 6, 5}) || m.Technical.HasAlpha == nil || *m.Technical.HasAlpha {
		t.Fatal(m.Technical)
	}
	var details struct {
		Pitch        uint32    `json:"pitch"`
		ChannelMasks [4]uint32 `json:"channelMasks"`
	}
	if err := json.Unmarshal(m.DecoderFields, &details); err != nil {
		t.Fatal(err)
	}
	if m.Texture.BitsPerPixel != 16 || m.Texture.GPUCompression != "" || m.Texture.MipmapCount != 1 ||
		details.Pitch != 32 || details.ChannelMasks != [4]uint32{0xf800, 0x07e0, 0x001f, 0} {
		t.Fatalf("metadata = %+v, details = %+v", m.Texture, details)
	}
}

func TestNumericLegacyFourCCRemainsNumeric(t *testing.T) {
	b := header(4, 4, 0, 1, 0, "")
	le.PutUint32(b[84:88], 113)
	m, err := (dds.Adapter{}).Read(t.Context(), bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	var d struct {
		FourCCCode uint32 `json:"fourCCCode"`
	}
	if err := json.Unmarshal(m.DecoderFields, &d); err != nil {
		t.Fatal(err)
	}
	if m.Texture.FourCC != "" || d.FourCCCode != 113 {
		t.Fatalf("numeric legacy format = %+v, code = %d", m.Texture, d.FourCCCode)
	}
}

func TestMetadataAndDecoderAcceptReferenceFiles(t *testing.T) {
	for _, tc := range []struct {
		name, compression string
		srgb              bool
	}{
		{"legacy-dxt5.dds", "BC3", false},
		{"bc1-srgb.dds", "BC1", true},
		{"bc2-unorm.dds", "BC2", false},
		{"bc3-srgb.dds", "BC3", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data, err := os.ReadFile("../../testimgs/regression/dds/" + tc.name)
			if err != nil {
				t.Fatal(err)
			}
			m, err := (dds.Adapter{}).Read(t.Context(), bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			cfg, err := codec.DecodeConfig(bytes.NewReader(data))
			if err != nil || m.Width != cfg.Width || m.Height != cfg.Height ||
				m.Texture.GPUCompression != tc.compression || m.Texture.SRGB != tc.srgb {
				t.Fatalf("metadata=%+v texture=%+v config=%+v error=%v", m, m.Texture, cfg, err)
			}
		})
	}
}

func TestDDSInvalidHeaders(t *testing.T) {
	legacy := header(4, 4, 0, 1, 0, "DXT1")
	extended := dx10(header(4, 4, 0, 1, 0, "DX10"), 71, 3, 0, 1, 0)
	cases := map[string][]byte{
		"short header": legacy[:127], "short DX10 extension": extended[:147],
		"zero width":              header(0, 4, 0, 1, 0, "DXT1"),
		"impossible mipmap count": header(4, 4, 0, 4, 0, "DXT1"),
		"volume missing depth":    header(4, 4, 0, 1, 0x200000, "DXT1"),
		"empty array":             dx10(header(4, 4, 0, 1, 0, "DX10"), 71, 3, 0, 0, 0),
		"invalid dimension":       dx10(header(4, 4, 0, 1, 0, "DX10"), 71, 1, 0, 1, 0),
	}
	badMagic := bytes.Clone(legacy)
	badMagic[0] = 'X'
	cases["bad magic"] = badMagic
	badSize := bytes.Clone(legacy)
	le.PutUint32(badSize[76:], 31)
	cases["pixel format size"] = badSize
	for name, b := range cases {
		t.Run(name, func(t *testing.T) {
			if m, err := (dds.Adapter{}).Read(t.Context(), bytes.NewReader(b)); err == nil || m != nil {
				t.Fatalf("accepted malformed DDS: %+v, %v", m, err)
			}
		})
	}
}

func TestDDSCanceledRead(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := (dds.Adapter{}).Read(ctx, bytes.NewReader(nil)); !errors.Is(err, context.Canceled) {
		t.Fatalf("read returned %v, want cancellation", err)
	}
}

type lastErrorReader struct {
	reader *bytes.Reader
	err    error
}

func (r lastErrorReader) Read(dst []byte) (int, error) {
	n, err := r.reader.Read(dst)
	if r.reader.Len() == 0 {
		return n, r.err
	}
	return n, err
}

func TestDDSKeepsTransportErrorWithLastHeaderByte(t *testing.T) {
	cause := errors.New("transport failed with its last header bytes")
	for _, b := range [][]byte{
		header(4, 4, 0, 1, 0, "DXT1"),
		dx10(header(4, 4, 0, 1, 0, "DX10"), 71, 3, 0, 1, 0),
	} {
		m, err := (dds.Adapter{}).Read(t.Context(), lastErrorReader{bytes.NewReader(b), cause})
		if !errors.Is(err, cause) || m != nil {
			t.Fatalf("read returned %+v, %v, want the transport failure", m, err)
		}
	}
}

func FuzzRead(f *testing.F) {
	f.Add(header(4, 4, 0, 1, 0, "DXT1"))
	f.Add(dx10(header(16, 16, 0, 3, 0, "DX10"), 99, 3, 4, 2, 0))
	f.Add([]byte("DDS "))
	f.Fuzz(func(t *testing.T, data []byte) {
		m, err := (dds.Adapter{}).Read(t.Context(), bytes.NewReader(data))
		if err == nil && (m.Texture == nil || m.Width <= 0 || m.Height <= 0 ||
			len(m.Texture.MipmapLevels) != int(m.Texture.MipmapCount)) {
			t.Fatalf("invalid successful inspection: %+v", m)
		}
	})
}

func TestBC6HMetadata(t *testing.T) {
	for _, id := range []uint32{95, 96} {
		b := dx10(header(64, 64, 0, 1, 0, "DX10"), id, 3, 0, 1, 0)
		m, err := (dds.Adapter{}).Read(t.Context(), bytes.NewReader(b))
		if err != nil || m.HDR == nil || m.HDR.SampleType != metadata.SampleHalfFloat || m.HDR.IsHDR == nil || !*m.HDR.IsHDR {
			t.Fatal(m, err)
		}
	}
}
