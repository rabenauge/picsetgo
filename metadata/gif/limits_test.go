package gif

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/rabenauge/picsetgo/metadata"
)

func TestEditedCommentBudgetIncludesOpaqueData(t *testing.T) {
	header := []byte("GIF89a\x01\x00\x01\x00\x00\x00\x00")
	add := metadata.Patch{{Field: metadata.Comments, Op: metadata.Add, Values: []string{"x"}}}
	for _, tc := range []struct {
		name   string
		blocks []byte
	}{
		{"count", bytes.Repeat([]byte{0x21, 0xfe, 1, 0xff, 0}, 16<<10)},
		{"bytes", func() []byte {
			b := make([]byte, 0, (16<<20)+(16<<20)/255+4)
			b = append(b, 0x21, 0xfe)
			block := bytes.Repeat([]byte{255}, 255)
			for left := 16 << 20; left > 0; {
				n := min(255, left)
				b = append(b, byte(n))
				b = append(b, block[:n]...)
				left -= n
			}
			return append(b, 0)
		}()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := append(append(bytes.Clone(header), tc.blocks...), 0x3b)
			var dst bytes.Buffer
			err := (Adapter{}).Rewrite(t.Context(), bytes.NewReader(src), &dst, add)
			if !errors.Is(err, metadata.ErrUnsupported) || dst.Len() != 0 {
				t.Fatal(err, dst.Len())
			}
		})
	}
}

func TestGIFPatchBudget(t *testing.T) {
	a := Adapter{}
	for _, p := range []metadata.Patch{
		{{Field: metadata.Comments, Op: metadata.Set, Values: []string{strings.Repeat("x", (16<<20)+1)}}},
		{{Field: metadata.Comments, Op: metadata.Set, Values: make([]string, (16<<10)+1)}},
	} {
		if err := a.ValidatePatch(p); !errors.Is(err, metadata.ErrInvalidPatch) {
			t.Fatal(err)
		}
	}
}
