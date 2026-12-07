package all_test

import (
	"encoding/binary"
	"testing"

	"github.com/rabenauge/picsetgo"
)

// One 4x4 signed BC6H block from the DDS bcdec reference vectors, wrapped
// in each container. Only the header changes between imports.
func TestSignedBC6HContainerImportsAndHDRExport(t *testing.T) {
	block := []byte{0x83, 0xd0, 0x00, 0xf8, 0xe5, 0xeb, 0x7f, 0xc8, 0x10, 0x32, 0x54, 0x76, 0x98, 0xba, 0xdc, 0xfe}
	le := binary.LittleEndian

	dds := make([]byte, 148)
	copy(dds, "DDS ")
	le.PutUint32(dds[4:], 124)
	le.PutUint32(dds[8:], 0x81007)
	le.PutUint32(dds[12:], 4)
	le.PutUint32(dds[16:], 4)
	le.PutUint32(dds[20:], 16)
	le.PutUint32(dds[76:], 32)
	le.PutUint32(dds[80:], 4)
	copy(dds[84:], "DX10")
	le.PutUint32(dds[108:], 0x1000)
	le.PutUint32(dds[128:], 96) // DXGI_FORMAT_BC6H_SF16
	le.PutUint32(dds[132:], 3)  // TEXTURE2D
	le.PutUint32(dds[140:], 1)  // array size

	ktx := []byte("\xabKTX 11\xbb\r\n\x1a\n")
	for _, v := range []uint32{0x04030201, 0, 1, 0, 0x8e8e, 0x1907, 4, 4, 0, 0, 1, 1, 0, 16} {
		ktx = le.AppendUint32(ktx, v)
	}
	var pvr []byte
	for _, v := range []uint32{0x03525650, 0, 14, 0, 0, 12, 4, 4, 1, 1, 1, 1, 0} {
		pvr = le.AppendUint32(pvr, v)
	}
	vtf := make([]byte, 88)
	copy(vtf, "VTF\x00")
	le.PutUint32(vtf[4:], 7)
	le.PutUint32(vtf[8:], 6)
	le.PutUint32(vtf[12:], uint32(len(vtf)))
	le.PutUint16(vtf[16:], 4)
	le.PutUint16(vtf[18:], 4)
	le.PutUint16(vtf[24:], 1)
	le.PutUint32(vtf[52:], 71) // STRATA_BC6H_SF
	vtf[56] = 1
	le.PutUint32(vtf[57:], 0xffffffff)
	le.PutUint16(vtf[63:], 1)
	le.PutUint32(vtf[68:], 1)
	le.PutUint32(vtf[80:], 0x30)
	le.PutUint32(vtf[84:], uint32(len(vtf)))

	for format, header := range map[string][]byte{"dds": dds, "ktx1": ktx, "pvr": pvr, "vtf": vtf} {
		t.Run(format, func(t *testing.T) {
			img, err := picsetgo.DecodeBySignature(append(header, block...))
			if err != nil {
				t.Fatal(err)
			}
			if img.Format != format {
				t.Fatalf("decoded as %s", img.Format)
			}
			checkBC6HReferenceSamples(t, img)
			data, err := picsetgo.EncodeBytes(img, "openexr", nil)
			if err != nil {
				t.Fatal(err)
			}
			roundTrip, err := picsetgo.Decode(data)
			if err != nil {
				t.Fatal(err)
			}
			checkBC6HReferenceSamples(t, roundTrip)
		})
	}
}

func checkBC6HReferenceSamples(t *testing.T, img *picsetgo.Image) {
	t.Helper()
	hdr, ok := img.Image.(interface {
		RGBAFloat32At(x, y int) (float32, float32, float32, float32)
	})
	if !ok {
		t.Fatalf("%s lost native HDR samples (%T)", img.Format, img.Image)
	}
	for i, want := range [2][4]float32{
		{-265.75, 0x1.74p-18, -1.7724609375, 1},
		{265.75, -0x1.74p-18, 639.5, 1},
	} {
		r, g, b, a := hdr.RGBAFloat32At(i*3, i*3)
		if got := [4]float32{r, g, b, a}; got != want {
			t.Errorf("%s pixel (%d,%d) = %v, want %v", img.Format, i*3, i*3, got, want)
		}
	}
}
