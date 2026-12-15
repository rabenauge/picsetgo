package metadata

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// Detector identifies a registry key from an input of known size without
// moving the stream position. The selected reader or writer validates the file.
type Detector func(context.Context, io.ReaderAt, int64) (string, error)

// NewRegistry creates an empty registry with optional file format detection.
// Register the desired adapters before use. A nil detector requires explicit keys.
func NewRegistry(detect Detector) *Registry { return &Registry{detect: detect} }

func (r *Registry) openFile(ctx context.Context, format, path string) (*os.File, string, error) {
	if err := ctx.Err(); err != nil {
		return nil, "", err
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, "", err
	}
	info, err := f.Stat()
	if err == nil && !info.Mode().IsRegular() {
		err = fmt.Errorf("metadata: %q is not a regular file", path)
	}
	if err == nil && format == "" {
		if r.detect == nil {
			err = fmt.Errorf("%w: no file format detector", ErrUnsupported)
		} else {
			format, err = r.detect(ctx, f, info.Size())
		}
	}
	if err != nil {
		f.Close()
		return nil, "", err
	}
	return f, format, nil
}

// ReadFile reads a regular file. An empty format requests automatic detection.
func (r *Registry) ReadFile(ctx context.Context, format, path string) (*Metadata, error) {
	f, format, err := r.openFile(ctx, format, path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return r.Read(ctx, format, f)
}

// UpdateFile replaces path after a successful lossless rewrite.
// An empty format requests automatic detection. See RewriteFile for file semantics.
func (r *Registry) UpdateFile(ctx context.Context, format, path string, p Patch) error {
	return r.RewriteFile(ctx, format, path, path, p)
}

// RemoveFile removes the selected global fields. Removing references does
// not guarantee physical erasure of the original bytes.
func (r *Registry) RemoveFile(ctx context.Context, format, path string, fields ...Field) error {
	p := make(Patch, len(fields))
	for i, f := range fields {
		p[i] = Change{Op: Remove, Field: f}
	}
	return r.UpdateFile(ctx, format, path, p)
}

// RewriteFile writes the source format to dst, staging output in the destination
// directory and committing with os.Rename. An empty format requests detection.
// Existing destinations must be regular files, never symbolic links. Replacement
// preserves permission bits but creates a new file, so hard links, ownership and
// extended attributes do not carry over. New destinations use private permissions.
// Atomic replacement depends on the platform and filesystem.
func (r *Registry) RewriteFile(ctx context.Context, format, src, dst string, p Patch) error {
	return r.rewriteFile(ctx, format, src, dst, func(key string, in io.Reader, out io.Writer) error {
		return r.Update(ctx, key, in, out, p)
	})
}

func (r *Registry) rewriteFile(ctx context.Context, format, src, dst string, write func(string, io.Reader, io.Writer) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	old, err := os.Lstat(dst)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if old != nil && !old.Mode().IsRegular() {
		return fmt.Errorf("metadata: destination %q is not a regular file", dst)
	}
	in, format, err := r.openFile(ctx, format, src)
	if err != nil {
		return err
	}
	dir, _ := filepath.Split(dst)
	if dir == "" {
		dir = "."
	}
	out, err := os.CreateTemp(dir, ".picsetgo-*")
	if err != nil {
		in.Close()
		return err
	}
	name := out.Name()
	defer os.Remove(name)
	err = write(format, in, out)
	if closeErr := in.Close(); err == nil {
		err = closeErr
	}
	if err == nil && old != nil {
		err = out.Chmod(old.Mode().Perm())
	}
	if err == nil {
		err = out.Sync()
	}
	if closeErr := out.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	// Avoid overwriting a destination that was replaced while we were writing.
	current, err := os.Lstat(dst)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if (old == nil) != (current == nil) || old != nil && (!os.SameFile(old, current) || old.Size() != current.Size() || !old.ModTime().Equal(current.ModTime())) {
		return fmt.Errorf("metadata: destination %q changed during rewrite", dst)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return os.Rename(name, dst)
}
