package ktx_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	codec1 "github.com/rabenauge/picsetgo/formats/ktx1"
	codec2 "github.com/rabenauge/picsetgo/formats/ktx2"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/ktx"
)

const magic1 = "\xabKTX 11\xbb\r\n\x1a\n"
const magic2 = "\xabKTX 20\xbb\r\n\x1a\n"

var le = binary.LittleEndian

type byteOrder interface {
	binary.ByteOrder
	binary.AppendByteOrder
}

func entry(b []byte, order byteOrder, key string, value []byte) []byte {
	n := len(key) + 1 + len(value)
	b = order.AppendUint32(b, uint32(n))
	b = append(b, key...)
	b = append(b, 0)
	b = append(b, value...)
	return append(b, make([]byte, -n&3)...)
}

func v1Header(order byteOrder, width, height, depth, layers, faces, levels uint32, keys []byte) []byte {
	b := []byte(magic1)
	for _, word := range []uint32{0x04030201, 0x1401, 1, 0x1908, 0x8058, 0x1908,
		width, height, depth, layers, faces, levels, uint32(len(keys)),
	} {
		b = order.AppendUint32(b, word)
	}
	return append(b, keys...)
}

func TestCompressedTextureDetails(t *testing.T) {
	b := v1Header(le, 16, 8, 0, 1, 1, 2, nil)
	le.PutUint32(b[16:], 0)
	le.PutUint32(b[24:], 0)
	le.PutUint32(b[28:], 0x93d4)
	m, err := (ktx.Adapter{}).Read(t.Context(), bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	x := m.Texture
	if !x.IsArray || !x.SRGB || x.TextureFormat != "ASTC_6x6" || x.GPUCompression != "ASTC" || x.BitsPerBlock != 128 || x.BitsPerPixelExact != 128.0/36 {
		t.Fatal(x)
	}
	le.PutUint32(b[28:], 0x8b96)
	m, err = (ktx.Adapter{}).Read(t.Context(), bytes.NewReader(b))
	if err != nil || m.Texture.PaletteCount != 1 || m.Texture.PaletteFormat != "RGBA8" || m.Texture.PaletteEntries != 256 || m.Texture.BitsPerPixel != 8 {
		t.Fatal(m, err)
	}
}

func TestKTX1RegistryRoundTrip(t *testing.T) {
	for _, order := range []byteOrder{binary.LittleEndian, binary.BigEndian} {
		t.Run(order.String(), func(t *testing.T) {
			keys := entry(nil, order, "acme.bin", []byte{0xff, 0, 3})
			keys = entry(keys, order, "KTXorientation", []byte("S=r,T=d"))
			keys = entry(keys, order, "acme.title", []byte("Before\x00"))
			src := v1Header(order, 2, 2, 0, 0, 1, 2, keys)
			raster := order.AppendUint32(nil, 16)
			raster = append(raster, []byte{1, 2, 3, 255, 4, 5, 6, 255, 7, 8, 9, 255, 10, 11, 12, 255}...)
			raster = order.AppendUint32(raster, 4)
			raster = append(raster, 50, 60, 70, 255)
			src = append(src, raster...)

			a, err := (ktx.Adapter{}).WithTextKeys("acme.title")
			if err != nil {
				t.Fatal(err)
			}
			reg := &metadata.Registry{}
			if err := reg.Register(a); err != nil {
				t.Fatal(err)
			}
			m, err := reg.Read(t.Context(), "ktx1", bytes.NewReader(src))
			if err == nil && (m.Technical == nil || m.Technical.ColorModel != "RGBA" || m.Technical.BitsPerPixel != 32 || m.Technical.HasAlpha == nil || !*m.Technical.HasAlpha) {
				t.Fatal(m.Technical)
			}
			if err != nil || m.Width != 2 || m.Height != 2 || m.Texture == nil ||
				m.Texture.MipmapCount != 2 || m.Texture.FaceCount != 1 || m.Texture.GLInternalFormat != 0x8058 {
				t.Fatalf("read = %+v, %v", m, err)
			}
			if m.Texture.TextureFormat != "RGBA8" || m.Texture.BitsPerPixel != 32 || !reflect.DeepEqual(m.Texture.KeyValueMetadata["acme.title"], []string{"Before"}) {
				t.Fatal(m.Texture)
			}
			if want := []metadata.TextureLevel{{Width: 2, Height: 2}, {Width: 1, Height: 1}}; !reflect.DeepEqual(m.Texture.MipmapLevels, want) {
				t.Fatalf("mipmap dimensions = %+v", m.Texture.MipmapLevels)
			}
			if s := m.SourcesFor(ktx.Key("acme.title")); len(s) != 1 || s[0].Name != "acme.title" || !s[0].Selected {
				t.Fatal(s)
			}
			if !reflect.DeepEqual(m.Fields[ktx.Key("acme.title")], []string{"Before"}) || !bytes.Equal(m.Native[0].Data, []byte{0xff, 0, 3}) {
				t.Fatalf("fields=%v, native=%v", m.Fields, m.Native)
			}

			var out bytes.Buffer
			p := metadata.Patch{
				{Field: ktx.Key("acme.title"), Op: metadata.Set, Values: []string{"Grüße aus PicSetGo"}},
				{Field: ktx.Orientation, Op: metadata.Set, Values: []string{"S=l,T=u"}},
			}
			if err := reg.Update(t.Context(), "ktx1", bytes.NewReader(src), &out, p); err != nil {
				t.Fatal(err)
			}
			dst := out.Bytes()
			end := 64 + int(order.Uint32(dst[60:]))
			if !bytes.Equal(dst[end:], raster) {
				t.Fatal("mipmap bytes changed")
			}
			if _, err := (codec1.Decoder{}).Decode(dst); err != nil {
				t.Fatalf("decoder rejected result: %v", err)
			}
			m, err = reg.Read(t.Context(), "ktx1", bytes.NewReader(dst))
			if err != nil || !reflect.DeepEqual(m.Fields[ktx.Orientation], []string{"S=l,T=u"}) ||
				!reflect.DeepEqual(m.Fields[ktx.Key("acme.title")], []string{"Grüße aus PicSetGo"}) ||
				!bytes.Equal(m.Native[0].Data, []byte{0xff, 0, 3}) {
				t.Fatalf("rewritten metadata = %+v, %v", m, err)
			}
		})
	}
}

func TestKTX1UnknownCubemapAndBinaryKeys(t *testing.T) {
	b := v1Header(le, 4, 4, 0, 0, 6, 1, nil)
	le.PutUint32(b[16:], 0)
	le.PutUint32(b[24:], 0)
	le.PutUint32(b[28:], 0xdead)
	raster := le.AppendUint32(nil, 5) // Per-face bytes in a non-array cubemap.
	for face := range 6 {
		raster = append(raster, byte(face), 1, 2, 3, 4, 0, 0, 0)
	}
	b = append(b, raster...)
	a := ktx.Adapter{}
	var out bytes.Buffer
	if err := a.RewriteKeys(t.Context(), bytes.NewReader(b), &out, []ktx.KeyChange{
		{Op: metadata.Set, Key: "acme.binary", Value: []byte{0, 0xfa, 2}},
		{Op: metadata.Set, Key: "acme.empty", Value: []byte{}},
	}); err != nil {
		t.Fatal(err)
	}
	dst := out.Bytes()
	if end := 64 + int(le.Uint32(dst[60:])); !bytes.Equal(dst[end:], raster) {
		t.Fatal("cubemap changed")
	}
	m, err := a.Read(t.Context(), bytes.NewReader(dst))
	if err != nil || m.Texture == nil || m.Texture.Type != "cubemap" || m.Texture.GLInternalFormat != 0xdead || len(m.Native) != 2 {
		t.Fatalf("read = %+v, %v", m, err)
	}
	if !bytes.Equal(m.Native[0].Data, []byte{0, 0xfa, 2}) || len(m.Native[1].Data) != 0 {
		t.Fatalf("wrong binary key bytes: %v", m.Native)
	}
	var removed bytes.Buffer
	if err := a.RewriteKeys(t.Context(), bytes.NewReader(dst), &removed, []ktx.KeyChange{
		{Op: metadata.Remove, Key: "acme.binary"}, {Op: metadata.Remove, Key: "acme.empty"},
	}); err != nil || !bytes.Equal(removed.Bytes(), b) {
		t.Fatalf("removing the keys did not restore original: %v", err)
	}
}

func ktx2Range(b []byte, index int) []byte {
	off, n := le.Uint32(b[index:]), le.Uint32(b[index+4:])
	return b[int(off) : int(off)+int(n)]
}

func ktx2Level(b []byte, index int) []byte {
	p := 80 + 24*index
	off, n := le.Uint64(b[p:]), le.Uint64(b[p+8:])
	return b[int(off):int(off+n)]
}

func TestKTX2ReferenceMipsAndSupercompression(t *testing.T) {
	for _, fixture := range []string{"etc1s-rgba.ktx2", "uastc-r.ktx2", "uastc-rgba.ktx2", "uastc-rrrg.ktx2"} {
		t.Run(fixture, func(t *testing.T) {
			src, err := os.ReadFile(filepath.Join("..", "..", "formats", "ktx2", "testdata", fixture))
			if err != nil {
				t.Fatal(err)
			}
			a, err := (ktx.Adapter{Version: ktx.Version2}).WithTextKeys("example.note")
			if err != nil {
				t.Fatal(err)
			}
			var dst bytes.Buffer
			if err := a.Rewrite(t.Context(), bytes.NewReader(src), &dst, metadata.Patch{
				{Field: ktx.Key("example.note"), Op: metadata.Set, Values: []string{"UTF-8 bleibt: ä"}},
			}); err != nil {
				t.Fatal(err)
			}
			out := dst.Bytes()
			if !bytes.Equal(ktx2Range(src, 48), ktx2Range(out, 48)) {
				t.Fatal("DFD changed")
			}
			for i := range int(le.Uint32(src[40:])) {
				if !bytes.Equal(ktx2Level(src, i), ktx2Level(out, i)) {
					t.Fatalf("mip %d changed", i)
				}
			}
			if size := le.Uint64(src[72:]); size != 0 {
				before, after := le.Uint64(src[64:]), le.Uint64(out[64:])
				if before == after || after%8 != 0 || !bytes.Equal(src[before:before+size], out[after:after+size]) {
					t.Fatalf("BasisLZ SGD changed or is misaligned: %d -> %d", before, after)
				}
			}
			if _, err := (codec2.Decoder{}).Decode(out); err != nil {
				t.Fatalf("decoder rejected result: %v", err)
			}
			m, err := a.Read(t.Context(), bytes.NewReader(out))
			want := "UASTC"
			if fixture == "etc1s-rgba.ktx2" {
				want = "ETC1S"
			}
			if err != nil || m.Texture.GPUCompression != want || !reflect.DeepEqual(m.Fields[metadata.Software], []string{"picsetgo"}) ||
				!reflect.DeepEqual(m.Fields[ktx.Key("example.note")], []string{"UTF-8 bleibt: ä"}) {
				t.Fatalf("read = %+v, %v", m, err)
			}
		})
	}
}

func v2RGB8() []byte {
	// Two levels with three-byte texels require 12-byte alignment. A minimal
	// basic DFD is enough to state the block layout under test.
	b := make([]byte, 156)
	copy(b, magic2)
	for off, v := range map[int]uint32{12: 23, 16: 1, 20: 2, 24: 1, 36: 1, 40: 2, 48: 128, 52: 28, 128: 28} {
		le.PutUint32(b[off:], v)
	}
	le.PutUint16(b[136:], 2)
	le.PutUint16(b[138:], 24)
	b[140], b[141], b[142], b[148] = 1, 1, 1, 3
	le.PutUint64(b[80:], 168)
	le.PutUint64(b[88:], 6)
	le.PutUint64(b[96:], 6)
	le.PutUint64(b[104:], 156)
	le.PutUint64(b[112:], 3)
	le.PutUint64(b[120:], 3)
	b = append(b, 8, 9, 10)
	b = append(b, make([]byte, 9)...)
	return append(b, 1, 2, 3, 4, 5, 6)
}

func TestKTX2RealignsRGB8AndRemovesKVD(t *testing.T) {
	a := ktx.Adapter{Version: ktx.Version2}
	b := v2RGB8()
	r := bytes.NewReader(b)
	m, err := a.Read(t.Context(), r)
	if err == nil && (m.Technical == nil || m.Technical.BitsPerPixel != 24) {
		t.Fatal(m.Technical)
	}
	if err != nil || m.Texture == nil || m.Texture.BlockWidth != 1 || m.Texture.BytesPerBlock != 3 || r.Len() != len(b)-156 {
		t.Fatalf("header = %+v, %v, unread bytes=%d", m, err, r.Len())
	}

	var out bytes.Buffer
	if err := a.RewriteKeys(t.Context(), bytes.NewReader(b), &out, []ktx.KeyChange{
		{Op: metadata.Set, Key: "z", Value: []byte{0xff}},
		{Op: metadata.Set, Key: "a", Value: []byte{2}},
	}); err != nil {
		t.Fatal(err)
	}
	updated := out.Bytes()
	if le.Uint64(updated[104:]) != 180 || le.Uint64(updated[80:]) != 192 {
		t.Fatalf("offsets: %d, %d", le.Uint64(updated[104:]), le.Uint64(updated[80:]))
	}
	if !bytes.Equal(ktx2Level(updated, 0), ktx2Level(b, 0)) || !bytes.Equal(ktx2Level(updated, 1), ktx2Level(b, 1)) {
		t.Fatal("levels changed")
	}
	m, err = a.Read(t.Context(), bytes.NewReader(updated))
	if err != nil || len(m.Native) != 3 || m.Native[0].Name != "a" || m.Native[1].Name != "z" {
		t.Fatalf("KVD was not sorted: %+v, %v", m, err)
	}
	var restored bytes.Buffer
	if err := a.RewriteKeys(t.Context(), bytes.NewReader(updated), &restored, []ktx.KeyChange{
		{Op: metadata.Remove, Key: "z"}, {Op: metadata.Remove, Key: "a"},
	}); err != nil || !bytes.Equal(restored.Bytes(), b) {
		t.Fatalf("removal did not restore KTX2: %v", err)
	}
}

func TestInvalidInputAndPatchesWriteNothing(t *testing.T) {
	ctx := t.Context()
	a := ktx.Adapter{Version: ktx.Version2}
	b := v2RGB8()
	badOffset := bytes.Clone(b)
	le.PutUint64(badOffset[80:], 156)
	badPadding := bytes.Clone(b)
	badPadding[160] = 1
	for _, src := range [][]byte{badOffset, badPadding, b[:len(b)-1]} {
		var out bytes.Buffer
		if err := a.Rewrite(ctx, bytes.NewReader(src), &out, nil); err == nil || out.Len() != 0 {
			t.Fatalf("malformed file: error=%v, output=%d", err, out.Len())
		}
	}
	var out bytes.Buffer
	p := metadata.Patch{{Field: ktx.Orientation, Op: metadata.Set, Values: []string{"rdi"}}}
	if err := a.Rewrite(ctx, bytes.NewReader(b), &out, p); !errors.Is(err, metadata.ErrInvalidPatch) || out.Len() != 0 {
		t.Fatalf("invalid orientation: error=%v, output=%d", err, out.Len())
	}
	if err := a.RewriteKeys(ctx, bytes.NewReader(b), io.Discard, []ktx.KeyChange{
		{Op: metadata.Set, Key: "KTXorientation", Value: []byte("bad")},
	}); !errors.Is(err, metadata.ErrInvalidPatch) {
		t.Fatalf("reserved binary key error = %v", err)
	}
}

func TestKTX2WriterDependencyAndNoOp(t *testing.T) {
	a := ktx.Adapter{Version: ktx.Version2}
	b, err := os.ReadFile("../../formats/ktx2/testdata/etc1s-rgb.ktx2")
	if err != nil {
		t.Fatal(err)
	}
	var dst bytes.Buffer
	if err := a.Rewrite(t.Context(), bytes.NewReader(b), &dst, nil); err != nil || !bytes.Equal(b, dst.Bytes()) {
		t.Fatalf("no-op changed the writer or another part of the container: %v", err)
	}
	dst.Reset()
	if err := a.Rewrite(t.Context(), bytes.NewReader(b), &dst, metadata.Patch{
		{Field: metadata.Software, Op: metadata.Remove},
	}); !errors.Is(err, metadata.ErrInvalidPatch) || dst.Len() != 0 {
		t.Fatalf("removed writer despite its dependent key: error=%v, output=%d", err, dst.Len())
	}
}

func TestKTX2VendorSupercompressionRead(t *testing.T) {
	a := ktx.Adapter{Version: ktx.Version2}
	b, err := os.ReadFile("../../formats/ktx2/testdata/etc1s-rgb.ktx2")
	if err != nil {
		t.Fatal(err)
	}
	// Use a vendor scheme identifier with opaque data in the same sections.
	le.PutUint32(b[44:], 0x10000)
	m, err := a.Read(t.Context(), bytes.NewReader(b))
	if err != nil || m.Texture == nil || m.Texture.SupercompressionScheme == nil || *m.Texture.SupercompressionScheme != 0x10000 {
		t.Fatalf("read = %+v, %v", m, err)
	}
	var dst bytes.Buffer
	if err := a.RewriteKeys(t.Context(), bytes.NewReader(b), &dst, []ktx.KeyChange{
		{Key: "example.note", Op: metadata.Set, Value: []byte("value")},
	}); !errors.Is(err, metadata.ErrUnsupported) || dst.Len() != 0 {
		t.Fatalf("rewrote unknown supercompression data: error=%v, output=%d", err, dst.Len())
	}
}

func TestKTX2MetadataOnlyLargeTexture(t *testing.T) {
	b := v2RGB8()[:156]
	le.PutUint32(b[12:], 97) // VK_FORMAT_R16G16B16A16_SFLOAT
	le.PutUint32(b[16:], 2)
	le.PutUint32(b[20:], 8192)
	le.PutUint32(b[24:], 8192)
	b[148] = 8
	const smallestOffset = 160
	const smallestSize = 4096 * 4096 * 8
	const baseSize = 8192 * 8192 * 8
	le.PutUint64(b[80:], smallestOffset+smallestSize)
	le.PutUint64(b[88:], baseSize)
	le.PutUint64(b[96:], baseSize)
	le.PutUint64(b[104:], smallestOffset)
	le.PutUint64(b[112:], smallestSize)
	le.PutUint64(b[120:], smallestSize)
	m, err := (ktx.Adapter{Version: ktx.Version2}).Read(t.Context(), bytes.NewReader(b))
	if err != nil || m.Width != 8192 || m.Height != 8192 {
		t.Fatalf("read required texture data or applied the rewrite limit: %+v, %v", m, err)
	}
	if m.HDR == nil || m.HDR.SampleType != metadata.SampleHalfFloat {
		t.Fatal(m.HDR)
	}
}

func TestKTX2SwizzleMatchesDeclaredChannels(t *testing.T) {
	b := make([]byte, 148)
	copy(b, magic2)
	for off, v := range map[int]uint32{12: 9, 16: 1, 20: 1, 24: 1, 36: 1, 40: 1, 48: 104, 52: 44, 104: 44} {
		le.PutUint32(b[off:], v)
	}
	le.PutUint16(b[112:], 2)
	le.PutUint16(b[114:], 40)
	b[116], b[117], b[118], b[124], b[134] = 1, 1, 1, 1, 7 // RGBSDA with one 8-bit red sample.
	le.PutUint64(b[80:], 148)
	le.PutUint64(b[88:], 1)
	le.PutUint64(b[96:], 1)
	b = append(b, 127)
	a := ktx.Adapter{Version: ktx.Version2}
	var dst bytes.Buffer
	if err := a.Rewrite(t.Context(), bytes.NewReader(b), &dst, metadata.Patch{
		{Field: ktx.Swizzle, Op: metadata.Set, Values: []string{"rgba"}},
	}); !errors.Is(err, metadata.ErrInvalidPatch) || dst.Len() != 0 {
		t.Fatalf("accepted swizzle using absent channels: %v", err)
	}
	if err := a.Rewrite(t.Context(), bytes.NewReader(b), &dst, metadata.Patch{
		{Field: ktx.Swizzle, Op: metadata.Set, Values: []string{"r001"}},
	}); err != nil || !bytes.Equal(ktx2Level(dst.Bytes(), 0), []byte{127}) {
		t.Fatalf("valid swizzle failed or changed the level: %v", err)
	}
	m, err := a.Read(t.Context(), bytes.NewReader(dst.Bytes()))
	if err != nil || m.Texture.Swizzle != "r001" || m.Texture.TextureFormat != "R8_UNORM" || m.Texture.BitsPerPixel != 8 {
		t.Fatal(m, err)
	}
}

func TestExplicitStandardSetAddsTerminator(t *testing.T) {
	b := v1Header(le, 1, 1, 0, 0, 1, 1, entry(nil, le, "KTXorientation", []byte("S=r,T=d")))
	b = append(le.AppendUint32(b, 4), 1, 2, 3, 4)
	a := ktx.Adapter{}
	var dst bytes.Buffer
	if err := a.Rewrite(t.Context(), bytes.NewReader(b), &dst, metadata.Patch{
		{Field: ktx.Orientation, Op: metadata.Set, Values: []string{"S=r,T=d"}},
	}); err != nil {
		t.Fatal(err)
	}
	m, err := a.Read(t.Context(), &dst)
	if err != nil || !bytes.Equal(m.Native[0].Data, []byte("S=r,T=d\x00")) {
		t.Fatalf("orientation was not written as NUL-terminated text: %+v, %v", m, err)
	}
}

func FuzzReadAndRewrite(f *testing.F) {
	v1 := v1Header(le, 1, 1, 0, 0, 1, 1, nil)
	v1 = append(le.AppendUint32(v1, 4), 1, 2, 3, 4)
	f.Add(v1)
	f.Add(v2RGB8())
	f.Add([]byte(magic1))
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, data []byte) {
		a := ktx.Adapter{}
		if bytes.HasPrefix(data, []byte(magic2)) {
			a.Version = ktx.Version2
		}
		ctx := t.Context()
		_, _ = a.Read(ctx, bytes.NewReader(data))
		var dst bytes.Buffer
		value := []byte{0, 0xff, 1}
		if err := a.RewriteKeys(ctx, bytes.NewReader(data), &dst, []ktx.KeyChange{
			{Op: metadata.Set, Key: "example.fuzz", Value: value},
		}); err != nil {
			if dst.Len() != 0 {
				t.Fatal("invalid input produced output")
			}
			return
		}
		m, err := a.Read(ctx, &dst)
		if err != nil {
			t.Fatal(err)
		}
		for _, raw := range m.Native {
			if raw.Name == "example.fuzz" && bytes.Equal(raw.Data, value) {
				return
			}
		}
		t.Fatal("rewritten key is missing or has wrong bytes")
	})
}

func TestPrivacyKeys(t *testing.T) {
	keys := entry(nil, le, "photos.author", []byte("private"))
	keys = entry(keys, le, "KTXorientation", []byte("S=r,T=d"))
	raster := []byte{4, 0, 0, 0, 1, 2, 3, 255}
	src := append(v1Header(le, 1, 1, 0, 0, 1, 1, keys), raster...)
	var out bytes.Buffer
	if err := (ktx.Adapter{}).Sanitize(t.Context(), bytes.NewReader(src), &out, metadata.RemovePersonalData); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(out.Bytes(), []byte("private")) || !bytes.Contains(out.Bytes(), []byte("S=r,T=d")) || !bytes.HasSuffix(out.Bytes(), raster) {
		t.Fatal("KTX privacy")
	}
}
