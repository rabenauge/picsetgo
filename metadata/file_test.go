package metadata_test

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	"github.com/rabenauge/picsetgo/metadata"
	pngmeta "github.com/rabenauge/picsetgo/metadata/png"
)

func TestFileRoundTrip(t *testing.T) {
	var r metadata.Registry
	if err := r.Register(pngmeta.Adapter{}); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewGray(image.Rect(0, 0, 2, 1))); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "in")
	if err := os.WriteFile(path, buf.Bytes(), 0640); err != nil {
		t.Fatal(err)
	}
	before, _ := os.Stat(path)
	p := metadata.Patch{{Op: metadata.Set, Field: metadata.Title, Values: []string{"Küste"}}, {Op: metadata.Set, Field: metadata.Authors, Values: []string{"Ada"}}}
	if err := r.UpdateFile(t.Context(), "png", path, p); err != nil {
		t.Fatal(err)
	}
	after, err := os.Stat(path)
	if err != nil || before.Mode().Perm() != after.Mode().Perm() {
		t.Fatalf("mode: %v %v", after, err)
	}
	m, err := r.ReadFile(t.Context(), "png", path)
	if err != nil || !slices.Equal(m.Fields[metadata.Title], []string{"Küste"}) {
		t.Fatalf("read: %+v %v", m, err)
	}
	if err := r.RemoveFile(t.Context(), "png", path, metadata.Title); err != nil {
		t.Fatal(err)
	}
	m, err = r.ReadFile(t.Context(), "png", path)
	if err != nil || m.Fields[metadata.Title] != nil || !slices.Equal(m.Fields[metadata.Authors], []string{"Ada"}) {
		t.Fatalf("remove: %+v %v", m, err)
	}
	if _, err := r.ReadFile(t.Context(), "", path); !errors.Is(err, metadata.ErrUnsupported) {
		t.Fatalf("no detector: %v", err)
	}
}

type partialWriter struct {
	fixture
	cancel context.CancelFunc
}

func (a partialWriter) Rewrite(ctx context.Context, src io.Reader, dst io.Writer, p metadata.Patch) error {
	if _, err := io.WriteString(dst, "partial"); err != nil {
		return err
	}
	if a.cancel != nil {
		a.cancel()
		return nil
	}
	return io.ErrUnexpectedEOF
}

func TestFileFailurePreservesDestination(t *testing.T) {
	for _, cancelled := range []bool{false, true} {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		a := partialWriter{}
		want := io.ErrUnexpectedEOF
		if cancelled {
			a.cancel = cancel
			want = context.Canceled
		}
		var r metadata.Registry
		if err := r.Register(a); err != nil {
			t.Fatal(err)
		}
		dir := t.TempDir()
		src, dst := filepath.Join(dir, "src"), filepath.Join(dir, "dst")
		for _, path := range []string{src, dst} {
			if err := os.WriteFile(path, []byte("original"), 0600); err != nil {
				t.Fatal(err)
			}
		}
		err := r.RewriteFile(ctx, "fixture", src, dst, metadata.Patch{{Op: metadata.Remove, Field: metadata.Title}})
		if !errors.Is(err, want) {
			t.Fatalf("expected %v, got %v", want, err)
		}
		for _, path := range []string{src, dst} {
			if b, e := os.ReadFile(path); e != nil || string(b) != "original" {
				t.Fatalf("changed: %q, %v", b, e)
			}
		}
		if files, e := os.ReadDir(dir); e != nil || len(files) != 2 {
			t.Fatalf("leftovers: %v, %v", files, e)
		}
	}
}

func TestFileRefusesSymlinkDestination(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink permissions")
	}
	dir := t.TempDir()
	path, link := filepath.Join(dir, "target"), filepath.Join(dir, "link")
	if err := os.WriteFile(path, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	var r metadata.Registry
	if err := r.Register(fixture{}); err != nil {
		t.Fatal(err)
	}
	if err := r.UpdateFile(t.Context(), "fixture", link, nil); err == nil {
		t.Fatal("symlink replaced")
	}
	if _, err := os.Readlink(link); err != nil {
		t.Fatal(err)
	}
}

func TestSanitizeRefusesUnsafeWrites(t *testing.T) {
	var r metadata.Registry
	if err := r.Register(fixture{}); err != nil {
		t.Fatal(err)
	}
	if err := r.Register(pngmeta.Adapter{}); err != nil {
		t.Fatal(err)
	}
	for _, p := range []metadata.Privacy{0, metadata.KeepCopyright, metadata.RemoveGPS | metadata.KeepCopyright, 1 << 14} {
		if err := r.Sanitize(t.Context(), "png", bytes.NewReader(nil), io.Discard, p); !errors.Is(err, metadata.ErrInvalidPatch) {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := r.Sanitize(ctx, "png", bytes.NewReader(nil), io.Discard, metadata.RemoveGPS); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "input")
	if err := os.WriteFile(path, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"fixture", "png"} {
		if err := r.SanitizeFile(t.Context(), key, path, path, metadata.RemoveGPS); err == nil {
			t.Fatal("unsafe input accepted")
		}
		if got, err := os.ReadFile(path); err != nil || string(got) != "original" {
			t.Fatal("overwritten", err)
		}
		if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 {
			t.Fatal("temporary file left", err)
		}
		caps, err := r.Capabilities(key)
		if err != nil || caps.CanSanitize != (key == "png") {
			t.Fatal(caps, err)
		}
	}
}
