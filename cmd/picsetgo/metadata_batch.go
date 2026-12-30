package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/rabenauge/picsetgo/cmd/internal/sidecar"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/all"
	"github.com/rabenauge/picsetgo/metadata/xmp"
)

func (o *metadataOptions) sidecarPatch(ctx context.Context, r *metadata.Registry, path, dst string, stderr io.Writer) (metadata.Patch, error) {
	source := o.importSidecar
	if o.sidecarKind == sidecar.XMP && source == "auto" {
		var err error
		source, err = xmp.Find(path)
		if err != nil {
			return nil, err
		}
	}
	if sameFile(dst, source) {
		return nil, fmt.Errorf("refusing to overwrite metadata source %q", source)
	}
	data, err := readPatchFile(source)
	if err != nil {
		return nil, err
	}
	patch, warnings, err := o.sidecarKind.Import(r, data, metadata.MergeMode(o.xmpMode), func() (*metadata.Metadata, error) {
		return r.ReadFile(ctx, o.format, path)
	})
	for _, warning := range warnings {
		fmt.Fprintln(stderr, "warning:", warning)
	}
	return patch, err
}

func readPatchFile(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, metadata.MaxSidecarBytes+1))
}

func writeSidecar(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	closeErr := f.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		os.Remove(path)
	}
	return err
}

func (o *metadataOptions) process(src, dst string, stdout, stderr io.Writer, bulk *metadata.EditOptions) int {
	ctx := context.Background()
	r, err := all.NewRegistry()
	if err != nil {
		fmt.Fprintln(stderr, "error:", err)
		return 1
	}
	apply := func(opts metadataOptions, path, out string) error {
		if bulk != nil {
			return opts.editFile(ctx, r, path, out, *bulk, stdout, stderr)
		}
		return opts.execute(ctx, r, path, out, stdout, stderr)
	}
	if !o.batch {
		if err := apply(*o, src, dst); err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 1
		}
		return 0
	}
	if dst == "" && !o.json && !o.text {
		fmt.Fprintln(stderr, "error: metadata batch writes require a separate output directory with -o")
		return 2
	}
	err = o.batchFiles(ctx, r, src, dst, stdout, stderr, apply)
	if err != nil {
		fmt.Fprintln(stderr, "error:", err)
		return 1
	}
	return 0
}

func canonicalDir(path string) (string, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	// Resolve existing ancestors before creating an output directory.
	var suffix string
	for {
		resolved, err := filepath.EvalSymlinks(path)
		if err == nil {
			return filepath.Join(resolved, suffix), nil
		}
		if !os.IsNotExist(err) || filepath.Dir(path) == path {
			return "", err
		}
		suffix = filepath.Join(filepath.Base(path), suffix)
		path = filepath.Dir(path)
	}
}

func (o *metadataOptions) batchFiles(ctx context.Context, r *metadata.Registry, src, dst string, stdout, stderr io.Writer, apply func(metadataOptions, string, string) error) error {
	root, err := canonicalDir(src)
	if err != nil {
		return err
	}
	if dst != "" {
		dst, err = canonicalDir(dst)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, dst)
		if err != nil || filepath.IsLocal(rel) {
			return errors.New("batch output must be outside the input directory")
		}
	}
	var fromDir bool
	if o.importSidecar != "" && !(o.sidecarKind == sidecar.XMP && o.importSidecar == "auto") {
		info, err := os.Stat(o.importSidecar)
		if err != nil {
			return err
		}
		fromDir = info.IsDir()
	}
	count, failed := 0, 0
	enc := json.NewEncoder(stdout)
	err = metadata.WalkFiles(ctx, src, o.pattern, o.recursive, func(rel string) error {
		if o.sidecarKind == sidecar.XMP && strings.EqualFold(filepath.Ext(rel), ".xmp") {
			return nil
		}
		count++
		path := filepath.Join(src, rel)
		var fileErr error
		if o.json {
			m, e := r.ReadFile(ctx, o.format, path)
			fileErr = e
			result := struct {
				Path     string             `json:"path"`
				Metadata *metadata.Metadata `json:"metadata,omitempty"`
				Error    string             `json:"error,omitempty"`
			}{Path: rel, Metadata: m}
			if e != nil {
				result.Error = e.Error()
			}
			if err := enc.Encode(result); err != nil {
				return err
			}
		} else if o.text {
			fmt.Fprintf(stdout, "%q\n", rel)
			fileErr = apply(*o, path, "")
		} else {
			opts := *o
			if fromDir {
				opts.importSidecar = filepath.Join(o.importSidecar, rel+"."+string(o.sidecarKind))
			}
			out := filepath.Join(dst, rel)
			if o.exportSidecar {
				out += "." + string(o.sidecarKind)
			}
			if fileErr = prepareBatchOutput(dst, out); fileErr == nil {
				fileErr = apply(opts, path, out)
			}
		}
		if fileErr != nil {
			failed++
			fmt.Fprintf(stderr, "error: %q: %v\n", rel, fileErr)
		}
		return nil
	})
	if err != nil {
		return err
	}
	if count == 0 {
		return errors.New("no regular files matched")
	}
	fmt.Fprintf(stderr, "%d files processed, %d failed\n", count, failed)
	if failed != 0 {
		return errors.New("incomplete metadata batch")
	}
	return nil
}

// A batch never replaces a prior result or follows a nested output symlink.
func prepareBatchOutput(root, path string) error {
	if err := os.MkdirAll(root, 0700); err != nil {
		return err
	}
	rel, err := filepath.Rel(root, filepath.Dir(path))
	if err != nil || !filepath.IsLocal(rel) {
		return errors.New("invalid batch output path")
	}
	parent := root
	for component := range strings.SplitSeq(rel, string(filepath.Separator)) {
		parent = filepath.Join(parent, component)
		if err := os.Mkdir(parent, 0700); err != nil && !os.IsExist(err) {
			return err
		}
		info, err := os.Lstat(parent)
		if err != nil {
			return err
		}
		if !info.IsDir() {
			return fmt.Errorf("expected directory without symlinks: %s", parent)
		}
	}
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		if err != nil {
			return err
		}
		return fmt.Errorf("output already exists: %s", path)
	}
	return nil
}
