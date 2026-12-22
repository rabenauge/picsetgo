package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/all"
)

type bulkEdit struct {
	source, clear, mode, groups string
	frame                       *int
}

func (b *bulkEdit) active() bool {
	return b.source != "" || b.clear != "" || b.mode != "" || b.groups != "" || b.frame != nil
}

func (b *bulkEdit) flags(fs *flag.FlagSet) {
	one := func(name, help string, dst *string) {
		fs.Func(name, help, func(v string) error {
			if v == "" || *dst != "" {
				return fmt.Errorf("specify one nonempty value for -%s", name)
			}
			*dst = v
			return nil
		})
	}
	one("merge-metadata", "merge text from `source` into the input (use -o for a separate result)", &b.source)
	one("merge-mode", "merge policy: keep (default), replace, union, or error", &b.mode)
	one("metadata-groups", "comma-separated groups for -merge-metadata, or all including GPS and serials", &b.groups)
	one("clear-metadata", "remove comma-separated groups, or all editable groups (edits input unless -o is given)", &b.clear)
	fs.Func("metadata-frame", "zero-based frame for merge or clear (default: global)", func(s string) error {
		i, err := strconv.Atoi(s)
		if b.frame != nil || err != nil || i < 0 {
			return fmt.Errorf("expected one nonnegative frame index")
		}
		b.frame = &i
		return nil
	})
}

// Keep planning and validation in metadata. The CLI controls file selection
// and reports field names without echoing private values.
func (o *metadataOptions) runBulk(fs *flag.FlagSet, dst string, stdout, stderr io.Writer) int {
	b := o.bulk
	if fs.NArg() != 1 || (b.source == "") == (b.clear == "") {
		fmt.Fprintln(stderr, "error: use exactly one of -merge-metadata or -clear-metadata with one target")
		return 2
	}
	conflict := ""
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "merge-metadata", "clear-metadata", "metadata-format", "metadata-frame", "metadata-strict":
		case "merge-mode", "metadata-groups", "metadata-fields":
			if b.source == "" {
				conflict = f.Name
			}
		case "o":
			if dst == "" {
				conflict = f.Name
			}
		default:
			conflict = f.Name
		}
	})
	if conflict != "" {
		fmt.Fprintf(stderr, "error: -%s cannot be combined with this metadata operation\n", conflict)
		return 2
	}
	opts := metadata.EditOptions{Fields: o.transfer.Fields, Strict: o.strict, Frame: b.frame}
	groups := b.groups
	if b.clear != "" {
		groups = b.clear
	}
	if groups == "all" {
		opts.All = true
	} else if groups != "" {
		for _, s := range strings.Split(groups, ",") {
			opts.Groups = append(opts.Groups, metadata.FieldGroup(strings.TrimSpace(s)))
		}
	}
	if len(opts.Fields) == 1 && opts.Fields[0] == "all" {
		if groups != "" {
			fmt.Fprintln(stderr, "error: -metadata-fields all cannot be combined with groups")
			return 2
		}
		opts.All, opts.Fields = true, nil
	}
	if err := o.editFile(context.Background(), fs.Arg(0), dst, opts, stdout, stderr); err != nil {
		fmt.Fprintln(stderr, "error:", err)
		return 1
	}
	return 0
}

func (o *metadataOptions) editFile(ctx context.Context, path, dst string, opts metadata.EditOptions, stdout, stderr io.Writer) error {
	r, err := all.NewRegistry()
	if err != nil {
		return err
	}
	if dst == "" {
		dst = path
	}
	target, err := r.ReadFile(ctx, o.format, path)
	if err != nil {
		return err
	}
	for _, w := range target.Warnings {
		fmt.Fprintln(stderr, "warning:", w)
	}
	var plan metadata.EditPlan
	if o.bulk.source != "" {
		if sameFile(dst, o.bulk.source) {
			return fmt.Errorf("refusing to overwrite metadata source %q", o.bulk.source)
		}
		source, readErr := r.ReadFile(ctx, "", o.bulk.source)
		if readErr != nil {
			return readErr
		}
		for _, w := range source.Warnings {
			fmt.Fprintln(stderr, "warning:", w)
		}
		plan, err = r.PlanMerge(source, target, metadata.MergeMode(o.bulk.mode), opts)
	} else {
		plan, err = r.PlanClear(target, opts)
	}
	for _, f := range plan.Conflicts {
		fmt.Fprintln(stderr, "conflict:", f)
	}
	for _, s := range plan.Skipped {
		fmt.Fprintf(stderr, "warning: skipped %s: %s\n", s.Path(), s.Reason)
	}
	if err != nil {
		return err
	}
	if len(plan.Patch) == 0 && dst == path {
		_, err = fmt.Fprintln(stdout, "unchanged", path)
		return err
	}
	if err := r.RewriteFile(ctx, target.Format, path, dst, plan.Patch); err != nil {
		return err
	}
	for _, op := range plan.Patch {
		fmt.Fprintln(stdout, op.Op, op.Field)
	}
	_, err = fmt.Fprintln(stdout, "wrote", dst)
	return err
}
