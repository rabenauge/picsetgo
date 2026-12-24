package mpo_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"testing"

	"github.com/rabenauge/picsetgo/internal/testfixture"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/mpo"
)

func TestReadMPF(t *testing.T) {
	data := testfixture.MPO(t, binary.LittleEndian)
	a := mpo.Adapter{}
	m, err := a.Read(t.Context(), bytes.NewBuffer(data))
	if err != nil {
		t.Fatal(err)
	}
	if m.MPF == nil || !m.MPF.Representative || m.MPF.Offset != 0 || m.MPF.Type != 0x020002 || m.MPF.Size != int64(binary.LittleEndian.Uint32(data[64:])) || m.Variant != "Disparity" {
		t.Fatalf("primary %+v", m.MPF)
	}
	if m.Native[0].Standard != "MPF" || !bytes.HasPrefix(m.Native[0].Data, []byte("MPF\x00")) {
		t.Fatal("missing raw MPF")
	}
	c := a.Capabilities()
	if !c.CanRead || c.CanWrite || c.CanWriteICC || c.CanSanitize || !c.Fields[metadata.Comments].Read || c.Fields[metadata.Title].Set {
		t.Fatal("MPO must be read only")
	}
	for _, page := range []int{-1, 2} {
		if _, err := (mpo.Adapter{Page: page}).Read(t.Context(), bytes.NewReader(data)); err == nil {
			t.Fatalf("accepted view %d", page)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := a.Read(ctx, bytes.NewReader(data)); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
