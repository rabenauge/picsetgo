package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/rabenauge/picsetgo/capabilities"
	"github.com/rabenauge/picsetgo/cmd/internal/retroinfo"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/all"
	"github.com/rabenauge/picsetgo/metadata/xmp"
)

type metadataOptions struct {
	batch, recursive, exportSidecar bool
	sidecarExt, xmpMode             string
	pattern, importSidecar          string
	entrySource                     *metadata.Metadata
	profile                         profileOptions
	bulk                            bulkEdit
	capabilityFlag                  string
	capabilities                    string
	text, json                      bool
	format, copyFrom                string
	strict                          bool
	patch                           metadata.Patch
	transfer                        metadata.ConversionOptions
	privacy                         metadata.Privacy
}

func metadataFlags(fs *flag.FlagSet) *metadataOptions {
	o := new(metadataOptions)
	for _, scope := range []string{"format", "metadata"} {
		name := scope + "-capabilities"
		fs.Func(name, "print "+scope+" capabilities as JSON for a format key or all", func(key string) error {
			if strings.TrimSpace(key) == "" || o.capabilities != "" {
				return fmt.Errorf("expected one format key or all")
			}
			o.capabilityFlag, o.capabilities = name, key
			return nil
		})
	}
	fs.BoolVar(&o.batch, "metadata-batch", false, "process a directory of regular files (use -o for a separate output directory)")
	fs.BoolVar(&o.recursive, "recursive", false, "include subdirectories with -metadata-batch")
	fs.StringVar(&o.pattern, "metadata-glob", "", "match filenames in a metadata batch (for example *.png)")
	for _, kind := range []string{"json", "xmp"} {
		fs.BoolFunc("export-metadata-"+kind, "export normalized fields to stdout or a new "+kind+" sidecar with -o", func(value string) error {
			enabled, err := strconv.ParseBool(value)
			if err != nil {
				return err
			}
			if !enabled {
				return nil
			}
			if o.sidecarExt != "" {
				return fmt.Errorf("choose one sidecar operation")
			}
			o.exportSidecar = true
			o.sidecarExt = "." + kind
			return nil
		})
		fs.Func("import-metadata-"+kind, "import "+kind+" fields (XMP accepts auto, edits input unless -o is given)", func(path string) error {
			if path == "" || o.sidecarExt != "" {
				return fmt.Errorf("expected one metadata source")
			}
			o.importSidecar = path
			o.sidecarExt = "." + kind
			return nil
		})
	}
	fs.StringVar(&o.xmpMode, "xmp-conflict", "", "resolve XMP conflicts: error (default), keep, replace or union")
	o.profile.flags(fs)
	o.bulk.flags(fs)
	o.conversionFlags(fs)
	o.privacyFlags(fs)
	fs.BoolVar(&o.text, "metadata", false, "show metadata without decoding pixels")
	fs.BoolVar(&o.json, "metadata-json", false, "print metadata including native blocks as JSON")
	fs.BoolVar(&o.strict, "metadata-strict", false, "reject a copy, merge, clear or conversion if a selected field cannot be represented")
	fs.Func("copy-metadata", "copy shared descriptive fields from `source` before edits (edits target unless -o is given)", func(path string) error {
		if path == "" || o.copyFrom != "" {
			return fmt.Errorf("expected one metadata source path")
		}
		o.copyFrom = path
		return nil
	})
	fs.Func("metadata-format", "explicit metadata adapter key (default: detect from content)", func(format string) error {
		if format == "" {
			return fmt.Errorf("expected metadata adapter key")
		}
		o.format = format
		return nil
	})
	for name, field := range map[string]metadata.Field{"title": metadata.Title, "author": metadata.Authors, "copyright": metadata.Copyright} {
		fs.Func("set-"+name, "replace "+name+" (edits input unless -o is given)", func(value string) error {
			o.patch = append(o.patch, metadata.Change{Op: metadata.Set, Field: field, Values: []string{value}})
			return nil
		})
	}
	for _, op := range []metadata.Operation{metadata.Set, metadata.Add, metadata.Remove} {
		syntax := "field=value"
		if op == metadata.Remove {
			syntax = "field"
		}
		fs.Func(string(op)+"-metadata", string(op)+" "+syntax+" (optional frame[index]. prefix, edits input unless -o is given)", func(arg string) error {
			field, value, hasValue := strings.Cut(arg, "=")
			if field == "" || hasValue != (op != metadata.Remove) {
				return fmt.Errorf("expected %s", syntax)
			}
			c := metadata.Change{Op: op, Field: metadata.Field(field)}
			if s, ok := strings.CutPrefix(field, "frame["); ok {
				index, key, found := strings.Cut(s, "].")
				n, err := strconv.ParseUint(index, 10, 31)
				if !found || err != nil || key == "" {
					return fmt.Errorf("expected frame[index].field")
				}
				c.Frame, c.Field = new(int(n)), metadata.Field(key)
			}
			if hasValue {
				c.Values = []string{value}
			}
			o.patch = append(o.patch, c)
			return nil
		})
	}
	return o
}

func (o *metadataOptions) active() bool {
	return o.privacy != 0 || o.text || o.json || len(o.patch) > 0 || o.format != "" || o.copyFrom != "" || o.strict
}

func (o *metadataOptions) run(fs *flag.FlagSet, dst string, stdout, stderr io.Writer) int {
	if o.privacy != 0 {
		if err := o.privacy.Validate(); err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 2
		}
		if len(o.patch) > 0 || o.copyFrom != "" || o.importSidecar != "" {
			fmt.Fprintln(stderr, "error: use privacy flags separately from metadata edits")
			return 2
		}
	}
	if o.xmpMode != "" && (o.sidecarExt != ".xmp" || o.importSidecar == "") {
		fmt.Fprintln(stderr, "error: -xmp-conflict requires -import-metadata-xmp")
		return 2
	}
	if o.exportSidecar && (o.text || o.json) || o.importSidecar != "" && (len(o.patch) > 0 || o.copyFrom != "") || len(o.transfer.Fields) > 0 && o.copyFrom == "" {
		fmt.Fprintln(stderr, "error: use a single metadata operation and select fields only for -copy-metadata")
		return 2
	}
	reading := o.text || o.json || o.exportSidecar
	editing := o.privacy != 0 || len(o.patch) > 0 || o.copyFrom != "" || o.importSidecar != ""
	if fs.NArg() != 1 || o.text && o.json || reading == editing || o.strict && o.copyFrom == "" {
		fmt.Fprintln(stderr, "error: specify one input and choose -metadata, -metadata-json or metadata edits (-metadata-strict requires -copy-metadata)")
		return 2
	}
	conflict := ""
	fs.Visit(func(f *flag.Flag) {
		if _, ok := privacyFlags[f.Name]; ok {
			return
		}
		switch f.Name {
		case "export-metadata-xmp", "import-metadata-xmp", "xmp-conflict", "export-metadata-json", "import-metadata-json", "metadata-batch", "recursive", "metadata-glob", "metadata", "metadata-json", "metadata-format", "set-author", "set-title", "set-copyright", "set-metadata", "add-metadata", "remove-metadata", "copy-metadata", "metadata-strict", "metadata-fields":
		case "o":
			if (!editing && !o.exportSidecar) || dst == "" {
				conflict = f.Name
			}
		default:
			conflict = f.Name
		}
	})
	if conflict != "" {
		fmt.Fprintf(stderr, "error: -%s cannot be used this way with metadata operations\n", conflict)
		return 2
	}
	return o.process(fs.Arg(0), dst, stdout, stderr, nil)
}

func (o *metadataOptions) execute(ctx context.Context, r *metadata.Registry, path, dst string, stdout, stderr io.Writer) error {
	if o.exportSidecar {
		m, err := r.ReadFile(ctx, o.format, path)
		if err != nil {
			return err
		}
		export := metadata.ExportJSON
		if o.sidecarExt == ".xmp" {
			export = xmp.Export
		}
		data, err := export(m)
		if err != nil {
			return err
		}
		if dst == "" {
			_, err = stdout.Write(data)
			return err
		}
		return writeSidecar(dst, data)
	}
	if o.text || o.json {
		m, err := r.ReadFile(ctx, o.format, path)
		if err != nil {
			return err
		}
		if o.text {
			return printMetadata(stdout, m)
		}
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(m)
	}
	if dst == "" {
		dst = path
	}
	if o.privacy != 0 {
		if err := r.SanitizeFile(ctx, o.format, path, dst, o.privacy); err != nil {
			return err
		}
		_, err := fmt.Fprintln(stdout, "wrote", dst)
		return err
	}
	patch := o.patch
	if o.importSidecar != "" && o.sidecarExt == ".xmp" {
		source := o.importSidecar
		if source == "auto" {
			var err error
			source, err = xmp.Find(path)
			if err != nil {
				return err
			}
		}
		if sameFile(dst, source) {
			return fmt.Errorf("refusing to overwrite metadata source %q", source)
		}
		src, err := xmp.ReadFile(source)
		if err != nil {
			return err
		}
		for _, warning := range src.Warnings {
			fmt.Fprintln(stderr, "warning:", warning)
		}
		target, err := r.ReadFile(ctx, o.format, path)
		if err != nil {
			return err
		}
		plan, err := xmp.PlanImport(r, src, target, metadata.MergeMode(o.xmpMode))
		if err != nil {
			return err
		}
		if len(plan.Patch) == 0 && dst == path {
			_, err = fmt.Fprintln(stdout, "unchanged", path)
			return err
		}
		patch = plan.Patch
	} else if o.importSidecar != "" {
		if sameFile(dst, o.importSidecar) {
			return fmt.Errorf("refusing to overwrite metadata source %q", o.importSidecar)
		}
		var err error
		patch, err = readSidecar(o.importSidecar)
		if err != nil {
			return err
		}
	}
	format := o.format
	if o.copyFrom != "" {
		if sameFile(dst, o.copyFrom) {
			return fmt.Errorf("refusing to overwrite metadata source %q", o.copyFrom)
		}
		source, err := r.ReadFile(ctx, "", o.copyFrom)
		if err != nil {
			return err
		}
		target, err := r.ReadFile(ctx, format, path)
		if err != nil {
			return err
		}
		for _, w := range source.Warnings {
			fmt.Fprintf(stderr, "warning: source %q\n", w)
		}
		for _, w := range target.Warnings {
			fmt.Fprintf(stderr, "warning: target %q\n", w)
		}
		format = target.Format
		opts := metadata.TransferOptions{Strict: o.strict, Fields: o.transfer.Fields}
		if len(opts.Fields) == 1 && opts.Fields[0] == "all" {
			opts.All = true
			opts.Fields = nil
		}
		plan, err := r.MapToFormat(source.Fields, format, opts)
		if err != nil {
			return err
		}
		for _, s := range plan.Skipped {
			fmt.Fprintf(stderr, "warning: skipped %s: %s\n", s.Field, s.Reason)
		}
		if len(plan.Patch) == 0 {
			return fmt.Errorf("no compatible metadata to copy")
		}
		patch = append(plan.Patch, patch...)
	}
	if err := r.RewriteFile(ctx, format, path, dst, patch); err != nil {
		return err
	}
	_, err := fmt.Fprintln(stdout, "wrote", dst)
	return err
}

func printMetadata(w io.Writer, m *metadata.Metadata) error {
	var b strings.Builder
	fmt.Fprintf(&b, "format=%s", m.Format)
	if m.Variant != "" {
		fmt.Fprintf(&b, " variant=%q", m.Variant)
	}
	if m.Width > 0 && m.Height > 0 {
		fmt.Fprintf(&b, " width=%d height=%d", m.Width, m.Height)
	}
	if m.PageIndex != nil {
		fmt.Fprintf(&b, " pageIndex=%d pageCount=%d", *m.PageIndex, m.PageCount)
	}
	fmt.Fprintf(&b, " nativeBlocks=%d\n", len(m.Native))
	fields := func(prefix string, v metadata.Fields) {
		for _, field := range slices.Sorted(maps.Keys(v)) {
			for _, value := range v[field] {
				fmt.Fprintf(&b, "%s%s=%q\n", prefix, field, value)
			}
		}
	}
	fields("", m.Fields)
	for i, v := range m.FrameFields {
		fields(fmt.Sprintf("frame[%d].", i), v)
	}
	var color *metadata.ColorMetadata
	if m.Color != nil {
		summary := *m.Color
		summary.ICCProfile = nil
		color = &summary
	}
	for _, item := range []struct {
		name  string
		value any
	}{
		{"fieldSources", m.FieldSources}, {"conflicts", m.Conflicts},
		{"frameSources", m.FrameSources}, {"frameConflicts", m.FrameConflicts},
		{"pxr", m.PXR}, {"ser", m.SER}, {"xisf", m.XISF}, {"fits", m.FITS}, {"mpf", m.MPF}, {"color", color}, {"hdr", m.HDR}, {"animation", m.Animation}, {"camera", m.Camera}, {"gps", m.GPS}, {"location", m.Location}, {"technical", m.Technical}, {"rights", m.Rights}, {"document", m.Document}, {"previews", m.Previews}, {"texture", m.Texture},
		{"retro", retroinfo.ForCLI(m)}, {"decoderFields", m.DecoderFields}, {"hardware", m.Hardware},
	} {
		data, err := json.Marshal(item.value)
		if err != nil {
			return err
		}
		if string(data) != "null" {
			fmt.Fprintf(&b, "%s=%s\n", item.name, data)
		}
	}
	if r := m.Retro; r != nil {
		for i, c := range r.ColorCycling {
			if i == retroinfo.MaxCycles {
				fmt.Fprintf(&b, "retro.omittedCycles=%d\n", len(r.ColorCycling)-i)
				break
			}
			direction, state := "forward", "inactive"
			if c.Reverse {
				direction = "reverse"
			}
			if c.Active {
				state = "active"
			}
			fmt.Fprintf(&b, "retro.cycle[%d]=%s %d..%d %s %s", i, c.Source, c.Low, c.High, direction, state)
			if c.Ticks > 0 && c.TimeBase > 0 {
				fmt.Fprintf(&b, " %d/%d s per step", c.Ticks, c.TimeBase)
			}
			b.WriteByte('\n')
		}
	}
	for _, warning := range m.Warnings {
		fmt.Fprintf(&b, "warning=%q\n", warning)
	}
	_, err := io.WriteString(w, b.String())
	return err
}

var privacyFlags = map[string]struct {
	action metadata.Privacy
	help   string
}{
	"remove-gps":           {metadata.RemoveGPS, "remove GPS and location fields"},
	"remove-camera-serial": {metadata.RemoveCameraSerial, "remove camera serial numbers"},
	"remove-lens-serial":   {metadata.RemoveLensSerial, "remove lens serial numbers"},
	"remove-personal-data": {metadata.RemovePersonalData, "remove personal fields, locations, serials, history, thumbnails, comments and copyright"},
	"remove-thumbnails":    {metadata.RemoveThumbnails, "remove embedded thumbnails"},
	"remove-history":       {metadata.RemoveHistory, "remove editing history"},
	"remove-comments":      {metadata.RemoveComments, "remove comments"},
	"strip-metadata":       {metadata.StripMetadata, "strip optional metadata while retaining rendering data"},
	"keep-copyright":       {metadata.KeepCopyright, "keep copyright notices with -strip-metadata or -remove-personal-data"},
}

func (o *metadataOptions) privacyFlags(fs *flag.FlagSet) {
	for name, item := range privacyFlags {
		fs.BoolFunc(name, item.help+" (edits input unless -o is given)", func(value string) error {
			enabled, err := strconv.ParseBool(value)
			if err != nil {
				return err
			}
			if enabled {
				o.privacy |= item.action
			} else {
				o.privacy &^= item.action
			}
			return nil
		})
	}
}

// Capability queries never open or edit an image.
func (o *metadataOptions) describe(fs *flag.FlagSet, stdout, stderr io.Writer) int {
	if fs.NArg() != 0 || fs.NFlag() != 1 || o.capabilities == "" {
		fmt.Fprintf(stderr, "error: use -%s with a single format key or all\n", o.capabilityFlag)
		return 2
	}
	r, err := all.NewRegistry()
	if err != nil {
		fmt.Fprintln(stderr, "error:", err)
		return 1
	}
	key := strings.ToLower(strings.TrimSpace(o.capabilities))
	var result any
	switch {
	case o.capabilityFlag == "format-capabilities" && key == "all":
		result = capabilities.Registered(r)
	case o.capabilityFlag == "format-capabilities":
		c, ok := capabilities.Lookup(key, r)
		if !ok {
			fmt.Fprintf(stderr, "error: unknown format %q\n", key)
			return 2
		}
		result = c
	case key == "all":
		formats := map[string]metadata.Capabilities{}
		for _, format := range r.Formats() {
			c, e := r.Capabilities(format)
			if e != nil {
				fmt.Fprintln(stderr, "error:", e)
				return 1
			}
			formats[format] = c
		}
		result = formats
	default:
		result, err = r.Capabilities(key)
		if err != nil {
			fmt.Fprintln(stderr, "error:", err)
			return 2
		}
	}
	enc := json.NewEncoder(stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(result); err != nil {
		fmt.Fprintln(stderr, "error:", err)
		return 1
	}
	return 0
}

func metadataDiff(fs *flag.FlagSet, asJSON bool, stdout, stderr io.Writer) int {
	if fs.NFlag() != 1 || fs.NArg() != 2 {
		fmt.Fprintln(stderr, "error: use -metadata-diff or -metadata-diff-json with two input files and no other options")
		return 2
	}
	err := compareMetadata(fs.Args(), asJSON, stdout, stderr)
	if err != nil {
		fmt.Fprintln(stderr, "error:", err)
		return 1
	}
	return 0
}

func compareMetadata(paths []string, asJSON bool, stdout, stderr io.Writer) error {
	r, err := all.NewRegistry()
	if err != nil {
		return err
	}
	var pair [2]*metadata.Metadata
	for i, path := range paths {
		m, err := r.ReadFile(context.Background(), "", path)
		if err != nil {
			return fmt.Errorf("%q: %w", path, err)
		}
		for _, warning := range m.Warnings {
			fmt.Fprintf(stderr, "warning: %q: %q\n", path, warning)
		}
		pair[i] = m
	}
	rows := metadata.Diff(pair[0], pair[1])
	if asJSON {
		return json.NewEncoder(stdout).Encode(rows)
	}
	if len(rows) == 0 {
		_, err := fmt.Fprintln(stdout, "No comparable metadata.")
		return err
	}
	for _, d := range rows {
		values := fmt.Sprintf("%q", d.Before)
		if d.Status == "added" {
			values = fmt.Sprintf("%q", d.After)
		}
		if d.Status == "changed" {
			values += fmt.Sprintf(" -> %q", d.After)
		}
		if _, err := fmt.Fprintf(stdout, "%-9s %s  %s\n", strings.ToUpper(d.Status), d.Path, values); err != nil {
			return err
		}
	}
	return nil
}
