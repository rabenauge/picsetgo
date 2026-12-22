// Package dcx decodes the first PCX page of a DCX document. Use
// picsetgo.OpenCollectionBytes for independent access to all pages.
package dcx

import (
	"fmt"
	"image"
	"io"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/formats/pcx"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/imagereader"
	"github.com/rabenauge/picsetgo/internal/pcxfile"
)

type Decoder struct{}

func init() { picsetgo.Register(Decoder{}) }

func (Decoder) Format() string { return "dcx" }

func (Decoder) DecoderFeatures() picsetgo.DecoderFeatures {
	f := pcx.Decoder{}.DecoderFeatures()
	f.SupportsMultipleImages = new(true)
	return f
}

func (d Decoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{
		Format: d.Format(), Description: "DCX multipage PCX document",
		Extensions: []string{".dcx"}, MimeTypes: []string{"image/x-dcx"},
	}
}

func (Decoder) Match(data []byte) bool {
	return len(data) >= 4 && string(data[:4]) == pcxfile.DCXMagic
}

func (d Decoder) MatchSignature(data []byte) bool { return d.Match(data) }

// Decode reads the first page and leaves the reader open.
func Decode(r io.Reader) (image.Image, error) {
	return imagereader.Decode(r, Decoder{})
}

// DecodeConfig buffers the document to locate the first page's trailing palette.
func DecodeConfig(r io.Reader) (image.Config, error) {
	data, err := imagelimit.ReadInput(r)
	if err != nil {
		return image.Config{}, err
	}
	return Decoder{}.ImageConfig(data)
}

func (Decoder) ImageConfig(data []byte) (image.Config, error) {
	pages, err := pcxfile.Directory(data, len(data))
	if err != nil {
		return image.Config{}, err
	}
	return pcx.Decoder{}.ImageConfig(data[pages[0].Start:pages[0].End])
}

func (d Decoder) Decode(data []byte) (*picsetgo.Image, error) {
	pages, err := pcxfile.Directory(data, len(data))
	if err != nil {
		return nil, err
	}
	return d.decodePage(data[pages[0].Start:pages[0].End], 0, len(pages))
}

func (d Decoder) decodePage(page []byte, index, count int) (*picsetgo.Image, error) {
	img, err := pcx.Decoder{}.Decode(page)
	if err != nil {
		return nil, fmt.Errorf("DCX page %d: %w", index, err)
	}
	img.Format = d.Format()
	img.Meta["pageIndex"], img.Meta["pageCount"] = index, count
	return img, nil
}

func (d Decoder) CollectionEntries(data []byte) ([]picsetgo.CollectionEntry, error) {
	pages, err := pcxfile.Directory(data, len(data))
	if err != nil {
		return nil, err
	}
	out := make([]picsetgo.CollectionEntry, len(pages))
	for i, p := range pages {
		page := data[p.Start:p.End]
		h, err := pcxfile.Parse(page)
		if err != nil {
			return nil, fmt.Errorf("DCX page %d: %w", i, err)
		}
		out[i] = picsetgo.CollectionEntry{
			Info:   picsetgo.EntryInfo{Kind: picsetgo.EntryPage, SourceIndex: i, Width: h.Width(), Height: h.Height()},
			Decode: func(picsetgo.DecodeLimits) (*picsetgo.Image, error) { return d.decodePage(page, i, len(pages)) },
		}
	}
	return out, nil
}
