package jpeg

import (
	"bytes"
	"context"
	"fmt"
	"io"

	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/packet"
	"github.com/rabenauge/picsetgo/metadata/internal/streamio"
	"github.com/rabenauge/picsetgo/metadata/tiff"
)

// Sanitize filters every matching marker, including between progressive
// scans. Scan bytes and color interpretation markers pass through unchanged.
func (Adapter) Sanitize(ctx context.Context, src io.Reader, dst io.Writer, p metadata.Privacy) error {
	if err := p.Validate(); err != nil {
		return err
	}
	data, err := streamio.ReadAll(ctx, src)
	if err != nil {
		return err
	}
	d, err := parseJPEG(ctx, data)
	if err != nil {
		return err
	}
	if d.multiPicture {
		return d.writeUltraHDR(ctx, dst, data, nil, p)
	}
	edits, err := d.privacyEdits(ctx, p, false)
	if err != nil {
		return err
	}
	if p.Removes(metadata.StripMetadata) {
		data = data[:d.end]
	}
	return d.writeEdits(ctx, dst, data, edits)
}

func (d *document) privacyEdits(ctx context.Context, p metadata.Privacy, gain bool) ([]replacement, error) {
	if d.extended && (!p.Removes(metadata.StripMetadata) || p&metadata.KeepCopyright != 0) {
		return nil, fmt.Errorf("%w: extended XMP", metadata.ErrUnsupported)
	}
	var edits []replacement
	size := 0
	for _, s := range d.segments {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if gain && (s.kind == "MPF" || s.kind == "ISO 21496-1" || s.gainXMP()) {
			continue
		}
		value, err := filterSegment(ctx, s, p)
		if err != nil {
			return nil, err
		}
		size += len(value)
		if size > maxNativeBytes {
			return nil, fmt.Errorf("%w: JPEG metadata limit", metadata.ErrUnsupported)
		}
		if value != nil && bytes.Equal(value, s.payload) {
			continue
		}
		var next []byte
		if value != nil {
			next, err = encodeSegment(s.id, value)
			if err != nil {
				return nil, err
			}
		}
		change := replacement{start: s.start, end: s.end, data: next}
		if next == nil {
			change.markerDelta = -1
		}
		edits = append(edits, change)
	}
	return edits, nil
}

func filterSegment(ctx context.Context, s segment, p metadata.Privacy) ([]byte, error) {
	b := s.payload
	var prefix string
	var value []byte
	var err error
	switch s.kind {
	case "EXIF":
		prefix = exifID
		value, err = tiff.SanitizeEXIF(ctx, b[len(prefix):], p)
	case "XMP":
		prefix = xmpHeader
		value, err = packet.SanitizeXMP(b[len(prefix):], p, appPayloadLimit-len(prefix))
	case "IPTC":
		prefix = photoshopID
		value, err = packet.SanitizeResources(ctx, b[len(prefix):], p, tiff.SanitizeEXIF)
	case "COM":
		if p.Removes(metadata.RemoveComments) {
			return nil, nil
		}
		return b, nil
	default:
		switch {
		case s.id == 0xe0 && bytes.HasPrefix(b, []byte("JFIF\x00")) && len(b) >= 14:
			if p.Removes(metadata.RemoveThumbnails) {
				v := bytes.Clone(b[:14])
				v[12], v[13] = 0, 0
				if p.Removes(metadata.StripMetadata) {
					copy(v[7:], []byte{0, 0, 1, 0, 1})
				}
				return v, nil
			}
		case s.id == 0xe0 && bytes.HasPrefix(b, []byte("JFXX\x00")) && p.Removes(metadata.RemoveThumbnails):
			return nil, nil
		case s.id == 0xee && bytes.HasPrefix(b, []byte("Adobe")), s.id == 0xe2 && bytes.HasPrefix(b, []byte("ICC_PROFILE\x00")):
			return b, nil
		case p.Removes(metadata.StripMetadata):
			return nil, nil
		}
		return b, nil
	}
	if err != nil || len(value) == 0 {
		return nil, err
	}
	return append([]byte(prefix), value...), nil
}
