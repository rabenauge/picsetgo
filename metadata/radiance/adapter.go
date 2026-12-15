// Package radiance inspects Radiance RGBE and XYZE files under the registry
// key "radiance". [Adapter] edits ASCII header comments without decoding
// pixels. Other records, including exposure and color declarations, remain
// available as native data.
package radiance

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/radiancefmt"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/packet"
	"github.com/rabenauge/picsetgo/metadata/internal/streamio"
)

const (
	maxHeaderLines = 16384
	// Radiance's getheader reads 2047 bytes at a time. Leave room for
	// the "# " prefix and a two-byte line ending.
	maxCommentBytes = 2047 - len("# \r\n")
)

// Adapter edits explicit ASCII comment lines. Other header records, including
// color and exposure declarations, remain available as native data.
type Adapter struct{}

func (Adapter) Capabilities() metadata.Capabilities {
	return metadata.Capabilities{
		Format: "radiance", SupportedStandards: []string{"Radiance"}, SupportsRawMetadata: true, SupportsUnicode: false, CanRead: true, CanRewriteLosslessly: true, CanSanitize: true,
		Fields: map[metadata.Field]metadata.FieldCapabilities{
			metadata.Comments: {Read: true, Set: true, Add: true, Remove: true, Multiple: true},
		},
	}.Describe()
}

func (a Adapter) ValidatePatch(p metadata.Patch) error {
	if len(p) > maxHeaderLines {
		return fmt.Errorf("%w: too many Radiance comment operations", metadata.ErrInvalidPatch)
	}
	count, size := 0, 0
	for _, c := range p {
		if len(c.Values) > maxHeaderLines-count {
			return fmt.Errorf("%w: too many Radiance comment values", metadata.ErrInvalidPatch)
		}
		count += len(c.Values)
		for _, v := range c.Values {
			if len(v) > maxCommentBytes {
				return fmt.Errorf("%w: Radiance comments accept up to %d bytes per line", metadata.ErrInvalidPatch, maxCommentBytes)
			}
			if len(v) > radiancefmt.MaxHeaderBytes-size {
				return fmt.Errorf("%w: Radiance patch exceeds header byte limit", metadata.ErrInvalidPatch)
			}
			if !commentText(v) {
				return fmt.Errorf("%w: Radiance comments require one line of printable ASCII or tabs", metadata.ErrInvalidPatch)
			}
			size += len(v)
		}
	}
	return a.Capabilities().Validate(p)
}

func commentText(s string) bool {
	for i := range len(s) {
		b := s[i]
		if (b < ' ' || b > '~') && b != '\t' {
			return false
		}
	}
	return true
}

type headerLine struct {
	kind     radiancefmt.LineKind
	raw      string
	comment  bool
	editable bool
}

type document struct {
	header   radiancefmt.Header
	lines    []headerLine
	comments []string
	opaque   int
}

func readDocument(ctx context.Context, src io.Reader) (document, error) {
	if err := ctx.Err(); err != nil {
		return document{}, err
	}
	if src == nil {
		return document{}, fmt.Errorf("radiance: missing input stream")
	}
	var d document
	h, err := radiancefmt.ReadHeader(streamio.WithContext(ctx, src), func(kind radiancefmt.LineKind, raw string) error {
		if len(d.lines) == maxHeaderLines {
			return fmt.Errorf("%w: too many Radiance header lines", metadata.ErrUnsupported)
		}
		line := headerLine{kind: kind, raw: raw}
		if kind == radiancefmt.RecordLine {
			body := strings.TrimSuffix(raw, lineEnding(raw))
			body = strings.TrimLeft(body, " \t")
			if strings.HasPrefix(body, "#?") {
				// Radiance tools can embed input headers in the command history.
				line.kind = radiancefmt.IdentifierLine
			} else if text, ok := strings.CutPrefix(body, "#"); ok {
				text = strings.TrimPrefix(text, " ")
				line.comment = true
				line.editable = commentText(text)
				if line.editable {
					d.comments = append(d.comments, text)
				} else {
					d.opaque++
				}
			}
		}
		d.lines = append(d.lines, line)
		return nil
	})
	if err != nil {
		return document{}, err
	}
	d.header = h
	return d, ctx.Err()
}

func lineEnding(raw string) string {
	if strings.HasSuffix(raw, "\r\n") {
		return "\r\n"
	}
	return "\n"
}

func (l headerLine) nativeName() string {
	switch l.kind {
	case radiancefmt.IdentifierLine:
		return "Identifier"
	case radiancefmt.ResolutionLine:
		return "Resolution"
	}
	if l.comment {
		return "Comment"
	}
	key, _, ok := strings.Cut(strings.TrimSpace(l.raw), "=")
	key = strings.TrimRight(key, " \t")
	if ok && key != "" {
		for _, c := range key {
			switch {
			case c >= 'A' && c <= 'Z', c >= 'a' && c <= 'z', c >= '0' && c <= '9', c == '_', c == '-', c == '.':
			default:
				return "Text"
			}
		}
		return key
	}
	return "Text"
}

func (Adapter) Read(ctx context.Context, src io.Reader) (*metadata.Metadata, error) {
	d, err := readDocument(ctx, src)
	if err != nil {
		return nil, err
	}
	variant := "RGBE"
	if d.header.Encoding == radiancefmt.XYZE {
		variant = "XYZE"
	}
	m := &metadata.Metadata{
		HDR:   &metadata.HDRMetadata{IsHDR: new(true), SampleType: metadata.SampleSharedExponent},
		Color: &metadata.ColorMetadata{TransferFunction: "Linear"}, Technical: &metadata.TechnicalMetadata{ColorModel: variant, BitsPerPixel: 32, HasAlpha: new(false)}, Format: "radiance", Variant: variant, Width: d.header.Width, Height: d.header.Height,
		Fields: metadata.Fields{}, Native: make([]metadata.NativeBlock, 0, len(d.lines)-1),
	}
	if len(d.comments) != 0 {
		m.Fields[metadata.Comments] = d.comments
	}
	if d.opaque != 0 {
		m.Warnings = []string{fmt.Sprintf("Radiance: %d non-ASCII or control-byte comment line(s) available as native data", d.opaque)}
	}
	for _, l := range d.lines {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if l.kind != radiancefmt.SeparatorLine {
			name := l.nativeName()
			if l.kind == radiancefmt.RecordLine {
				_, value, _ := strings.Cut(l.raw, "=")
				if err := applyColorRecord(m, name, strings.TrimSpace(value)); err != nil {
					m.Warnings = append(m.Warnings, err.Error())
				}
			}
			m.Native = append(m.Native, metadata.NativeBlock{Standard: "Radiance", Name: name, Data: []byte(l.raw)})
		}
	}
	m.FieldSources.Record("Radiance", "Comment", m.Fields)
	return m.WithDetails(), ctx.Err()
}

func appendComment(dst []byte, text, ending string) []byte {
	dst = append(dst, '#')
	if text != "" {
		dst = append(dst, ' ')
		dst = append(dst, text...)
	}
	return append(dst, ending...)
}

func (a Adapter) Rewrite(ctx context.Context, src io.Reader, dst io.Writer, p metadata.Patch) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := a.ValidatePatch(p); err != nil {
		return err
	}
	data, err := streamio.ReadAll(ctx, src)
	if err != nil {
		return err
	}
	d, err := readDocument(ctx, bytes.NewReader(data))
	if err != nil {
		return err
	}
	raster := data[d.header.RasterOffset:]
	if _, _, err := radiancefmt.ReadScanlines(ctx, raster, d.header, nil); err != nil {
		return err
	}
	fields, err := a.Capabilities().Apply(metadata.Fields{metadata.Comments: d.comments}, p)
	if err != nil {
		return err
	}
	next := fields[metadata.Comments]
	if slices.Equal(d.comments, next) {
		return streamio.Write(ctx, dst, data)
	}

	if len(d.lines)-len(d.comments)+len(next) > maxHeaderLines {
		return fmt.Errorf("%w: rewritten Radiance exceeds header line limit", metadata.ErrUnsupported)
	}
	header, err := d.rewriteHeader(ctx, next)
	if err != nil {
		return err
	}
	if len(header) > imagelimit.MaxBytes-len(raster) {
		return fmt.Errorf("%w: rewritten Radiance exceeds file size limit", metadata.ErrUnsupported)
	}
	if err := streamio.Write(ctx, dst, header); err != nil {
		return err
	}
	return streamio.Write(ctx, dst, raster)
}

func (d document) rewriteHeader(ctx context.Context, next []string) ([]byte, error) {
	header := make([]byte, 0, d.header.RasterOffset)
	before := len(d.comments)
	index := 0
	for _, line := range d.lines {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if line.editable {
			ending := lineEnding(line.raw)
			if index < len(next) {
				if next[index] == d.comments[index] {
					header = append(header, line.raw...)
				} else {
					header = appendComment(header, next[index], ending)
				}
			}
			index++
			if index == before && len(next) > before {
				for _, value := range next[before:] {
					header = appendComment(header, value, ending)
				}
			}
		} else {
			if line.kind == radiancefmt.SeparatorLine && before == 0 {
				for _, value := range next {
					header = appendComment(header, value, lineEnding(line.raw))
				}
			}
			header = append(header, line.raw...)
		}
	}
	if len(header) > radiancefmt.MaxHeaderBytes {
		return nil, fmt.Errorf("%w: rewritten Radiance exceeds header byte limit", metadata.ErrUnsupported)
	}
	return header, ctx.Err()
}

// Sanitize removes comments and command history, keeping all raster data.
func (Adapter) Sanitize(ctx context.Context, src io.Reader, dst io.Writer, p metadata.Privacy) error {
	if err := p.Validate(); err != nil {
		return err
	}
	data, err := streamio.ReadAll(ctx, src)
	if err != nil {
		return err
	}
	d, err := readDocument(ctx, bytes.NewReader(data))
	if err != nil {
		return err
	}
	raster := data[d.header.RasterOffset:]
	if _, _, err := radiancefmt.ReadScanlines(ctx, raster, d.header, nil); err != nil {
		return err
	}
	for i, line := range d.lines {
		key := line.nativeName()
		if i > 0 && line.kind == radiancefmt.IdentifierLine && p.Removes(metadata.RemoveHistory) {
			continue
		}
		if line.kind == radiancefmt.RecordLine {
			if line.comment && p.Removes(metadata.RemoveComments) {
				continue
			}
			if key == "Text" && p.Removes(metadata.RemoveHistory) {
				continue
			}
			if packet.PrivateName(key, p) {
				continue
			}
			if p.Removes(metadata.StripMetadata) {
				switch key {
				case "FORMAT", "EXPOSURE", "COLORCORR", "PIXASPECT", "PRIMARIES", "GAMMA":
				case "COPYRIGHT":
					if p&metadata.KeepCopyright == 0 {
						continue
					}
				default:
					continue
				}
			}
		}
		if err := streamio.Write(ctx, dst, []byte(line.raw)); err != nil {
			return err
		}
	}
	return streamio.Write(ctx, dst, raster)
}

func applyColorRecord(m *metadata.Metadata, name, value string) error {
	switch name {
	case "EXPOSURE", "PIXASPECT":
		target := &m.HDR.Exposure
		if name == "PIXASPECT" {
			target = &m.Technical.PixelAspectRatio
		}
		v := 1.0
		if *target != nil {
			v = **target
		}
		if err := radiancefmt.Multiply(&v, value); err != nil {
			return fmt.Errorf("radiance: %s: %w", name, err)
		}
		*target = &v
	case "COLORCORR":
		v := [3]float64{1, 1, 1}
		if m.HDR.ColorCorrection != nil {
			v = *m.HDR.ColorCorrection
		}
		if err := radiancefmt.Correct(&v, value); err != nil {
			return err
		}
		m.HDR.ColorCorrection = &v
	case "TONEMAPPING", "TONEMAP":
		if commentText(value) {
			m.HDR.ToneMapping = value
		}
	case "PRIMARIES":
		xy, err := radiancefmt.Primaries(value)
		if err != nil {
			return err
		}
		if xy != ([8]float64{}) {
			m.Color.SetChromaticities(xy)
		}
	}
	return nil
}
