package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/metadata"
)

func TestAnimationAndMetadataDiffCLI(t *testing.T) {
	dir := t.TempDir()
	invoke := func(status int, args ...string) string {
		t.Helper()
		var out, diagnostics bytes.Buffer
		if code := run("picsetgo", args, &out, &diagnostics); code != status {
			t.Fatalf("%v: exit %d %s", args, code, diagnostics.String())
		}
		return out.String()
	}
	source := "../../testimgs/gif/disposal-opaque.gif"
	a, b := filepath.Join(dir, "frames.apng"), filepath.Join(dir, "frames.webp")
	for _, path := range []string{a, b} {
		invoke(0, "-strict-pixels", "-animation", "all", "-metadata-policy", "preserve", "-o", path, source)
		c, err := picsetgo.OpenCollection(path)
		if err != nil {
			t.Fatal(err)
		}
		if c.Len() != 4 {
			t.Fatal(c.Len())
		}
		c.Close()
		source = path
	}
	back := filepath.Join(dir, "back.gif")
	invoke(0, "-animation", "all", "-o", back, a)
	if c, err := picsetgo.OpenCollection(back); err != nil {
		t.Fatal(err)
	} else {
		defer c.Close()
		if c.Len() != 4 {
			t.Fatal("APNG to GIF lost frames")
		}
	}
	edited := filepath.Join(dir, "edited.webp")
	invoke(0, "-set-title", "Animation", "-set-metadata", "frame[1].frameDuration=80", "-o", edited, b)
	text := invoke(0, "-metadata-diff", a, edited)
	for _, want := range []string{"ADDED", "title", "Animation", "CHANGED", "frame[1].durationMs", "PRESERVED", "animation.plays"} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %s in %s", want, text)
		}
	}
	var rows []metadata.Difference
	if err := json.Unmarshal([]byte(invoke(0, "-metadata-diff-json", edited, a)), &rows); err != nil {
		t.Fatal(err)
	}
	var lost bool
	for _, d := range rows {
		if d.Path == "title" && d.Status == "lost" {
			lost = true
		}
	}
	if !lost {
		t.Fatal(rows)
	}
	invoke(2, "-metadata-diff", "-o", edited, a, b)
	invoke(2, "-metadata-diff-json", a)
	invoke(1, "-metadata-diff", a, filepath.Join(dir, "missing"))
	still := filepath.Join(dir, "still.webp")
	invoke(0, "-animation", "first", "-o", still, a)
	data, err := os.ReadFile(still)
	if err != nil || bytes.Contains(data, []byte("ANMF")) {
		t.Fatal(err)
	}
}
