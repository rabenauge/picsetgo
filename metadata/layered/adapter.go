// Package layered inspects OpenRaster and Krita archive metadata without
// opening layer files or decoding the saved canvas.
package layered

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"image/png"
	"io"
	"maps"
	"strconv"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/streamio"
)

const (
	maxXML    = 4 << 20
	composite = "mergedimage.png"
)

type formatInfo struct {
	standard, mime, manifest, thumbnail string
}

var formats = map[string]formatInfo{
	"openraster": {"OpenRaster", "image/openraster", "stack.xml", "Thumbnails/thumbnail.png"},
	"krita":      {"Krita", "application/x-krita", "maindoc.xml", "preview.png"},
}

// Adapter reads documents of Format "openraster" or "krita".
type Adapter struct{ Format string }

func (a Adapter) Capabilities() metadata.Capabilities {
	info, ok := formats[a.Format]
	if !ok {
		return metadata.Capabilities{}
	}
	c := metadata.Capabilities{
		Format: a.Format, CanRead: true, SupportsRawMetadata: true, SupportsUnicode: true,
		SupportedStandards: []string{info.standard},
		Fields: map[metadata.Field]metadata.FieldCapabilities{
			metadata.XResolution: {Read: true}, metadata.YResolution: {Read: true}, metadata.ResolutionUnit: {Read: true},
		},
	}
	if a.Format == "krita" {
		for _, field := range infoFields {
			c.Fields[field] = metadata.FieldCapabilities{Read: true, Multiple: field != metadata.Subject}
		}
	}
	return c.Describe()
}

// Detect identifies a document by its ZIP mimetype or Krita XML header.
func Detect(r io.ReaderAt, size int64) string {
	format, _, err := open(context.Background(), r, size)
	if err != nil {
		return ""
	}
	return format
}

// Limit directory parsing as well as compressed input to the metadata
// members. A single archive can contain many unrelated files.
type archiveReader struct {
	ctx context.Context
	io.ReaderAt
	remaining int
}

func (r *archiveReader) ReadAt(p []byte, off int64) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	if len(p) > r.remaining {
		return 0, errors.New("layered: ZIP metadata exceeds read limit")
	}
	r.remaining -= len(p)
	return r.ReaderAt.ReadAt(p, off)
}

func open(ctx context.Context, r io.ReaderAt, size int64) (string, map[string]*zip.File, error) {
	if r == nil || size < 0 || size > imagelimit.MaxBytes {
		return "", nil, zip.ErrFormat
	}
	z, err := zip.NewReader(&archiveReader{ctx, r, 16 << 20}, size)
	if err != nil && !errors.Is(err, zip.ErrInsecurePath) {
		return "", nil, err
	}
	files := make(map[string]*zip.File)
	for _, f := range z.File {
		// Exact archive paths only. Never resolve layer references.
		switch f.Name {
		case "mimetype", "documentinfo.xml", "maindoc.xml", "stack.xml", "preview.png", "Thumbnails/thumbnail.png", composite:
			if files[f.Name] != nil {
				return "", nil, fmt.Errorf("layered: duplicate %s", f.Name)
			}
			files[f.Name] = f
		}
	}
	mime := files["mimetype"]
	if mime != nil && mime.UncompressedSize64 > 0 {
		data, err := member(mime, 64)
		if err != nil {
			return "", nil, err
		}
		for format, info := range formats {
			if string(data) == info.mime {
				return format, files, nil
			}
		}
	} else if doc := files["maindoc.xml"]; doc != nil && kritaHeader(doc) {
		return "krita", files, nil
	}
	return "", nil, fmt.Errorf("%w: unrecognized document archive", metadata.ErrUnsupported)
}

func member(f *zip.File, limit int) ([]byte, error) {
	if f.UncompressedSize64 > uint64(limit) {
		return nil, fmt.Errorf("%s exceeds %d bytes", f.Name, limit)
	}
	r, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return io.ReadAll(io.LimitReader(r, int64(limit)+1))
}

func (a Adapter) Read(ctx context.Context, src io.Reader) (*metadata.Metadata, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	r, err := imagelimit.InputSection(src)
	if err != nil {
		return nil, err
	}
	if r == nil {
		data, err := streamio.ReadAll(ctx, src)
		if err != nil {
			return nil, err
		}
		r = io.NewSectionReader(bytes.NewReader(data), 0, int64(len(data)))
	}
	format, files, err := open(ctx, r, r.Size())
	if err != nil {
		return nil, err
	}
	if format != a.Format {
		return nil, fmt.Errorf("%w: expected %s, got %s", metadata.ErrUnsupported, a.Format, format)
	}
	info := formats[format]
	d := &metadata.DocumentMetadata{HasComposite: new(files[composite] != nil), HasThumbnail: new(files[info.thumbnail] != nil)}
	m := &metadata.Metadata{Format: format, Document: d, Technical: &metadata.TechnicalMetadata{FileSize: r.Size(), MIMEType: info.mime}}
	if f := files[info.manifest]; f != nil {
		raw, err := member(f, maxXML)
		if err != nil {
			return nil, err
		}
		if err := parseXML(ctx, raw, m); err != nil {
			return nil, fmt.Errorf("%s: %w", f.Name, err)
		}
		m.Native = []metadata.NativeBlock{{Standard: info.standard, Name: f.Name, Data: raw}}
		if d.XResolution > 0 || d.YResolution > 0 {
			m.Fields = metadata.Fields{metadata.ResolutionUnit: {"2"}}
			for field, dpi := range map[metadata.Field]float64{metadata.XResolution: d.XResolution, metadata.YResolution: d.YResolution} {
				if dpi > 0 {
					m.Fields[field] = []string{strconv.FormatFloat(dpi, 'f', -1, 64)}
				}
			}
			m.FieldSources.RecordBlock(0, m.Native[0], m.Fields)
		}
	} else if format != "krita" || !*d.HasComposite {
		return nil, fmt.Errorf("%s: missing %s", format, info.manifest)
	}
	if f := files["documentinfo.xml"]; format == "krita" && f != nil {
		raw, err := member(f, maxXML)
		if err != nil {
			return nil, err
		}
		block := metadata.NativeBlock{Standard: info.standard, Name: f.Name, Data: raw}
		fields, err := documentInfo(ctx, raw)
		if err != nil {
			m.Warnings = append(m.Warnings, fmt.Sprintf("%s: %v", f.Name, err))
		} else {
			if m.Fields == nil {
				m.Fields = metadata.Fields{}
			}
			maps.Copy(m.Fields, fields)
			m.FieldSources.RecordBlock(len(m.Native), block, fields)
		}
		m.Native = append(m.Native, block)
	}
	if f := files[info.thumbnail]; f != nil {
		preview(m, f, metadata.PreviewThumbnail)
	}
	if f := files[composite]; f != nil {
		preview(m, f, metadata.PreviewImage)
	}
	if d.Width == 0 || d.Height == 0 {
		return nil, fmt.Errorf("%s: missing canvas dimensions", format)
	}
	m.Width, m.Height = d.Width, d.Height
	return m.WithDetails(), ctx.Err()
}

func preview(m *metadata.Metadata, f *zip.File, kind metadata.PreviewType) {
	p := metadata.PreviewInfo{Format: "png", Type: kind, Source: f.Name}
	if f.UncompressedSize64 <= imagelimit.MaxBytes {
		p.Size = int64(f.UncompressedSize64)
	}
	if f.Method == zip.Store {
		if off, err := f.DataOffset(); err == nil && p.Size > 0 && off >= 0 && off <= m.Technical.FileSize-p.Size {
			p.Offset = &off
		}
	}
	r, err := f.Open()
	if err == nil {
		defer r.Close()
		cfg, e := png.DecodeConfig(io.LimitReader(r, 1<<20))
		err = e
		p.Width, p.Height = cfg.Width, cfg.Height
	}
	if err != nil {
		m.Warnings = append(m.Warnings, fmt.Sprintf("%s: %v", f.Name, err))
	} else if kind == metadata.PreviewImage && m.Document.Width == 0 {
		m.Document.Width, m.Document.Height = p.Width, p.Height
	}
	m.Previews = append(m.Previews, p)
}
