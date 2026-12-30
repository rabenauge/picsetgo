package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/rabenauge/picsetgo"
)

// writeCollection publishes a completed export only after all entries
// succeeded. A bad later page must not leave a partial archive at dst.
func writeCollection(input, dst string, write func(io.Writer) error) error {
	if dst == "" || dst == input || sameFile(dst, input) {
		return errors.New("specify a separate output with -o")
	}
	f, err := os.CreateTemp(filepath.Dir(dst), ".picsetgo-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = write(f)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), dst)
}

func entryMetadata(c *picsetgo.Collection, index int, meta *metadataOptions, fs *flag.FlagSet, dst string, stdout io.Writer) error {
	editing := len(meta.patch) > 0
	var conflict string
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "embedded", "entry", "metadata", "metadata-json", "set-metadata", "add-metadata", "remove-metadata", "set-title", "set-author", "set-copyright", "o":
		default:
			conflict = f.Name
		}
	})
	if conflict != "" || meta.json && meta.text || editing == (meta.json || meta.text) || !editing && dst != "" {
		return errors.New("choose -metadata, -metadata-json or entry metadata edits with a separate -o")
	}
	if editing {
		return writeCollection(fs.Arg(0), dst, func(w io.Writer) error { return c.UpdateMetadata(index, w, meta.patch) })
	}
	m, err := c.Metadata(index)
	if err != nil {
		return err
	}
	if meta.json {
		return json.NewEncoder(stdout).Encode(m)
	}
	fmt.Fprintf(stdout, "entry=%d kind=%s width=%d height=%d\n", index, m.Entry.Kind, m.Entry.Width, m.Entry.Height)
	return printMetadata(stdout, m.Metadata)
}
