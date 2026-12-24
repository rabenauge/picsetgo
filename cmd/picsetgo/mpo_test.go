package main

import (
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/testfixture"
	"github.com/rabenauge/picsetgo/metadata"
)

func TestCLIReadMPO(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pair.jpg")
	if err := os.WriteFile(path, testfixture.MPO(t, binary.BigEndian), 0600); err != nil {
		t.Fatal(err)
	}
	out, log, code := runCLI(t, "-entry", "1", "-metadata-json", path)
	var m picsetgo.EntryMetadata
	if code != 0 || json.Unmarshal([]byte(out), &m) != nil || m.Metadata == nil || m.Format != "mpo" || m.MPF == nil || m.MPF.Type != 0x020002 || m.PageCount != 2 || m.Entry.Index != 1 || len(m.Fields[metadata.Comments]) != 1 || m.Fields[metadata.Comments][0] != "second" {
		t.Fatalf("metadata %s %s", out, log)
	}
}
