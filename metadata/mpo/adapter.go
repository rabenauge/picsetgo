// Package mpo reads the MP index and edits the selected JPEG's metadata.
package mpo

import (
	"bytes"
	"context"
	"fmt"
	"io"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/mpo"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/streamio"
	"github.com/rabenauge/picsetgo/metadata/jpeg"
)

// Adapter selects a zero-based view in MP index order.
type Adapter struct{ Page int }

func (a Adapter) ForEntry(i int) metadata.CapabilityProvider {
	a.Page = i
	return a
}

func (Adapter) Capabilities() metadata.Capabilities {
	j := jpeg.Adapter{}.Capabilities()
	j.Format = "mpo"
	j.SupportedStandards = []string{"MPF", "EXIF", "XMP", "IPTC", "COM", "ICC"}
	j.CanSanitize = false
	return j.Describe()
}

func (Adapter) ValidatePatch(p metadata.Patch) error {
	return jpeg.Adapter{}.ValidatePatch(p)
}

func (a Adapter) Rewrite(ctx context.Context, r io.Reader, w io.Writer, p metadata.Patch) error {
	return jpeg.Adapter{}.RewriteMPO(ctx, r, w, a.Page, p)
}

func (a Adapter) RewriteICC(ctx context.Context, r io.Reader, w io.Writer, profile []byte) error {
	return jpeg.Adapter{}.RewriteMPOICC(ctx, r, w, a.Page, profile)
}

func (a Adapter) Read(ctx context.Context, r io.Reader) (*metadata.Metadata, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	src, err := imagelimit.SeekableSection(r)
	if err != nil {
		return nil, err
	}
	if src == nil {
		b, err := streamio.ReadAll(ctx, r)
		if err != nil {
			return nil, err
		}
		src = io.NewSectionReader(bytes.NewReader(b), 0, int64(len(b)))
	}
	entries, err := mpo.Directory(ctx, src, src.Size())
	if err != nil {
		return nil, err
	}
	if a.Page < 0 || a.Page >= len(entries) {
		return nil, fmt.Errorf("MPO view %d out of range for %d views", a.Page, len(entries))
	}
	e := entries[a.Page]
	m, err := jpeg.Adapter{}.Read(ctx, io.NewSectionReader(src, e.Offset, e.Size))
	if err != nil {
		return nil, fmt.Errorf("MPO view %d: %w", a.Page, err)
	}
	for i := range m.Previews {
		if m.Previews[i].Offset != nil {
			*m.Previews[i].Offset += e.Offset
		}
	}
	m.Format, m.Variant = "mpo", mpo.Name(e)
	m.PageIndex, m.PageCount = &a.Page, len(entries)
	m.MPF = new(mpo.Image(e))
	for _, block := range m.Native {
		if block.Standard == "MPF" {
			mpo.ReadAttributes(m.MPF, block.Data)
		}
	}
	m.Technical.MIMEType, m.Technical.FileSize = "image/mpo", src.Size()
	return m, nil
}
