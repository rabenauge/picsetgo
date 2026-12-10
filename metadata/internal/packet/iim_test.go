package packet

import (
	"bytes"
	"encoding/binary"
	"errors"
	"slices"
	"testing"

	"github.com/rabenauge/picsetgo/metadata"
)

func TestIIMContainerLimitsAndUTF8(t *testing.T) {
	// An unrelated extended-length record exceeds JPEG's APP13 capacity.
	private := []byte{0x1c, 2, 220, 0x80, 4}
	private = binary.BigEndian.AppendUint32(private, 70000)
	private = append(private, make([]byte, 70000)...)
	patch := metadata.Patch{{Field: metadata.Title, Op: metadata.Set, Values: []string{"été"}}}
	data, err := RewriteIIM(private, patch, 16<<20)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasSuffix(data, private) {
		t.Fatal("extended-length private record changed")
	}
	fields, err := ParseIIM(data, len(data))
	if err != nil || !slices.Equal(fields[metadata.Title], patch[0].Values) {
		t.Fatal(fields, err)
	}
	if _, err := RewriteIIM(private, patch, len(data)-1); !errors.Is(err, metadata.ErrUnsupported) {
		t.Fatal("accepted oversized output", err)
	}
	if _, err := ParseIIM(data, len(data)-1); !errors.Is(err, metadata.ErrUnsupported) {
		t.Fatal("read oversized packet", err)
	}
	if _, err := RewriteIIM(data, nil, len(data)-1); !errors.Is(err, metadata.ErrUnsupported) {
		t.Fatal("accepted oversized input for no-op", err)
	}
}

func TestIIMDatasetBudget(t *testing.T) {
	const limit = 16 << 20
	unknown := []byte{0x1c, 2, 220, 0, 0}
	atLimit := bytes.Repeat(unknown, 16384)
	if _, err := ParseIIM(atLimit, limit); err != nil {
		t.Fatal(err)
	}
	if _, err := ParseIIM(append(atLimit, unknown...), limit); !errors.Is(err, metadata.ErrUnsupported) {
		t.Fatal("accepted excessive dataset count", err)
	}
	patch := metadata.Patch{{Field: metadata.Keywords, Op: metadata.Set, Values: []string{"one"}}}
	if _, err := RewriteIIM(atLimit, patch, limit); !errors.Is(err, metadata.ErrUnsupported) {
		t.Fatal("appended past dataset limit", err)
	}
}

func TestIIMUnsupportedEncoding(t *testing.T) {
	legacy := []byte{0x1c, 2, 230, 0, 1, 0xe9}
	patch := metadata.Patch{{Field: metadata.Title, Op: metadata.Set, Values: []string{"é"}}}
	if _, err := RewriteIIM(legacy, patch, 1024); !errors.Is(err, metadata.ErrUnsupported) {
		t.Fatal("relabeled private legacy data", err)
	}
	if !SupportsIIMField(metadata.Title) || SupportsIIMField(metadata.Comments) {
		t.Fatal("unexpected IIM field support")
	}
}
