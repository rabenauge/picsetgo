package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/rabenauge/picsetgo/cmd/internal/nativemeta"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/all"
	"github.com/rabenauge/picsetgo/metadata/texture"
)

func nativeMetadata(fs *flag.FlagSet, list bool, patch, dst string, stdout io.Writer) error {
	if fs.NArg() != 1 || list && (fs.NFlag() != 1 || patch != "") || !list && (fs.NFlag() != 2 || dst == "" || patch == "") {
		return errors.New("choose -pvr-blocks or -native-metadata changes.json -o copy with one input")
	}
	path := fs.Arg(0)
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	ctx := context.Background()
	key, err := all.Detect(ctx, f, info.Size())
	if err != nil {
		return err
	}
	registry, err := all.NewRegistry()
	if err != nil {
		return err
	}
	if _, err := registry.Capabilities(key); err != nil {
		return err
	}
	if list {
		if key != "pvr" {
			return metadata.ErrUnsupported
		}
		blocks, err := texture.ReadPVRBlocks(ctx, f)
		if err != nil {
			return err
		}
		return json.NewEncoder(stdout).Encode(blocks)
	}
	if sameFile(dst, patch) {
		return fmt.Errorf("refusing to overwrite patch %q", patch)
	}
	p, err := os.Open(patch)
	if err != nil {
		return err
	}
	defer p.Close()
	data, err := io.ReadAll(io.LimitReader(p, metadata.MaxSidecarBytes+1))
	if err != nil {
		return err
	}
	return writeCollection(path, dst, func(w io.Writer) error { return nativemeta.Rewrite(ctx, key, f, w, data) })
}
