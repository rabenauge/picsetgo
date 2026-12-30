package metadata

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// WalkFiles calls visit in lexical order for regular files under directory.
// Paths passed to visit are relative to directory. Symbolic links are skipped.
// Returning an error from visit stops the walk. An empty pattern matches all
// filenames. Other patterns use filepath.Match on the base name.
func WalkFiles(ctx context.Context, directory, pattern string, recursive bool, visit func(string) error) error {
	if _, err := filepath.Match(pattern, ""); err != nil {
		return err
	}
	info, err := os.Lstat(directory)
	if err != nil {
		return err
	}
	if !info.IsDir() || visit == nil {
		return fmt.Errorf("metadata: expected a directory and visitor")
	}
	return filepath.WalkDir(directory, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if d.IsDir() {
			if path != directory && !recursive {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		if match, _ := filepath.Match(pattern, d.Name()); pattern != "" && !match {
			return nil
		}
		rel, err := filepath.Rel(directory, path)
		if err != nil {
			return err
		}
		return visit(rel)
	})
}
