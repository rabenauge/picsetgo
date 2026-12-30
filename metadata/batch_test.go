package metadata

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestWalkFiles(t *testing.T) {
	dir := t.TempDir()
	for _, file := range []string{"b.png", "a.png"} {
		if err := os.WriteFile(filepath.Join(dir, file), nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var files []string
	err := WalkFiles(ctx, dir, "*.png", true, func(rel string) error {
		files = append(files, rel)
		cancel()
		return nil
	})
	if !errors.Is(err, context.Canceled) || len(files) != 1 || files[0] != "a.png" {
		t.Fatal(files, err)
	}
}
