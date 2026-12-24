// Package mpo imports JPEG views indexed by an MPO file's MP Index IFD.
// Decode returns the first view. Use picsetgo.OpenCollectionBytes for all views.
package mpo

import (
	"errors"
	"fmt"
	"image"
	"io"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/formats/jpeg"
	"github.com/rabenauge/picsetgo/internal/exiforient"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/imagereader"
	"github.com/rabenauge/picsetgo/internal/jpegstream"
	"github.com/rabenauge/picsetgo/internal/mpo"
)

type Decoder struct{}

func init() { picsetgo.Register(Decoder{}) }

func (Decoder) Format() string { return "mpo" }

func (Decoder) SpecializesFormat() string { return "jpeg" }

func (d Decoder) FormatInfo() picsetgo.FormatInfo {
	return picsetgo.FormatInfo{
		Format: d.Format(), Description: "Multi-Picture Object (JPEG views)",
		Extensions: []string{".mpo"}, MimeTypes: []string{"image/mpo"},
	}
}

func (Decoder) DecoderFeatures() picsetgo.DecoderFeatures {
	f := jpeg.Decoder{}.DecoderFeatures()
	f.SupportsHDR = new(false)
	f.SupportsEmbeddedPreview = new(false)
	return f
}

func (d Decoder) Match(data []byte) bool { return d.MatchSignature(data) }

func (Decoder) MatchSignature(data []byte) bool {
	if !(jpeg.Decoder{}).MatchSignature(data) {
		return false
	}
	_, err := mpo.Index(data)
	return err == nil || errors.Is(err, jpegstream.ErrMPIndex)
}

func Decode(r io.Reader) (image.Image, error) { return imagereader.Decode(r, Decoder{}) }

func DecodeConfig(r io.Reader) (image.Config, error) {
	data, err := imagelimit.ReadInput(r)
	if err != nil {
		return image.Config{}, err
	}
	return Decoder{}.ImageConfig(data)
}

func (Decoder) ImageConfig(data []byte) (image.Config, error) {
	entries, err := mpo.Index(data)
	if err != nil {
		return image.Config{}, err
	}
	return jpeg.Decoder{}.ImageConfig(data[:entries[0].Size])
}

func (Decoder) PreviewTransform(data []byte) (bool, picsetgo.PreviewTransform) {
	return jpeg.Decoder{}.PreviewTransform(data)
}

func (d Decoder) Decode(data []byte) (*picsetgo.Image, error) {
	return d.DecodeLimited(data, picsetgo.DecodeLimits{})
}

func (Decoder) DecodeLimited(data []byte, limits picsetgo.DecodeLimits) (*picsetgo.Image, error) {
	entries, err := mpo.Index(data)
	if err != nil {
		return nil, err
	}
	return decodeView(data[:entries[0].Size], entries[0], 0, len(entries), limits)
}

func decodeView(b []byte, e jpegstream.MPEntry, i, count int, l picsetgo.DecodeLimits) (*picsetgo.Image, error) {
	img, err := jpeg.Decoder{}.DecodeLimited(b, l)
	if err != nil {
		return nil, fmt.Errorf("MPO view %d: %w", i, err)
	}
	img.Format = "mpo"
	img.Meta["pageIndex"], img.Meta["pageCount"] = i, count
	mp := mpo.Image(e)
	for id, p := range exiforient.JPEGSegments(b) {
		if id == 0xe2 {
			mpo.ReadAttributes(&mp, p)
		}
	}
	img.Meta["mpf"], img.Meta["variant"] = mp, mpo.Name(e)
	return img, nil
}

func (Decoder) CollectionEntries(data []byte) ([]picsetgo.CollectionEntry, error) {
	entries, err := mpo.Index(data)
	if err != nil {
		return nil, err
	}
	count := len(entries)
	views := make([]picsetgo.CollectionEntry, count)
	for i, e := range entries {
		b := data[e.Offset : e.Offset+e.Size]
		cfg, err := jpeg.Decoder{}.ImageConfig(b)
		if err != nil {
			return nil, fmt.Errorf("MPO view %d: %w", i, err)
		}
		views[i] = picsetgo.CollectionEntry{
			Info: picsetgo.EntryInfo{
				Kind: picsetgo.EntryPage, Name: mpo.Name(e), SourceIndex: i,
				Width: cfg.Width, Height: cfg.Height, Orientation: exiforient.JPEG(b),
			},
			Decode: func(l picsetgo.DecodeLimits) (*picsetgo.Image, error) { return decodeView(b, e, i, count, l) },
		}
	}
	return views, nil
}
