package all_test

import (
	"bytes"
	"slices"
	"testing"

	"github.com/rabenauge/picsetgo"
	_ "github.com/rabenauge/picsetgo/formats/netpbm"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/all"
	"github.com/rabenauge/picsetgo/metadata/decoded"
)

func TestPHMMetadata(t *testing.T) {
	r, err := all.NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	header := []byte("PH\n# Camera\n1 1\n#Lighting\n-1.5\n")
	key, err := all.Detect(t.Context(), bytes.NewReader(header), int64(len(header)))
	if err != nil || key != "netpbm" {
		t.Fatalf("detection %q %v", key, err)
	}
	m, err := r.Read(t.Context(), key, bytes.NewReader(header))
	if err != nil {
		t.Fatal(err)
	}
	img, err := picsetgo.Decode(append(header, 0, 0x3c, 0, 0, 0, 0))
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := decoded.FromImage(img)
	if err != nil {
		t.Fatal(err)
	}
	for _, info := range []*metadata.Metadata{m, snapshot} {
		if info.Width != 1 || info.Height != 1 || info.Variant != "PH" || !slices.Equal(info.Fields[metadata.Comments], []string{"Camera", "Lighting"}) {
			t.Fatalf("metadata %+v", info)
		}
		checkDetails(t, info, `{"technical":{"bitDepth":16,"channelCount":3,"bitsPerPixel":48,"byteOrder":"little","hasAlpha":false,"colorModel":"RGB"},"hdr":{"isHDR":true,"sampleType":"Half Float","scaleFactor":1.5},"color":{"transferFunction":"Linear"}}`)
	}
	if _, err := r.Read(t.Context(), key, bytes.NewBufferString("Ph\n1 1\nNaN\n")); err == nil {
		t.Error("accepted invalid scale")
	}
}

func TestNetPBMHeaderMetadata(t *testing.T) {
	r, err := all.NewRegistry()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		header, variant string
		bits, channels  int
	}{
		{"Ph\n1 1\n1\n", "Ph", 16, 1},
		{"PF\n1 1\n1\n", "PF", 32, 3},
		{"P6\n#RGB\n1 1\n65535\n", "P6", 16, 3},
		{"P7\n#gray\nWIDTH 1\nHEIGHT 1\nDEPTH 2\nMAXVAL 255\nTUPLTYPE GRAYSCALE_ALPHA\nENDHDR\n", "P7", 8, 2},
	} {
		m, err := r.Read(t.Context(), "netpbm", bytes.NewBufferString(tc.header))
		if err != nil || m.Variant != tc.variant || m.Technical.BitDepth != tc.bits || m.Technical.ChannelCount != tc.channels {
			t.Fatalf("%s metadata %v, %v", tc.variant, m, err)
		}
	}
}
