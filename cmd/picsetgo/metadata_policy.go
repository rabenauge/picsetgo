package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/all"
	"github.com/rabenauge/picsetgo/metadata/decoded"
)

func (o *metadataOptions) conversionFlags(fs *flag.FlagSet) {
	fs.Func("metadata-policy", "conversion policy: preserve, none, descriptive, technical, copyright-only, privacy, custom or strict", func(s string) error {
		if o.transfer.Policy != "" || s == "" {
			return errors.New("specify one nonempty policy")
		}
		policy := strings.ToLower(s)
		if policy == "copyrightonly" {
			policy = "copyright-only"
		}
		o.transfer.Policy = metadata.Policy(policy)
		return nil
	})
	fs.Func("metadata-fields", "comma-separated fields for copying or custom/strict conversion (all explicitly includes GPS and serials when copying)", func(s string) error {
		for _, f := range strings.Split(s, ",") {
			o.transfer.Fields = append(o.transfer.Fields, metadata.Field(strings.TrimSpace(f)))
		}
		return nil
	})
}

func (o *metadataOptions) validateConversion(inspect bool) error {
	if o.privacy != 0 || inspect || o.text || o.json || len(o.patch) != 0 || o.copyFrom != "" {
		return errors.New("-metadata-policy requires an image conversion, separate from inspection or metadata edits")
	}
	o.transfer.Strict = o.strict
	return o.transfer.Validate()
}

func (o *metadataOptions) encode(path string, img *picsetgo.Image, format string, options *picsetgo.EncodeOptions, stderr io.Writer) ([]byte, error) {
	if o.transfer.Policy == "" {
		return picsetgo.EncodeBytes(img, format, options)
	}
	ctx := context.Background()
	r, err := all.NewRegistry()
	if err != nil {
		return nil, err
	}
	opts := decoded.EncodeOptions{Transfer: o.transfer, Encode: options}
	if o.transfer.Policy != metadata.PolicyNone {
		opts.Source = o.entrySource
		if opts.Source == nil {
			opts.Source, err = r.ReadFile(ctx, o.format, path)
		}
		if err != nil {
			if !errors.Is(err, metadata.ErrUnsupported) || o.format != "" || o.strict || o.transfer.Policy == metadata.PolicyStrict {
				return nil, err
			}
			fmt.Fprintf(stderr, "warning: source metadata unavailable for %s: %v\n", img.Format, err)
			opts.Source = &metadata.Metadata{Format: img.Format}
		}
		for _, w := range opts.Source.Warnings {
			fmt.Fprintf(stderr, "warning: source %q\n", w)
		}
	}
	data, plan, err := decoded.EncodeBytes(ctx, r, img, format, opts)
	if err != nil {
		return nil, err
	}
	for _, s := range plan.Skipped {
		fmt.Fprintf(stderr, "warning: skipped %s: %s\n", s.Path(), s.Reason)
	}
	for _, w := range plan.Warnings {
		fmt.Fprintln(stderr, "warning:", w)
	}
	return data, nil
}
