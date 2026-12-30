// Package zippreview indexes optional PNG thumbnails in document archives.
package zippreview

import (
	"archive/zip"
	"image/png"
	"io"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/pngimage"
)

// AppendThumbnail skips missing or unreadable headers so a damaged optional
// thumbnail does not prevent access to the document's other images.
func AppendThumbnail(entries []picsetgo.CollectionEntry, f *zip.File, format string) []picsetgo.CollectionEntry {
	const maxPNG = 16 << 20
	if f == nil || f.UncompressedSize64 > maxPNG || f.CompressedSize64 > maxPNG || len(entries) >= picsetgo.MaxCollectionEntries {
		return entries
	}
	r, err := f.Open()
	if err != nil {
		return entries
	}
	cfg, err := pngimage.DecodeConfig(io.LimitReader(r, 1<<20))
	r.Close()
	if err != nil {
		return entries
	}
	info := picsetgo.EntryInfo{Kind: picsetgo.EntryPreview, Name: "thumbnail", Width: cfg.Width, Height: cfg.Height}
	return append(entries, picsetgo.CollectionEntry{Info: info, Decode: func(l picsetgo.DecodeLimits) (*picsetgo.Image, error) {
		if l.MaxInputBytes > 0 && f.UncompressedSize64 > uint64(l.MaxInputBytes) {
			return nil, picsetgo.ErrInputTooLarge
		}
		if _, err := l.RasterBytes(cfg); err != nil {
			return nil, err
		}
		r, err := f.Open()
		if err != nil {
			return nil, err
		}
		defer r.Close()
		img, err := png.Decode(r)
		if err != nil {
			return nil, err
		}
		// Read to EOF to verify the ZIP checksum after the PNG end marker.
		if _, err := io.Copy(io.Discard, r); err != nil {
			return nil, err
		}
		return &picsetgo.Image{Image: img, Format: format}, nil
	}})
}
