package psd

import (
	"context"
	"encoding/binary"
	"io"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/packet"
	"github.com/rabenauge/picsetgo/metadata/internal/streamio"
	"github.com/rabenauge/picsetgo/metadata/tiff"
)

// Sanitize filters document resources while preserving layers and composite.
func (Adapter) Sanitize(ctx context.Context, src io.Reader, dst io.Writer, p metadata.Privacy) error {
	if err := p.Validate(); err != nil {
		return err
	}
	data, err := streamio.ReadAll(ctx, src)
	if err != nil {
		return err
	}
	d, err := parseDocument(ctx, data)
	if err != nil {
		return err
	}
	raw := data[len(d.before)+4 : len(data)-len(d.after)]
	body, err := packet.SanitizeResources(ctx, raw, p, tiff.SanitizeEXIF)
	if err != nil {
		return err
	}
	if len(body) > imagelimit.MaxBytes-(len(data)-len(raw)) {
		return imagelimit.ErrInputTooLarge
	}
	for _, part := range [][]byte{d.before, binary.BigEndian.AppendUint32(nil, uint32(len(body))), body, d.after} {
		if err := streamio.Write(ctx, dst, part); err != nil {
			return err
		}
	}
	return nil
}
