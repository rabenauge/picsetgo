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
	if !c.CanRead || !c.CanWrite || !c.CanWriteICC || c.CanSanitize || !c.Fields[metadata.Comments].Read || !c.Fields[metadata.Title].Set {
		t.Fatal("invalid MPO capabilities")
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

func TestEditViews(t *testing.T) {
	for _, o := range []binary.ByteOrder{binary.LittleEndian, binary.BigEndian} {
		data := testfixture.MPO(t, o)
		o.PutUint32(data[60:], 0xa0020002)
		o.PutUint16(data[72:], 2)
		o.PutUint32(data[76:], 0x40020002)
		o.PutUint16(data[88:], 1)
		read := func(b []byte, i int) *metadata.Metadata {
			t.Helper()
			m, err := (mpo.Adapter{Page: i}).Read(t.Context(), bytes.NewReader(b))
			if err != nil {
				t.Fatal(err)
			}
			return m
		}
		for _, i := range []int{1, 0} {
			a := mpo.Adapter{Page: i}
			var r metadata.Registry
			if err := r.Register(a); err != nil {
				t.Fatal(err)
			}
			var out bytes.Buffer
			patch := metadata.Patch{{Field: metadata.Title, Op: metadata.Set, Values: []string{"東京"}}, {Field: metadata.Comments, Op: metadata.Remove}}
			if err := r.Update(t.Context(), "mpo", bytes.NewReader(data), &out, patch); err != nil {
				t.Fatal(err)
			}
			edited := out.Bytes()
			first, second := read(edited, 0), read(edited, 1)
			if first.MPF.Size+1 != second.MPF.Offset || second.MPF.Offset+second.MPF.Size != int64(len(edited)) ||
				!first.MPF.DependentParent || first.MPF.DependentImage1 != 2 || !second.MPF.DependentChild || second.MPF.DependentImage1 != 1 {
				t.Fatalf("MPF dependencies or ranges changed: %+v, %+v", first.MPF, second.MPF)
			}
			for page, m := range []*metadata.Metadata{first, second} {
				before := read(data, page)
				if page == i {
					if len(m.Fields[metadata.Title]) != 1 || m.Fields[metadata.Title][0] != "東京" || len(m.Fields[metadata.Comments]) != 0 {
						t.Fatal(m.Fields)
					}
				} else if len(m.Fields[metadata.Title]) != 0 || m.Fields[metadata.Comments][0] != before.Fields[metadata.Comments][0] {
					t.Fatal("unselected fields changed")
				}
				original := data[before.MPF.Offset : before.MPF.Offset+before.MPF.Size]
				next := edited[m.MPF.Offset : m.MPF.Offset+m.MPF.Size]
				scan := bytes.Index(original, []byte{0xff, 0xda})
				if !bytes.HasSuffix(next, original[scan:]) {
					t.Fatal("scan changed")
				}
				if i == 0 && page == 1 && !bytes.Equal(original, next) {
					t.Fatal("secondary image changed")
				}
				if i == 1 && page == 0 && (!bytes.Equal(original[:80], next[:80]) || !bytes.Equal(original[84:], next[84:])) {
					t.Fatal("unexpected primary edits")
				}
			}
		}
	}
}

func TestRefuseDamagedViews(t *testing.T) {
	for _, at := range []int{64, 72, 80, 84, 88, -1} {
		data := testfixture.MPO(t, binary.BigEndian)
		if at < 0 {
			data[len(data)-1] = 0
		} else {
			binary.BigEndian.PutUint16(data[at:], 0xffff)
		}
		var out bytes.Buffer
		if err := (mpo.Adapter{}).Rewrite(t.Context(), bytes.NewReader(data), &out, metadata.Patch{{Field: metadata.Comments, Op: metadata.Remove}}); err == nil || out.Len() != 0 {
			t.Fatalf("offset %d: error %v and %d bytes", at, err, out.Len())
		}
	}
}

func TestViewICC(t *testing.T) {
	data := testfixture.MPO(t, binary.BigEndian)
	icc := make([]byte, 132)
	binary.BigEndian.PutUint32(icc, 132)
	icc[8] = 4
	copy(icc[12:], "mntrGRAYXYZ ")
	copy(icc[36:], "acsp")
	a := mpo.Adapter{Page: 1}
	var out, restored bytes.Buffer
	if err := a.RewriteICC(t.Context(), bytes.NewReader(data), &out, icc); err != nil {
		t.Fatal(err)
	}
	m, err := a.Read(t.Context(), bytes.NewReader(out.Bytes()))
	if err != nil || m.Color == nil || !bytes.Equal(m.Color.ICCProfile, icc) {
		t.Fatalf("profile missing, error %v", err)
	}
	if err := a.RewriteICC(t.Context(), &out, &restored, nil); err != nil || !bytes.Equal(restored.Bytes(), data) {
		t.Fatalf("profile round trip: %v", err)
	}
}

// Grow and shrink alternating views with a vendor marker inside the second
// JPEG. Compare the compressed scans directly, independent of pixel decoders.
func TestRepeatedMPOEdits(t *testing.T) {
	for _, order := range []binary.ByteOrder{binary.BigEndian, binary.LittleEndian} {
		data := testfixture.MPO(t, order)
		marker := []byte("\xff\xef\x00\x0avendor\x00\xff")
		start := 10 + int(order.Uint32(data[84:]))
		order.PutUint32(data[80:], order.Uint32(data[80:])+uint32(len(marker)))
		data = append(append(bytes.Clone(data[:start+2]), marker...), data[start+2:]...)
		scan := func(data []byte, page int) []byte {
			t.Helper()
			m, err := (mpo.Adapter{Page: page}).Read(t.Context(), bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			b := data[m.MPF.Offset : m.MPF.Offset+m.MPF.Size]
			i := bytes.LastIndex(b, []byte{0xff, 0xda})
			if i < 0 {
				t.Fatal("missing JPEG scan")
			}
			return bytes.Clone(b[i:])
		}
		scans := [][]byte{scan(data, 0), scan(data, 1)}
		for step := range 8 {
			var out bytes.Buffer
			change := metadata.Change{Op: metadata.Set, Field: metadata.Title, Values: []string{"Küste"}}
			if step%4 >= 2 {
				change.Op, change.Values = metadata.Remove, nil
			}
			if err := (mpo.Adapter{Page: step % 2}).Rewrite(t.Context(), bytes.NewReader(data), &out, metadata.Patch{change}); err != nil {
				t.Fatal(err)
			}
			data = out.Bytes()
			if bytes.Count(data, marker) != 1 {
				t.Fatalf("step %d: changed APP15", step)
			}
			for i, want := range scans {
				if !bytes.Equal(scan(data, i), want) {
					t.Fatalf("step %d page %d: changed JPEG scan", step, i)
				}
			}
		}
	}
}
