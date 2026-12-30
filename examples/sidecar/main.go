// Command sidecar exports XMP or applies it to a new copy of an image.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"

	"github.com/rabenauge/picsetgo/examples/internal/output"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/all"
	"github.com/rabenauge/picsetgo/metadata/xmp"
)

func main() {
	mode := flag.String("conflict", "error", "import policy: error, keep, replace or union")
	flag.Parse()
	if err := run(context.Background(), flag.Args(), metadata.MergeMode(*mode)); err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context, args []string, mode metadata.MergeMode) error {
	export := len(args) == 3 && args[0] == "export"
	if !export && !(len(args) == 4 && args[0] == "import") {
		return errors.New("usage: sidecar export IMAGE OUT.xmp | sidecar [-conflict POLICY] import IMAGE IN.xmp OUT")
	}
	r, err := all.NewRegistry()
	if err != nil {
		return err
	}
	m, err := r.ReadFile(ctx, "", args[1])
	if err != nil {
		return err
	}
	if export {
		packet, err := xmp.Export(m)
		if err != nil {
			return err
		}
		return output.Create(args[2], func(dst *os.File) error {
			_, err := dst.Write(packet)
			return err
		})
	}

	source, err := xmp.ReadFile(args[2])
	if err != nil {
		return err
	}
	// Plan first. A conflict or unsupported field leaves no output file.
	plan, err := xmp.PlanImport(r, source, m, mode)
	if errors.Is(err, metadata.ErrConflict) {
		return fmt.Errorf("review conflicting fields %v before choosing -conflict keep, replace or union: %w", plan.Conflicts, err)
	}
	if err != nil {
		return err
	}
	src, err := os.Open(args[1])
	if err != nil {
		return err
	}
	defer src.Close()
	return output.Create(args[3], func(dst *os.File) error {
		return r.Update(ctx, m.Format, src, dst, plan.Patch)
	})
}
