package all_test

import (
	"encoding/binary"
	"testing"

	"github.com/rabenauge/picsetgo"
)

func TestGNFDescriptorsAndSelectedMetadata(t *testing.T) {
	// Match the published 256×256, nine-level BC7 descriptor geometry in
	// https://docs.rs/sony-gnf/latest/src/sony_gnf/model.rs.html
	// The second texture contains the signed BC6H reference block.
	b := make([]byte, 256+0x16800+1024)
	copy(b, "GNF \xf8\x00\x00\x00\x02\x02\x08")
	binary.LittleEndian.PutUint32(b[12:], uint32(len(b)))
	for i, v := range []uint32{
		0, 0x02900008, 0x703fc0ff, 0x96d80fac, 0x001fe000, 0, 0, 0x16800,
		0x16800, 0x06800008, 0x7000c003, 0x94d003ac, 31 << 13, 0, 0, 1024,
	} {
		binary.LittleEndian.PutUint32(b[16+4*i:], v)
	}
	copy(b[256+0x16800:], []byte{0x83, 0xd0, 0x00, 0xf8, 0xe5, 0xeb, 0x7f, 0xc8, 0x10, 0x32, 0x54, 0x76, 0x98, 0xba, 0xdc, 0xfe})
	c, err := picsetgo.OpenCollectionBytes(b)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if c.Len() != 10 {
		t.Fatal(c.Len())
	}
	tail, err := c.Decode(8)
	if err != nil || tail.Bounds().Dx() != 1 || tail.Meta["pixelFormat"] != "BC7_UNORM" {
		t.Fatal(tail, err)
	}
	img, err := c.Decode(9)
	if err != nil {
		t.Fatal(err)
	}
	checkBC6HReferenceSamples(t, img)
	m, err := c.Metadata(9)
	if err != nil {
		t.Fatal(err)
	}
	if x := m.Texture; x == nil || x.TextureCount != 2 || x.TextureFormat != "BC6H_SF16" || x.NativeFlags["textureIndex"] != 1 || x.Swizzle != "rgb1" || x.BlockWidth != 4 {
		t.Fatalf("metadata %+v", x)
	}
}
