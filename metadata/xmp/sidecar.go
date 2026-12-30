// Package xmp exchanges normalized global fields through standard XMP
// sidecars. It never writes to the original image automatically.
package xmp

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/packet"
)

// Find locates image.ext.xmp or image.xmp next to an image. Ambiguous
// matches require an explicit choice. Symlinks are not auto-selected.
func Find(image string) (string, error) {
	stem := strings.TrimSuffix(image, filepath.Ext(image))
	var found string
	for _, path := range []string{image + ".xmp", image + ".XMP", stem + ".xmp", stem + ".XMP"} {
		if path == image || path == found {
			continue
		}
		fi, err := os.Lstat(path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		if !fi.Mode().IsRegular() {
			continue
		}
		if found != "" {
			if prev, err := os.Stat(found); err == nil && os.SameFile(prev, fi) {
				continue
			}
			return "", fmt.Errorf("%w: multiple XMP sidecars for %q", metadata.ErrConflict, image)
		}
		found = path
	}
	if found == "" {
		return "", fmt.Errorf("XMP sidecar for %q: %w", image, os.ErrNotExist)
	}
	return found, nil
}

// ReadFile reads a bounded sidecar from disk.
func ReadFile(path string) (*metadata.Metadata, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, metadata.MaxSidecarBytes+1))
	if err != nil {
		return nil, err
	}
	return Parse(b)
}

// Parse reads recognized properties. Unknown namespaces stay in the original
// packet. Complex properties that cannot be normalized are never set to empty.
func Parse(data []byte) (*metadata.Metadata, error) {
	fields, err := packet.ParseXMP(data, metadata.MaxSidecarBytes)
	if err != nil {
		return nil, err
	}
	m := &metadata.Metadata{Format: "xmp", Fields: fields}
	for key, v := range fields {
		def, ok := metadata.LookupField(key)
		if !ok || def.Protected || len(v) == 0 {
			delete(fields, key)
			m.Warnings = append(m.Warnings, fmt.Sprintf("ignored XMP property %s", key))
		}
	}
	return m.WithDetails(), nil
}

// Export builds a new packet with all representable, unprotected global
// fields, including personal data. Unsupported fields are omitted. Values
// incompatible with their XMP representation cause an error.
func Export(m *metadata.Metadata) ([]byte, error) {
	if m == nil {
		return nil, metadata.ErrInvalidPatch
	}
	var patch metadata.Patch
	for k := range packet.XMPFieldOrder() {
		def, ok := metadata.LookupField(k)
		if v := m.Fields[k]; ok && !def.Protected && len(v) > 0 {
			patch = append(patch, metadata.Change{Field: k, Op: metadata.Set, Values: v})
		}
	}
	if len(patch) == 0 {
		return nil, fmt.Errorf("%w: no fields for XMP", metadata.ErrUnsupported)
	}
	return Rewrite(nil, patch)
}

// Rewrite edits supported fields in an existing packet while retaining
// unrelated properties. Pass nil for a new packet.
func Rewrite(data []byte, patch metadata.Patch) ([]byte, error) {
	return packet.RewriteXMP(data, patch, metadata.MaxSidecarBytes)
}

// PlanImport rejects conflicts by default. The destination must support
// every requested change. Missing sidecar properties never remove fields.
func PlanImport(r *metadata.Registry, src, dst *metadata.Metadata, mode metadata.MergeMode) (metadata.EditPlan, error) {
	if src == nil || len(src.Fields) == 0 || r == nil {
		return metadata.EditPlan{}, fmt.Errorf("%w: no XMP fields or registry", metadata.ErrInvalidPatch)
	}
	if mode == "" {
		mode = metadata.MergeError
	}
	return r.PlanMerge(src, dst, mode, metadata.EditOptions{All: true, Strict: true})
}
