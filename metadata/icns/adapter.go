// Package icns inspects Apple icon families in the same order as the collection API.
package icns

import (
	"bytes"
	"context"
	"fmt"
	"io"

	"github.com/rabenauge/picsetgo/internal/icnsfile"
	"github.com/rabenauge/picsetgo/internal/jpeg2000"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/iconinfo"
	"github.com/rabenauge/picsetgo/metadata/internal/streamio"
)

// Adapter selects a zero-based rendition, largest first.
type Adapter struct{ Entry int }

func (a Adapter) ForEntry(index int) metadata.CapabilityProvider {
	a.Entry = index
	return a
}

func (Adapter) Capabilities() metadata.Capabilities {
	return metadata.Capabilities{Format: "icns", CanRead: true, SupportsRawMetadata: true, SupportedStandards: []string{"ICNS", "PNG", "JPEG 2000"}}.Describe()
}

func (a Adapter) Read(ctx context.Context, src io.Reader) (*metadata.Metadata, error) {
	b, err := streamio.ReadAll(ctx, src)
	if err != nil {
		return nil, err
	}
	icons, masks, err := icnsfile.Inspect(b)
	if len(icons) == 0 {
		return nil, err
	}
	m := &metadata.Metadata{Format: "icns", PageIndex: new(a.Entry)}
	if err != nil {
		m.Warnings = append(m.Warnings, err.Error())
	}
	for _, e := range icons {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if e.Width == 0 || e.Height == 0 {
			break
		}
		kind := "icns"
		switch e.Encoding {
		case icnsfile.EmbeddedPNG:
			kind = "png"
		case icnsfile.EmbeddedJP2:
			kind = "jp2"
			if bytes.HasPrefix(e.Data, []byte(jpeg2000.J2KSignature)) {
				kind = "j2k"
			}
		}
		m.Previews = append(m.Previews, metadata.PreviewInfo{Type: metadata.PreviewIcon, Format: kind, Source: e.Kind, Width: e.Width, Height: e.Height, Offset: new(int64(e.Offset)), Size: int64(len(e.Data))})
	}
	m.PageCount = len(m.Previews)
	if a.Entry < 0 || a.Entry >= m.PageCount {
		return nil, fmt.Errorf("%w: ICNS entry %d", metadata.ErrUnsupported, a.Entry)
	}
	e := icons[a.Entry]
	m.Width, m.Height, m.Variant = e.Width, e.Height, e.Kind
	t := &metadata.TechnicalMetadata{Lossless: new(true), Compression: "None"}
	mask8, mask1 := masks.Alpha(e.Width, e.Height)
	if mask8 != nil || mask1 != nil {
		t.HasAlpha, t.AlphaMode = new(true), "Mask"
	} else {
		t.HasAlpha = new(false)
	}
	switch e.Encoding {
	case icnsfile.EmbeddedPNG:
		t, _, _, err = iconinfo.PNG(e.Data)
		if err != nil {
			return nil, err
		}
	case icnsfile.EmbeddedJP2:
		n := e.JP2.Components
		t = &metadata.TechnicalMetadata{Compression: "JPEG 2000", HasAlpha: new(n == 2 || n == 4), ColorModel: [...]string{"", "Gray", "GrayAlpha", "RGB", "RGBA"}[n]}
		if e.JP2.YCbCr {
			t.ColorModel = "YCbCr"
		}
		t.SetChannels(n, e.JP2.BitDepth)
	case icnsfile.CompressedARGB:
		t.SetChannels(4, 8)
		t.ColorModel, t.Compression, t.HasAlpha, t.AlphaMode = "RGBA", "RLE", new(true), "Straight"
	case icnsfile.LegacyRGB:
		t.SetChannels(3, 8)
		t.ColorModel = "RGB"
		if len(e.Data) == 4*e.Width*e.Height {
			t.BitsPerPixel = 32
		} else {
			// A full RGB plane can also be the same size as compressed data.
			t.Compression = ""
			if len(e.Data) != 3*e.Width*e.Height && !(e.Kind == "it32" && len(e.Data) == 4+3*e.Width*e.Height) {
				t.Compression = "RLE"
			}
		}
	default:
		depth := 1
		if e.Encoding == icnsfile.Indexed4 {
			depth = 4
		} else if e.Encoding == icnsfile.Indexed8 {
			depth = 8
		}
		t.SetChannels(1, depth)
		t.ColorModel, t.PaletteSize = "Indexed", 1<<depth
	}
	t.FileSize, t.MIMEType, t.ByteOrder = int64(len(b)), "image/x-icns", "big"
	m.Technical = t
	m.Native = []metadata.NativeBlock{{Standard: "ICNS", Name: e.Kind, Data: bytes.Clone(b[e.Offset-8 : e.Offset])}}
	return m.WithDetails(), ctx.Err()
}
