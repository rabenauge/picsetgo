// Command docgen builds the format index and documented counts from the full registries.
// Run it from the repository root.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/rabenauge/picsetgo/capabilities"
	_ "github.com/rabenauge/picsetgo/formats/all"
	"github.com/rabenauge/picsetgo/metadata/all"
)

func main() {
	check := flag.Bool("check", false, "verify format counts, the index and local documentation links without writing")
	flag.Parse()
	err := generate(".", *check)
	if *check {
		err = errors.Join(err, checkLinks("."))
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

var marker = regexp.MustCompile(`(?m)^<!-- formats: ([a-z0-9 -]+) -->$`)

func generate(root string, check bool) error {
	dir := filepath.Join(root, "docs", "formats")
	routes := map[string]string{}
	err := fs.WalkDir(os.DirFS(dir), ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".md") || path == "README.md" {
			return nil
		}
		b, err := os.ReadFile(filepath.Join(dir, path))
		if err != nil {
			return err
		}
		for _, m := range marker.FindAllSubmatch(b, -1) {
			for _, key := range strings.Fields(string(m[1])) {
				if prev, ok := routes[key]; ok {
					return fmt.Errorf("%s has two guides: %s and %s", key, prev, path)
				}
				routes[key] = path
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	r, err := all.NewRegistry()
	if err != nil {
		return err
	}
	formats := capabilities.Registered(r)
	content, counts, err := table(formats, routes)
	if err != nil {
		return err
	}
	if err := counts.updateMetadata(root, check); err != nil {
		return err
	}
	if err := updateFile(filepath.Join(root, "README.md"), check, counts.updateReadme); err != nil {
		return err
	}
	if err := generatedFile(filepath.Join(root, "docs", "metadata", "matrix.md"), metadataMatrix(formats, routes), check); err != nil {
		return err
	}
	return generatedFile(filepath.Join(dir, "README.md"), content, check)
}

func generatedFile(file, content string, check bool) error {
	if !check {
		return os.WriteFile(file, []byte(content), 0644)
	}
	stored, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	if string(stored) != content {
		return fmt.Errorf("%s is stale. Run make docs", file)
	}
	return nil
}

func updateFile(path string, check bool, render func(string) (string, error)) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	updated, err := render(string(data))
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	if updated == string(data) {
		return nil
	}
	if check {
		return fmt.Errorf("%s counts are stale. Run make docs", path)
	}
	return os.WriteFile(path, []byte(updated), 0644)
}

type formatCounts struct {
	imports, exports                         int
	adapters, rewrites, sanitizers, profiles int
}

func (c formatCounts) updateMetadata(root string, check bool) error {
	err := updateFile(filepath.Join(root, "doc.go"), check, func(doc string) (string, error) {
		pattern := regexp.MustCompile(`The full registry has [0-9]+ format keys\.`)
		if len(pattern.FindAllStringIndex(doc, 2)) != 1 {
			return "", errors.New("expected one metadata registry count")
		}
		return pattern.ReplaceAllString(doc, fmt.Sprintf("The full registry has %d format keys.", c.adapters)), nil
	})
	if err != nil {
		return err
	}
	return updateFile(filepath.Join(root, "docs", "metadata", "README.md"), check, func(doc string) (string, error) {
		summary := fmt.Sprintf("The full registry has **%d** metadata format keys. Of these,\n"+
			"**%d** support edits that preserve encoded pixels, **%d** support privacy\n"+
			"cleanup and **%d** support ICC profile edits.",
			c.adapters, c.rewrites, c.sanitizers, c.profiles)
		return replaceSection(doc, "metadata-counts", summary)
	})
}

func (c formatCounts) badges(importLink, exportLink string) string {
	return fmt.Sprintf("[![Import: %d format keys](https://img.shields.io/badge/import-%d%%20keys-0369A1)](%s)\n", c.imports, c.imports, importLink) +
		fmt.Sprintf("[![Export: %d format keys](https://img.shields.io/badge/export-%d%%20keys-0F766E)](%s)", c.exports, c.exports, exportLink)
}

func (c formatCounts) updateReadme(readme string) (string, error) {
	return replaceSection(readme, "format-counts", c.badges("docs/formats/README.md", "docs/formats/README.md"))
}

func replaceSection(doc, name, content string) (string, error) {
	start, end := "<!-- "+name+" -->", "<!-- /"+name+" -->"
	if strings.Count(doc, start) != 1 || strings.Count(doc, end) != 1 {
		return "", fmt.Errorf("expected one pair of %s markers", name)
	}
	before, rest, _ := strings.Cut(doc, start)
	_, after, ok := strings.Cut(rest, end)
	if !ok {
		return "", fmt.Errorf("%s markers are out of order", name)
	}
	return before + start + "\n" + content + "\n" + end + after, nil
}

func table(formats []capabilities.Format, routes map[string]string) (string, formatCounts, error) {
	var b strings.Builder
	var counts formatCounts
	const header = `<!-- Generated by make docs. Edit the format guides or internal/docgen instead. -->
# Format support

`
	b.WriteString(`[Documentation](../README.md) · [Collections](../collections.md) · [Metadata matrix](../metadata/matrix.md) · [Capabilities API](../capabilities.md)

Choose a key for details, examples and limitations. The table covers the full set of bundled packages.
Run ` + "`picsetgo -format-capabilities all`" + ` to check the codecs and adapters in your own build.

- **Decode** and **Encode** describe the shared [Go](../go.md) and [CLI](../cli.md) registries.
  [Native export APIs](../exports.md) offer additional operations. HEIC decoding needs the optional libheif build.
- **Collection** means the decoder can index individual entries. Other decoders still open as a single image.
- **Read tags** and **Write tags** refer to metadata adapters. Writing means at least one field supports Set.
  Some keys identify only an adapter. Several codecs can share one adapter.
- **Yes** applies to at least one supported variant. **-** means the registry does not advertise the operation.
  Each key counts once per column. For example, [Ultra HDR JPEG](jpeg.md#ultra-hdr) shares the JPEG key. Its gain map is preserved during supported metadata edits.

| Format key | Decode | Encode | Collection | Read tags | Write tags |
| --- | :---: | :---: | :---: | :---: | :---: |
`)
	yes := func(v bool) string {
		if v {
			return "Yes"
		}
		return "-"
	}
	// APNG and XYZE have their own export keys but share input decoders.
	readsAPNG := slices.ContainsFunc(formats, func(f capabilities.Format) bool {
		return f.Format == "png" && f.CanDecode && f.Decoder != nil && slices.Contains(f.Decoder.Extensions, ".apng")
	})
	readsXYZE := slices.ContainsFunc(formats, func(f capabilities.Format) bool {
		return f.Format == "radiance" && f.CanDecode && f.Decoder != nil && slices.Contains(f.Decoder.Extensions, ".xyze")
	})
	for _, f := range formats {
		path, ok := routes[f.Format]
		if !ok {
			return "", formatCounts{}, fmt.Errorf("no format guide for %q. Add a formats marker under docs/formats", f.Format)
		}
		decode := yes(f.CanDecode)
		collection := yes(f.DecoderCapabilities != nil && f.DecoderCapabilities.SupportsCollection)
		switch {
		case f.Format == "apng" && !f.CanDecode && readsAPNG:
			decode, collection = "Yes (via png)", "Yes (via png)"
			counts.imports++
		case f.Format == "xyze" && !f.CanDecode && readsXYZE:
			decode = "Yes (via radiance)"
			counts.imports++
		case f.Format == "heic" && f.Decoder != nil:
			decode = "Optional"
		case f.CanDecode:
			counts.imports++
		}
		if f.CanEncode {
			counts.exports++
		}
		// Metadata-only keys have their own row. Aliases such as APNG
		// display the same capabilities but share the canonical adapter.
		if m := f.Metadata; m != nil && m.Format == f.Format {
			counts.adapters++
			if m.CanRewriteLosslessly {
				counts.rewrites++
			}
			if m.CanSanitize {
				counts.sanitizers++
			}
			if m.CanWriteICC {
				counts.profiles++
			}
		}
		fmt.Fprintf(&b, "| [%s](%s) | %s | %s | %s | %s | %s |\n", f.Format, path, decode, yes(f.CanEncode), collection, yes(f.Metadata != nil && f.Metadata.CanRead), yes(f.Metadata != nil && f.Metadata.CanWrite))
	}
	if len(routes) != len(formats) {
		return "", formatCounts{}, errors.New("format guides contain an unregistered key")
	}
	b.WriteString("\n[Format specifications and credits](../references.md) · [Updating this table](../development/README.md#documentation)\n")
	badges := counts.badges("../go.md#decode-a-file", "../saving.md")
	return header + badges + "\n\n" + b.String(), counts, nil
}
