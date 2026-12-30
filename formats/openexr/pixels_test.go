package openexr

import (
	"bytes"
	"testing"

	"github.com/mrjoshuak/go-openexr/compression"
)

func TestChunkBufferReuse(t *testing.T) {
	for _, kind := range []compressionType{compressionZIP, compressionZIPS, compressionRLE} {
		h := &header{channels: channelList{{Type: pixelHalf}}, compression: kind}
		var b chunkBuffers
		var first *byte
		for _, width := range []int{257, 137, 231} {
			raw := bytes.Repeat([]byte{byte(width), byte(width + 9)}, width)
			predicted := bytes.Repeat([]byte{128}, len(raw))
			predicted[0], predicted[width] = raw[0], 137
			packed := compression.RLECompress(predicted)
			if kind != compressionRLE {
				var err error
				packed, err = compression.ZIPCompress(predicted)
				if err != nil {
					t.Fatal(err)
				}
			}
			got, _, err := b.unpackChunk(packed, h, width, 1, 0, 0)
			if err != nil || !bytes.Equal(got, raw) {
				t.Fatalf("codec %v width %d: %v", kind, width, err)
			}
			if first != nil && &got[0] != first {
				t.Fatal("did not reuse chunk storage")
			}
			first = &got[0]
			if _, _, err := b.unpackChunk(packed[:len(packed)-1], h, width, 1, 0, 0); err == nil {
				t.Fatal("accepted truncated data")
			}
		}
	}
}
