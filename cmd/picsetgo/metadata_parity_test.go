package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"image"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/cmd/internal/testmeta"
	"github.com/rabenauge/picsetgo/internal/testfixture"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/mpo"
	"github.com/rabenauge/picsetgo/metadata/texture"
)

func parityInput(t *testing.T, path string, b []byte) {
	t.Helper()
	if err := os.WriteFile(path, b, 0600); err != nil {
		t.Fatal(err)
	}
}

func assertParityBytes(t *testing.T, path string, want []byte) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("%s differs from Go output (%d vs %d bytes): %v", path, len(got), len(want), err)
	}
}

func TestNativeMetadataParity(t *testing.T) {
	for _, tc := range testmeta.NativeEdits(t, "../../testimgs") {
		t.Run(tc.Format, func(t *testing.T) {
			dir := t.TempDir()
			in, patch, out := filepath.Join(dir, "input"), filepath.Join(dir, "patch.json"), filepath.Join(dir, "output")
			parityInput(t, in, tc.Input)
			parityInput(t, patch, []byte(tc.Patch))
			args := []string{"-native-metadata", patch, "-o", out, in}
			if _, log, code := runCLI(t, args...); code != 0 {
				t.Fatal(log)
			}
			assertParityBytes(t, out, tc.Output)
			if tc.Format == "pvr" {
				blocks, err := texture.ReadPVRBlocks(t.Context(), bytes.NewReader(tc.Output))
				if err != nil {
					t.Fatal(err)
				}
				want, err := json.Marshal(blocks)
				got, log, code := runCLI(t, "-pvr-blocks", out)
				if err != nil || code != 0 || strings.TrimSpace(got) != string(want) {
					t.Fatalf("PVR blocks %s, %s: %v", got, log, err)
				}
			}
			parityInput(t, patch, []byte(tc.Invalid))
			if _, _, code := runCLI(t, args...); code == 0 {
				t.Fatal("accepted invalid patch")
			}
			assertParityBytes(t, in, tc.Input)
			assertParityBytes(t, out, tc.Output)
		})
	}
}

func TestMPOEditParity(t *testing.T) {
	dir := t.TempDir()
	in, out := filepath.Join(dir, "pair.mpo"), filepath.Join(dir, "result.mpo")
	b := testfixture.MPO(t, binary.BigEndian)
	parityInput(t, in, b)
	patch := metadata.Patch{{Op: metadata.Set, Field: metadata.Title, Values: []string{"Küste 東京"}}}
	for i := range 2 {
		var want bytes.Buffer
		if err := (mpo.Adapter{Page: i}).Rewrite(t.Context(), bytes.NewReader(b), &want, patch); err != nil {
			t.Fatal(err)
		}
		if _, log, code := runCLI(t, "-entry", strconv.Itoa(i), "-set-title", patch[0].Values[0], "-o", out, in); code != 0 {
			t.Fatal(log)
		}
		assertParityBytes(t, out, want.Bytes())
		assertParityBytes(t, in, b)
	}
}

func TestEmbeddedSelectionParity(t *testing.T) {
	data, err := picsetgo.EncodeBytes(&picsetgo.Image{Image: image.NewGray(image.Rect(0, 0, 2, 2))}, "ico", nil)
	if err != nil {
		t.Fatal(err)
	}
	in := filepath.Join(t.TempDir(), "icon.ico")
	parityInput(t, in, data)
	c, err := picsetgo.OpenCollectionBytes(data)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	for _, n := range []int{20, 64, 512} {
		want, err := c.SelectPreview(metadata.PreviewIcon, n, n)
		if err != nil {
			t.Fatal(err)
		}
		s := strconv.Itoa(n)
		text, log, code := runCLI(t, "-embedded", "icon:"+s+"x"+s, "-info-json", in)
		var got picsetgo.EntryInfo
		if code != 0 || json.Unmarshal([]byte(text), &got) != nil || got != want {
			t.Fatalf("preview %d: %s %s, want %+v", n, text, log, want)
		}
	}
	if _, _, code := runCLI(t, "-embedded", "thumbnail", "-info-json", in); code == 0 {
		t.Fatal("substituted an icon for a thumbnail")
	}
}
