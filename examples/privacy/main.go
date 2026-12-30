// Command privacy cleans a copy, checks selected fields and reports changes.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"slices"

	"github.com/rabenauge/picsetgo/examples/internal/output"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/all"
)

func main() {
	if len(os.Args) != 3 {
		log.Fatal("usage: privacy IMAGE OUT")
	}
	if err := clean(context.Background(), os.Args[1], os.Args[2]); err != nil {
		log.Fatal(err)
	}
}

func clean(ctx context.Context, input, outputPath string) error {
	r, err := all.NewRegistry()
	if err != nil {
		return err
	}
	before, err := r.ReadFile(ctx, "", input)
	if err != nil {
		return err
	}
	src, err := os.Open(input)
	if err != nil {
		return err
	}
	defer src.Close()
	return output.Create(outputPath, func(dst *os.File) error {
		const policy = metadata.RemovePersonalData | metadata.KeepCopyright
		if err := r.Sanitize(ctx, before.Format, src, dst, policy); err != nil {
			return err
		}
		if _, err := dst.Seek(0, io.SeekStart); err != nil {
			return err
		}
		after, err := r.Read(ctx, before.Format, dst)
		if err != nil {
			return err
		}
		if !slices.Equal(before.Fields[metadata.Copyright], after.Fields[metadata.Copyright]) {
			return errors.New("copyright notice changed")
		}
		if err := check(after.Fields); err != nil {
			return err
		}
		for _, fields := range after.FrameFields {
			if err := check(fields); err != nil {
				return err
			}
		}
		// Avoid printing the original values, which may contain personal data.
		for _, change := range metadata.Diff(before, after) {
			if change.Status != "preserved" {
				fmt.Println(change.Status, change.Path)
			}
		}
		return nil
	})
}

func check(fields metadata.Fields) error {
	for _, key := range []metadata.Field{
		metadata.Authors, metadata.Comments, metadata.GPSLatitude,
		metadata.GPSLongitude, metadata.CameraSerial, metadata.LensSerial,
	} {
		if _, present := fields[key]; present {
			return fmt.Errorf("unexpected field after cleanup: %s", key)
		}
	}
	return nil
}
