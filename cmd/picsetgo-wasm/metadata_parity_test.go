//go:build js && wasm

package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"image"
	"syscall/js"
	"testing"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/cmd/internal/testmeta"
	"github.com/rabenauge/picsetgo/internal/testfixture"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/mpo"
	"github.com/rabenauge/picsetgo/metadata/texture"
)

func TestNativeMetadataParity(t *testing.T) {
	registerFunctions()
	g := js.Global()
	for _, tc := range testmeta.NativeEdits(t, "../../testimgs") {
		t.Run(tc.Format, func(t *testing.T) {
			input := jsBytes(tc.Input)
			response := g.Call("picsetgoNativeMetadata", input, tc.Patch)
			if got := binaryResult(t, response); !bytes.Equal(got, tc.Output) || response.Get("format").String() != tc.Format {
				t.Fatalf("native edit differs from Go (%d vs %d bytes)", len(got), len(tc.Output))
			}
			if tc.Format == "pvr" {
				blocks, err := texture.ReadPVRBlocks(t.Context(), bytes.NewReader(tc.Output))
				if err != nil {
					t.Fatal(err)
				}
				want, err := json.Marshal(blocks)
				result := g.Call("picsetgoNativeMetadata", response.Get("bytes"))
				got := g.Get("JSON").Call("stringify", result.Get("blocks")).String()
				if err != nil || got != string(want) {
					t.Fatalf("PVR blocks %s, want %s: %v", got, want, err)
				}
			}
			bad := g.Call("picsetgoNativeMetadata", input, tc.Invalid)
			if bad.Get("error").IsUndefined() || !bad.Get("bytes").IsUndefined() {
				t.Fatal("accepted invalid patch")
			}
			after := make([]byte, input.Length())
			js.CopyBytesToGo(after, input)
			if !bytes.Equal(after, tc.Input) {
				t.Fatal("modified input")
			}
		})
	}
}

func TestMPOEditParity(t *testing.T) {
	registerFunctions()
	g := js.Global()
	defer g.Call("picsetgoClose")
	b := testfixture.MPO(t, binary.BigEndian)
	if res := g.Call("picsetgoCollection", jsBytes(b)); !res.Get("error").IsUndefined() {
		t.Fatal(res.Get("error"))
	}
	patch := metadata.Patch{{Op: metadata.Set, Field: metadata.Title, Values: []string{"Küste 東京"}}}
	raw, err := json.Marshal(patch)
	if err != nil {
		t.Fatal(err)
	}
	for i := range 2 {
		var want bytes.Buffer
		if err := (mpo.Adapter{Page: i}).Rewrite(t.Context(), bytes.NewReader(b), &want, patch); err != nil {
			t.Fatal(err)
		}
		res := g.Call("picsetgoUpdateEntryMetadata", i, string(raw))
		if !bytes.Equal(binaryResult(t, res), want.Bytes()) {
			t.Fatalf("MPO view %d differs from Go", i)
		}
		if fields := g.Call("picsetgoEntryMetadata", i).Get("metadata").Get("fields"); !fields.Get("title").IsUndefined() {
			t.Fatal("modified the open collection")
		}
	}
}

func TestEmbeddedSelectionParity(t *testing.T) {
	registerFunctions()
	g := js.Global()
	defer g.Call("picsetgoClose")
	data, err := picsetgo.EncodeBytes(&picsetgo.Image{Image: image.NewGray(image.Rect(0, 0, 2, 2))}, "ico", nil)
	if err != nil {
		t.Fatal(err)
	}
	c, err := picsetgo.OpenCollectionBytes(data)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if res := g.Call("picsetgoCollection", jsBytes(data)); !res.Get("error").IsUndefined() {
		t.Fatal(res.Get("error"))
	}
	for _, n := range []int{20, 64, 512} {
		want, err := c.SelectPreview(metadata.PreviewIcon, n, n)
		if err != nil {
			t.Fatal(err)
		}
		res := g.Call("picsetgoFindPreview", "icon", n, n)
		raw := g.Get("JSON").Call("stringify", res.Get("entry")).String()
		var got picsetgo.EntryInfo
		if json.Unmarshal([]byte(raw), &got) != nil || got != want {
			t.Fatalf("preview %d: %s, want %+v", n, raw, want)
		}
	}
	if res := g.Call("picsetgoFindPreview", "thumbnail", 0, 0); res.Get("error").IsUndefined() {
		t.Fatal("substituted an icon for a thumbnail")
	}
}
