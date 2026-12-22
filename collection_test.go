package picsetgo

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"os"
	"testing"
)

type testCollectionDecoder struct{ registryDecoder }

func (testCollectionDecoder) ImageConfig([]byte) (image.Config, error) {
	return image.Config{Width: 3, Height: 2, ColorModel: color.NRGBAModel}, nil
}
func (d testCollectionDecoder) CollectionEntries(data []byte) ([]CollectionEntry, error) {
	if data[0] == 0 {
		return nil, nil
	}
	return []CollectionEntry{{Info: EntryInfo{Kind: EntryPage, Width: 3, Height: 2}, Decode: func(l DecodeLimits) (*Image, error) { return d.Decode(data) }}}, nil
}

func TestCollectionAccess(t *testing.T) {
	isolatedRegistry(t)
	calls := 0
	Register(testCollectionDecoder{registryDecoder{"test", func(b []byte) bool { return len(b) > 0 }, func(b []byte) (*Image, error) {
		calls++
		return &Image{Format: "test", Image: image.NewNRGBA(image.Rect(0, 0, 3, 2))}, nil
	}}})
	caps, _ := LookupCodecCapabilities("test")
	if !caps.DecoderCapabilities.SupportsCollection {
		t.Fatal(caps)
	}
	for i, k := range []EntryKind{EntryImage, EntryPage} {
		c, err := OpenCollectionReader(bytes.NewReader([]byte{byte(i)}))
		if err != nil {
			t.Fatal(err)
		}
		before := calls
		info, err := c.Info(0)
		if err != nil || c.Len() != 1 || info.Kind != k || info.Width != 3 || calls != before {
			t.Fatal(info, err)
		}
		if _, err = c.Decode(-1); !errors.Is(err, ErrEntryIndex) {
			t.Fatal(err)
		}
		if _, err = c.DecodeWithLimits(0, DecodeLimits{MaxPixels: 5}); !errors.Is(err, ErrDecodeLimit) || calls != before {
			t.Fatal(err, calls)
		}
		p, err := c.Preview(0, PreviewOptions{MaxWidth: 2})
		if err != nil || p.Bounds().Dx() != 2 || calls != before+1 {
			t.Fatal(p, err, calls)
		}
		if err = c.Close(); err != nil {
			t.Fatal(err)
		}
		if _, err = c.Info(0); !errors.Is(err, os.ErrClosed) || c.Len() != 0 {
			t.Fatal(err)
		}
	}
}
