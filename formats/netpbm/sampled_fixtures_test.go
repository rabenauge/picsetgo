package netpbm

import (
	"bytes"
	"context"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// These hand-authored native files cover every supported magic/tuple. They are
// independent of the encoder and intentionally retain exact 16-bit sample values.
func TestSampledNativeFixtures(t *testing.T) {
	for _, c := range []struct {
		name     string
		unsigned []uint16
		floats   []float32
		preview  []byte
	}{
		{"plain.pbm", []uint16{0, 1}, nil, []byte{255, 255, 255, 255, 0, 0, 0, 255}},
		{"raw.pbm", []uint16{0, 1}, nil, []byte{255, 255, 255, 255, 0, 0, 0, 255}},
		{"plain16.pgm", []uint16{0, 4660, 65535}, nil, nil},
		{"raw16.pgm", []uint16{0, 4660, 65535}, nil, nil},
		{"plain.ppm", []uint16{255, 0, 0, 0, 255, 255}, nil, []byte{255, 0, 0, 255, 0, 255, 255, 255}},
		{"raw.ppm", []uint16{255, 0, 0, 0, 255, 255}, nil, []byte{255, 0, 0, 255, 0, 255, 255, 255}},
		{"blackandwhite.pam", []uint16{0, 1}, nil, []byte{0, 0, 0, 255, 255, 255, 255, 255}},
		{"blackandwhite_alpha.pam", []uint16{0, 1, 1, 0}, nil, []byte{0, 0, 0, 255, 255, 255, 255, 0}},
		{"grayscale.pam", []uint16{0, 65535}, nil, []byte{0, 0, 0, 255, 255, 255, 255, 255}},
		{"grayscale_alpha.pam", []uint16{0, 65535, 65535, 0}, nil, []byte{0, 0, 0, 255, 255, 255, 255, 0}},
		{"rgb.pam", []uint16{65535, 0, 0, 0, 65535, 65535}, nil, []byte{255, 0, 0, 255, 0, 255, 255, 255}},
		{"rgb_alpha.pam", []uint16{65535, 0, 0, 65535, 0, 65535, 65535, 0}, nil, []byte{255, 0, 0, 255, 0, 255, 255, 0}},
		{"gray-le.pfm", nil, []float32{1, 0}, []byte{255, 255, 255, 255, 0, 0, 0, 255}},
		{"rgb-be.pfm", nil, []float32{1, 0, 0, 0, 1, 0}, []byte{255, 0, 0, 255, 0, 255, 0, 255}},
	} {
		t.Run(c.name, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join("../../testimgs/netpbm", c.name))
			if err != nil {
				t.Fatal(err)
			}
			options := PreviewOptions{ToneMapping: "clip"}
			source, err := DecodeSamplesContext(context.Background(), data, options)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(source.Unsigned, c.unsigned) || !slices.Equal(source.Floats, c.floats) {
				t.Fatalf("wrong native samples: %v %v", source.Unsigned, source.Floats)
			}
			if c.preview != nil && !bytes.Equal(source.Preview.Pix, c.preview) {
				t.Fatalf("preview %v want %v", source.Preview.Pix, c.preview)
			}
			var encoded bytes.Buffer
			if err := EncodeSamplesContext(context.Background(), &encoded, source, SampleEncodeOptions{}); err != nil {
				t.Fatal(err)
			}
			size, err := SampleEncodedSizeContext(context.Background(), source, SampleEncodeOptions{})
			if err != nil || size != int64(encoded.Len()) {
				t.Fatalf("size %d, encoded %d, error %v", size, encoded.Len(), err)
			}
			reopened, err := DecodeSamplesContext(context.Background(), encoded.Bytes(), options)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(reopened.Unsigned, c.unsigned) {
				t.Fatal("integer precision lost on export")
			}
			for i, v := range c.floats {
				if math.Float32bits(v) != math.Float32bits(reopened.Floats[i]) {
					t.Fatal("float bits lost on export")
				}
			}
		})
	}
}
