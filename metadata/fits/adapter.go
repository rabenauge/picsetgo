// Package fits reads FITS headers without decoding image samples.
package fits

import (
	"context"
	"fmt"
	"io"

	native "github.com/rabenauge/picsetgo/internal/fits"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/fitsinfo"
	"github.com/rabenauge/picsetgo/metadata/internal/streamio"
)

// Adapter reads the first image by default, or a zero-based HDU index.
type Adapter struct{ HDU *int }

func (Adapter) ForEntry(index int) metadata.CapabilityProvider { return Adapter{HDU: &index} }
func (Adapter) Capabilities() metadata.Capabilities {
	return metadata.Capabilities{Format: "fits", CanRead: true, CanRewriteLosslessly: true, SupportsRawMetadata: true, SupportedStandards: []string{"FITS"},
		Fields: map[metadata.Field]metadata.FieldCapabilities{
			metadata.Title:        {Read: true, Set: true, Remove: true},
			metadata.Authors:      {Read: true, Set: true, Add: true, Remove: true, Multiple: true},
			metadata.Comments:     {Read: true, Set: true, Add: true, Remove: true, Multiple: true},
			metadata.CameraModel:  {Read: true, Set: true, Remove: true},
			metadata.ExposureTime: {Read: true, Set: true, Remove: true},
		}}.Describe()
}

func (a Adapter) Read(ctx context.Context, src io.Reader) (*metadata.Metadata, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if src == nil {
		return nil, io.ErrUnexpectedEOF
	}
	index := -1
	if a.HDU != nil {
		index = *a.HDU
		if index < 0 {
			return nil, fmt.Errorf("FITS: invalid HDU %d", index)
		}
	}
	var r io.Reader = streamio.WithContext(ctx, src)
	if seek, ok := src.(io.Seeker); ok {
		r = struct {
			io.Reader
			io.Seeker
		}{r, seek}
	}
	h, err := native.SelectHeader(r, index)
	if err != nil {
		return nil, err
	}
	m := &metadata.Metadata{Format: "fits"}
	fitsinfo.Apply(m, h.Info)
	add := func(i int, data []byte) {
		m.Native = append(m.Native, metadata.NativeBlock{Standard: "FITS", Name: fmt.Sprintf("HDU %d", i), Data: data})
	}
	if h.HDU > 0 {
		add(0, h.PrimaryRaw)
	}
	add(h.HDU, h.Raw)
	return m.WithDetails(), ctx.Err()
}
