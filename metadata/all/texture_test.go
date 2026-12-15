package all_test

import (
	"bytes"
	"encoding/binary"
	"os"
	"testing"
	"testing/iotest"

	"github.com/rabenauge/picsetgo/internal/basiscodec"
	"github.com/rabenauge/picsetgo/metadata/all"
)

func TestTextureInspection(t *testing.T) {
	r, err := all.NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	le, be := binary.LittleEndian, binary.BigEndian
	header := func(n int, magic string) []byte { b := make([]byte, n); copy(b, magic); return b }
	check := func(key string, b []byte, w, h int, want string) {
		t.Helper()
		t.Run(key, func(t *testing.T) {
			c, err := r.Capabilities(key)
			if err != nil || !c.CanRead || c.CanWrite || c.CanRewriteLosslessly {
				t.Fatal(key, c, err)
			}
			if got, err := all.Detect(t.Context(), bytes.NewReader(b), int64(len(b))); err != nil || got != key {
				t.Fatalf("detection %s: %v", got, err)
			}
			for _, src := range []bool{false, true} {
				reader := iotest.OneByteReader(bytes.NewReader(b))
				if src {
					reader = bytes.NewReader(b)
				}
				m, err := r.Read(t.Context(), key, reader)
				if err != nil || m.Width != w || m.Height != h || m.Texture == nil || m.Format != key {
					t.Fatalf("%+v %v", m, err)
				}
				checkDetails(t, m, `{"texture":`+want+`}`)
			}
			if _, err := r.Read(t.Context(), key, bytes.NewReader(b[:10])); err == nil {
				t.Error("short header accepted")
			}
		})
	}
	check("astc", []byte{0x13, 0xab, 0xa1, 0x5c, 4, 4, 4, 8, 0, 0, 6, 0, 0, 5, 0, 0}, 8, 6, `{"type":"3D","depth":5,"gpuCompression":"ASTC","bitsPerBlock":128,"bitsPerPixel":2}`)
	check("pkm", []byte("PKM 20\x00\x0a\x00\x08\x00\x04\x00\x05\x00\x04"), 5, 4, `{"sRGB":true,"textureFormat":"ETC2_RGBA","bitsPerPixel":8}`)
	b := header(52, "PVR\x03")
	for i, v := range []uint32{0, 2, 0, 1, 0, 16, 16, 1, 2, 6, 3} {
		le.PutUint32(b[4+i*4:], v)
	}
	check("pvr", b, 16, 16, `{"type":"cubemap","arraySize":2,"faceCount":6,"gpuCompression":"PVRTC1","mipmapCount":3,"sRGB":true,"bitsPerPixel":4}`)
	b = header(80, "VTF\x00\x07\x00\x00\x00\x05")
	b[12], b[16], b[18], b[21], b[24], b[52], b[56] = 80, 16, 8, 0x40, 2, 15, 2
	check("vtf", b, 16, 8, `{"textureCount":2,"faceCount":6,"textureFormat":"DXT5","gpuCompression":"BC3"}`)
	b = header(148, "BLP2\x01\x00\x00\x00\x02\x00\x00\x00\x08\x00\x00\x00\x04")
	b[20], b[84] = 148, 16
	check("blp", b, 8, 4, `{"textureFormat":"DXT1","gpuCompression":"BC1","bitsPerPixel":4}`)
	b = header(100, "sB\x13\x00\x4d\x00")
	b[8], b[14], b[17], b[20], b[21], b[65], b[82], b[84] = 23, 1, 1, 1, 16, 77, 8, 4
	le.PutUint16(b[6:], basiscodec.Checksum(b[8:77]))
	check("basis", b, 8, 4, `{"textureFormat":"UASTC","sRGB":true,"bitsPerBlock":128}`)
	b = header(64, "TIM2\x04\x00\x02")
	b[16], b[28], b[33], b[35], b[36], b[38] = 80, 48, 1, 3, 4, 2
	check("tim2", b, 4, 2, `{"textureCount":2,"platform":"PlayStation 2","bitsPerPixel":32}`)
	b = header(64, "\x10\x00\x00\x00\x08")
	b[8], b[16], b[18], b[52], b[56], b[58], b[60], b[62] = 44, 16, 1, 20, 11, 12, 2, 2
	check("tim", b, 8, 2, `{"paletteCount":1,"paletteEntries":16,"vramPosition":{"x":11,"y":12},"bitsPerPixel":4}`)
	b = header(112, "MIG.00.1")
	for i := 16; i <= 48; i += 16 {
		b[i], b[i+4], b[i+8], b[i+12] = byte(1+i/16), byte(len(b)-i), 16, 16
	}
	b[64], b[68], b[72], b[74], b[76], b[106], b[110] = 48, 8, 8, 8, 4, 1, 1
	check("gim", b, 8, 8, `{"textureFormat":"DXT1","gpuCompression":"BC1","bitsPerPixel":4}`)
	b = header(64, "\x0e\x00\x00\x08\x00\x08\x01\x02")
	b[20], b[21], b[24], b[31] = 5, 1, 1, 32
	check("bti", b, 8, 8, `{"textureFormat":"CMPR","wrapMode":{"s":"Repeat","t":"Mirror"},"filterMode":{"min":"LinearMipmapLinear","mag":"Linear"}}`)
	b = header(64, "TEX0")
	b[7], b[11], b[19], b[29], b[31], b[35], b[39] = 96, 3, 64, 4, 4, 6, 1
	check("tex0", b, 4, 4, `{"textureFormat":"RGBA8","bitsPerPixel":32}`)
	b = header(68, "\x00\x20\xaf\x30")
	b[7], b[11], b[15], b[19] = 1, 12, 32, 20
	be.PutUint16(b[20:], 16)
	b[27], b[31], b[33], b[35], b[39], b[43], b[66] = 2, 128, 4, 8, 8, 96, 1
	check("tpl", b, 8, 4, `{"textureFormat":"C4","paletteFormat":"RGB5A3","mipmapLevels":[{"width":8,"height":4},{"width":4,"height":2}]}`)
	check("gvr", []byte("GCIX\x04\x00\x00\x00abcdGVRT\x28\x00\x00\x00\x00\x00\x00\x0e\x00\x08\x00\x08"), 8, 8, `{"textureFormat":"CMPR","bitsPerPixel":4}`)
	check("xvr", []byte("PVRT\x10\x00\x00\x00\x00\x73\x00\x00\x04\x00\x04\x00"), 4, 4, `{"textureFormat":"DXT1","platform":"Xbox"}`)
}

func TestTextureVariantsAndLimits(t *testing.T) {
	r, err := all.NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	le, be := binary.LittleEndian, binary.BigEndian
	b := make([]byte, 52)
	for i, v := range map[int]uint32{0: 52, 4: 4, 8: 8, 12: 1, 16: 0x120, 24: 4, 44: 0x21525650, 48: 1} {
		be.PutUint32(b[i:], v)
	}
	m, err := r.Read(t.Context(), "pvr", bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	if key, err := all.Detect(t.Context(), bytes.NewReader(b), 52); err != nil || key != "pvr" {
		t.Fatal(key, err)
	}
	checkDetails(t, m, `{"texture":{"byteOrder":"big","gpuCompression":"BC1","mipmapCount":2}}`)
	be.PutUint32(b[12:], 0xffffffff)
	if _, err = r.Read(t.Context(), "pvr", bytes.NewReader(b)); err == nil {
		t.Fatal("overflowing mipmap count accepted")
	}
	b = make([]byte, 52)
	copy(b, "PVR\x03")
	for i, v := range map[int]uint32{8: 0xffff, 24: 4, 28: 8, 32: 1, 36: 1, 40: 1, 44: 1, 48: 17} {
		le.PutUint32(b[i:], v)
	}
	b = append(b, []byte("PVR\x03\x09\x00\x00\x00\x05\x00\x00\x00note\x00")...)
	m, err = r.Read(t.Context(), "pvr", bytes.NewReader(b))
	if err != nil || m.Width != 8 || len(m.Warnings) == 0 || m.Texture.TextureFormat != "0xffff" || m.Texture.GPUCompression != "" || len(m.Native) != 1 || !bytes.Equal(m.Native[0].Data, []byte("note\x00")) {
		t.Fatal(m, err)
	}
	checkDetails(t, m, `{"texture":{"keyValueMetadata":{"03525650:9":["note"]}}}`)
	le.PutUint32(b[60:], 0xffffffff)
	if _, err = r.Read(t.Context(), "pvr", bytes.NewReader(b)); err == nil {
		t.Fatal("bad PVR metadata extent accepted")
	}
	for key, data := range map[string][]byte{
		"astc": {0x13, 0xab, 0xa1, 0x5c, 6, 1, 1, 16, 0, 0, 8, 0, 0, 1, 0, 0},
		"pkm":  []byte("PKM 20\x00\x0a\x00\x04\x00\x04\x00\x05\x00\x04"),
		"tpl":  []byte("\x00\x20\xaf\x30\x00\x00\x00\x01\xff\xff\xff\xff"),
		"gim":  append([]byte("MIG.00.1"), make([]byte, 64)...),
		"bti":  make([]byte, 64),
	} {
		if _, err := r.Read(t.Context(), key, bytes.NewBuffer(data)); err == nil {
			t.Errorf("%s accepted a corrupt header", key)
		}
	}
}

func TestBasisReferenceHeaders(t *testing.T) {
	r, err := all.NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"etc1s", "uastc"} {
		path := "../../formats/basis/testdata/" + name + ".basis"
		m, err := r.ReadFile(t.Context(), "", path)
		if err != nil || m.Width != 13 || m.Height != 9 || len(m.Texture.MipmapLevels) != 4 || m.Texture.MipmapLevels[3].Width != 1 {
			t.Fatal(m, err)
		}
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		b[21] ^= 16
		if _, err := r.Read(t.Context(), "basis", bytes.NewReader(b)); err == nil {
			t.Fatal("accepted a corrupted Basis header")
		}
	}
}
