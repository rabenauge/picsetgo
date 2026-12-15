package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/all"
)

type profileOptions struct {
	set             string
	extract, remove bool
}

func (p *profileOptions) active() bool { return p.set != "" || p.extract || p.remove }
func (p *profileOptions) flags(fs *flag.FlagSet) {
	fs.Func("set-icc-profile", "assign ICC `file` without converting pixels (edits input unless -o is given)", func(path string) error {
		if path == "" || p.set != "" {
			return fmt.Errorf("expected one profile path")
		}
		p.set = path
		return nil
	})
	fs.BoolVar(&p.remove, "remove-icc-profile", false, "remove embedded ICC profile (edits input unless -o is given)")
	fs.BoolVar(&p.extract, "extract-icc-profile", false, "write the embedded ICC profile to a new file specified by -o")
}
func (o *metadataOptions) runProfile(fs *flag.FlagSet, dst string, stderr io.Writer) int {
	count := 0
	invalid := false
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "set-icc-profile", "extract-icc-profile", "remove-icc-profile":
			count++
		case "metadata-format":
		case "o":
			invalid = invalid || dst == ""
		default:
			invalid = true
		}
	})
	if invalid || fs.NArg() != 1 || count != 1 || o.profile.extract && dst == "" {
		fmt.Fprintln(stderr, "error: use one ICC operation with one input. Extraction requires -o and a new file")
		return 2
	}
	if dst == "" {
		dst = fs.Arg(0)
	}
	if err := o.editProfile(context.Background(), fs.Arg(0), dst); err != nil {
		fmt.Fprintln(stderr, "error:", err)
		return 1
	}
	return 0
}

func (o *metadataOptions) editProfile(ctx context.Context, src, dst string) error {
	r, err := all.NewRegistry()
	if err != nil {
		return err
	}
	if o.profile.remove {
		return r.RemoveICCProfileFile(ctx, o.format, src, dst)
	}
	if o.profile.extract {
		m, err := r.ReadFile(ctx, o.format, src)
		if err != nil {
			return err
		}
		if m.Color == nil || len(m.Color.ICCProfile) == 0 {
			return fmt.Errorf("no embedded ICC profile")
		}
		f, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		_, err = f.Write(m.Color.ICCProfile)
		if closeErr := f.Close(); err == nil {
			err = closeErr
		}
		if err != nil {
			os.Remove(dst)
		}
		return err
	}
	f, err := os.Open(o.profile.set)
	if err != nil {
		return err
	}
	b, err := io.ReadAll(io.LimitReader(f, metadata.MaxICCSize+1))
	f.Close()
	if err != nil {
		return err
	}
	return r.SetICCProfileFile(ctx, o.format, src, dst, b)
}
