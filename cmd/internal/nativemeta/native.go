// Package nativemeta shares validation for format-specific metadata commands.
package nativemeta

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"

	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/texture"
)

func decode(data []byte, patch any) error {
	if len(data) > metadata.MaxSidecarBytes {
		return fmt.Errorf("%w: oversized native patch", metadata.ErrInvalidPatch)
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(patch); err != nil {
		return err
	}
	if dec.Decode(new(any)) != io.EOF {
		return fmt.Errorf("%w: expected one native patch", metadata.ErrInvalidPatch)
	}
	return nil
}

// Rewrite validates a format-specific JSON patch before writing any bytes.
func Rewrite(ctx context.Context, key string, src io.Reader, dst io.Writer, data []byte) error {
	switch key {
	case "pvr":
		var changes []texture.PVRChange
		if err := decode(data, &changes); err != nil {
			return err
		}
		if len(changes) == 0 {
			return fmt.Errorf("%w: empty PVR changes", metadata.ErrInvalidPatch)
		}
		return texture.RewritePVRBlocks(ctx, src, dst, changes)
	default:
		return fmt.Errorf("%w: no native patch for %s", metadata.ErrUnsupported, key)
	}
}
