package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/capabilities"
	"github.com/rabenauge/picsetgo/metadata"
)

func TestTableSeparatesCodecsAndAdapters(t *testing.T) {
	formats := []capabilities.Format{
		{CodecCapabilities: picsetgo.CodecCapabilities{Format: "icons", CanDecode: true, DecoderCapabilities: &picsetgo.DecoderCapabilities{SupportsCollection: true}}},
		{CodecCapabilities: picsetgo.CodecCapabilities{Format: "tags"}, Metadata: &metadata.Capabilities{CanRead: true, CanWrite: true}},
	}
	routes := map[string]string{"icons": "icons.md", "tags": "metadata.md"}
	got, counts, err := table(formats, routes)
	if err != nil {
		t.Fatal(err)
	}
	if counts.imports != 1 || counts.exports != 0 {
		t.Errorf("metadata-only key included in counts: %+v", counts)
	}
	for _, row := range []string{"[icons](icons.md) | Yes | - | Yes | - | -", "[tags](metadata.md) | - | - | - | Yes | Yes"} {
		if !strings.Contains(got, row) {
			t.Fatalf("missing %q in %s", row, got)
		}
	}
	delete(routes, "tags")
	if _, _, err := table(formats, routes); err == nil {
		t.Fatal("missing format guide silently omitted")
	}
}

func TestTableReportsXYZEThroughRadiance(t *testing.T) {
	radiance, ok := capabilities.Lookup("radiance", nil)
	if !ok || !radiance.CanDecode {
		t.Fatal("missing Radiance decoder")
	}
	xyze, ok := capabilities.Lookup("xyze", nil)
	if !ok || !xyze.CanEncode {
		t.Fatal("missing XYZE encoder")
	}
	routes := map[string]string{"radiance": "radiance.md", "xyze": "radiance.md"}
	for _, available := range []bool{true, false} {
		radiance.CanDecode = available
		got, counts, err := table([]capabilities.Format{xyze, radiance}, routes)
		if err != nil {
			t.Fatal(err)
		}
		want := "-"
		imports := 0
		if available {
			want = "Yes (via radiance)"
			imports = 2
		}
		if counts.imports != imports || counts.exports != 2 {
			t.Errorf("Radiance available = %t, unexpected counts: %+v", available, counts)
		}
		if !strings.Contains(got, "[xyze](radiance.md) | "+want+" | Yes |") {
			t.Errorf("Radiance available = %t, expected XYZE decode cell %q", available, want)
		}
	}
}

func TestOptionalHEICDoesNotChangeCounts(t *testing.T) {
	heic, ok := capabilities.Lookup("heic", nil)
	if !ok || heic.Decoder == nil {
		t.Fatal("missing HEIC registration")
	}
	for _, available := range []bool{false, true} {
		heic.CanDecode = available
		_, counts, err := table([]capabilities.Format{heic}, map[string]string{"heic": "heic.md"})
		if err != nil || counts.imports != 0 {
			t.Fatalf("HEIC available = %t, counts = %+v, error = %v", available, counts, err)
		}
	}
}

func TestReadmeCounts(t *testing.T) {
	const before = "# PicSetGo\n\n<!-- format-counts -->\n"
	const after = "\n<!-- /format-counts -->\n\n## Project\n"
	const original = before + "old totals" + after
	counts := formatCounts{imports: 12, exports: 3}
	got, err := counts.updateReadme(original)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(got, before) || !strings.HasSuffix(got, after) ||
		!strings.Contains(got, "import-12%20keys-") || !strings.Contains(got, "export-3%20keys-") ||
		strings.Count(got, "](docs/formats/README.md)") != 2 {
		t.Fatalf("unexpected README: %s", got)
	}
	if updated, err := counts.updateReadme(got); err != nil || updated != got {
		t.Fatalf("regenerating badges changed the README: %s, %v", updated, err)
	}
	for _, invalid := range []string{"", before, after, after + before, original + original} {
		if _, err := counts.updateReadme(invalid); err == nil {
			t.Errorf("accepted missing or duplicate markers in %q", invalid)
		}
	}
}

func TestLinksCheckRelativePathsAndAnchors(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "docs"), 0755); err != nil {
		t.Fatal(err)
	}
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}
	write("README.md", "# Hello\n[details](docs/page.md#go-image-api)\n[web](https://example.org/)\n```\n[example](ignore.md)\n```\n")
	write("docs/page.md", "## Go `image` API\n[home](../README.md#hello)\n")
	if err := checkLinks(root); err != nil {
		t.Fatal(err)
	}
	write("docs/page.md", "## Renamed\n[lost](missing.md)\n[wrong](../README.md#missing)\n")
	err := checkLinks(root)
	for _, detail := range []string{"go-image-api", "missing.md", "#missing"} {
		if err == nil || !strings.Contains(err.Error(), detail) {
			t.Fatalf("missing diagnostic %s in %v", detail, err)
		}
	}
}

func TestDocumentation(t *testing.T) {
	root := filepath.Join("..", "..")
	if err := generate(root, true); err != nil {
		t.Error(err)
	}
	if err := checkLinks(root); err != nil {
		t.Error(err)
	}
}

func TestGuideMustBeReachableFromProjectHome(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "docs"), 0755); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		"README.md": "[Guides](docs/)", "docs/README.md": "# Guides",
		"docs/orphan.md": "[Other](other.md)", "docs/other.md": "[Back](orphan.md)",
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}
	err := checkLinks(root)
	if err == nil || !strings.Contains(err.Error(), "orphan.md") || strings.Contains(err.Error(), "docs/README.md") {
		t.Fatalf("expected only the disconnected guides, got %v", err)
	}
}

func TestMetadataCounts(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"doc.go":                   "// The full registry has 44 format keys. Several variants share a key.\n",
		"PicSetGo-Metadata-API.md": "Die vollständige Version liest Metadaten für **44 Formatschlüssel**. Bei **21** Schlüsseln lassen sich Felder bearbeiten.\n",
	}
	for path, body := range files {
		if err := os.WriteFile(filepath.Join(root, path), []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}
	if err := metadataCounts(root, 48, true); err == nil {
		t.Fatal("stale metadata counts passed verification")
	}
	for path, body := range files {
		if b, err := os.ReadFile(filepath.Join(root, path)); err != nil || string(b) != body {
			t.Fatalf("check modified %s", path)
		}
	}
	if err := metadataCounts(root, 48, false); err != nil {
		t.Fatal(err)
	}
	for path, body := range files {
		if b, err := os.ReadFile(filepath.Join(root, path)); err != nil || string(b) != strings.Replace(body, "44", "48", 1) {
			t.Fatalf("unexpected %s: %s", path, b)
		}
	}
	if err := metadataCounts(root, 48, true); err != nil {
		t.Fatal(err)
	}
}
