package texture_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"testing"

	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/texture"
)

func TestReadFromCurrentPosition(t *testing.T) {
	a := texture.Adapter{Format: "pkm"}
	header := []byte("PKM 10\x00\x00\x00\x08\x00\x04\x00\x05\x00\x03")
	src := bytes.NewReader(append([]byte("prefix"), header...))
	if _, err := src.Seek(6, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	m, err := a.Read(t.Context(), src)
	if err != nil || m.Width != 5 || m.Height != 3 || m.Texture.GPUCompression != "ETC1" {
		t.Fatal(m, err)
	}
	if src.Len() != len(header) {
		t.Fatal("moved seekable input")
	}
	buf := bytes.NewBuffer(append(header, "pixels"...))
	if _, err = a.Read(t.Context(), buf); err != nil || buf.String() != "pixels" {
		t.Fatal(buf, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err = a.Read(ctx, buf); !errors.Is(err, context.Canceled) || buf.String() != "pixels" {
		t.Fatal(buf, err)
	}
}

func TestDreamcastAndXboxPVRT(t *testing.T) {
	src := []byte("GBIX\x04\x00\x00\x00\x00\x00\x00\x00PVRT\x28\x00\x00\x00\x01\x09\x00\x00\x04\x00\x04\x00")
	for _, tc := range []struct {
		layout           byte
		key, name, other string
	}{
		{9, "pvr", "RGB565", "xvr"}, {0x7c, "xvr", "DXT5", "pvr"},
	} {
		src[21] = tc.layout
		a := texture.Adapter{Format: tc.key}
		m, err := a.Read(t.Context(), bytes.NewReader(src))
		if err != nil || m.Texture.TextureFormat != tc.name {
			t.Fatal(m, err)
		}
		if tc.key == "xvr" && (!m.Texture.HasMipmaps || m.Texture.MipmapCount != 0) {
			t.Fatal(m.Texture)
		}
		a.Format = tc.other
		if _, err = a.Read(t.Context(), bytes.NewReader(src)); err == nil {
			t.Fatal("accepted a different platform")
		}
	}
}

func TestSparseBLP(t *testing.T) {
	b := make([]byte, 148)
	copy(b, "BLP2\x01\x00\x00\x00\x02\x08\x07\x01")
	for off, n := range map[int]uint32{12: 16, 16: 8, 20: 1172, 28: 1300, 84: 128, 92: 16} {
		binary.LittleEndian.PutUint32(b[off:], n)
	}
	a := texture.Adapter{Format: "blp"}
	m, err := a.Read(t.Context(), bytes.NewReader(b))
	if err != nil || m.Texture.MipmapCount != 2 || m.Texture.MipmapLevels[1] != (metadata.TextureLevel{Width: 4, Height: 2}) {
		t.Fatal(m, err)
	}
}
