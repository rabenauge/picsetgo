package fits

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	native "github.com/rabenauge/picsetgo/internal/fits"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/fitsinfo"
	"github.com/rabenauge/picsetgo/metadata/internal/streamio"
)

var keys = map[metadata.Field]string{metadata.Title: "OBJECT", metadata.Authors: "AUTHOR", metadata.Comments: "COMMENT", metadata.CameraModel: "INSTRUME", metadata.ExposureTime: "EXPTIME"}

func card(field metadata.Field, v string) (string, error) {
	if field == metadata.ExposureTime {
		seconds, ok := metadata.Number(v)
		if !ok || seconds < 0 {
			return "", fmt.Errorf("%w: invalid exposure", metadata.ErrInvalidPatch)
		}
		return fmt.Sprintf("%-80s", fmt.Sprintf("EXPTIME = %20s", strconv.FormatFloat(seconds, 'G', -1, 64))), nil
	}
	s, err := native.TextCard(keys[field], v)
	if err != nil {
		return "", fmt.Errorf("%w: %v", metadata.ErrInvalidPatch, err)
	}
	return s, nil
}

func (a Adapter) ValidatePatch(p metadata.Patch) error {
	if err := a.Capabilities().Validate(p); err != nil {
		return err
	}
	n := 0
	for _, c := range p {
		for _, v := range c.Values {
			n++
			if n > 8<<20/80 {
				return metadata.ErrInvalidPatch
			}
			if _, err := card(c.Field, v); err != nil {
				return err
			}
		}
	}
	return nil
}

// Rewrite replaces the requested cards in one header, copying all data units verbatim.
func (a Adapter) Rewrite(ctx context.Context, src io.Reader, dst io.Writer, p metadata.Patch) error {
	if err := a.ValidatePatch(p); err != nil {
		return err
	}
	b, err := streamio.ReadAll(ctx, src)
	if err != nil {
		return err
	}
	if native.IsGzip(b) {
		return fmt.Errorf("%w: edit unwrapped FITS files only", metadata.ErrUnsupported)
	}
	idx := -1
	if a.HDU != nil {
		idx = *a.HDU
		if idx < 0 {
			return metadata.ErrInvalidPatch
		}
	}
	h, err := native.Select(bytes.NewReader(b), idx)
	if err != nil {
		return err
	}
	if h.Offset+h.Size > len(b) {
		return io.ErrUnexpectedEOF
	}
	var m metadata.Metadata
	fitsinfo.Apply(&m, h.Info)
	fields, err := a.Capabilities().Apply(m.Fields, p)
	if err != nil {
		return err
	}
	changed := map[string]bool{}
	for _, c := range p {
		if !slices.Equal(m.Fields[c.Field], fields[c.Field]) || c.Op == metadata.Remove && len(h.Keywords[keys[c.Field]]) != 0 {
			changed[keys[c.Field]] = true
		}
	}
	if len(changed) == 0 {
		return streamio.Write(ctx, dst, b)
	}
	if len(h.Keywords["CHECKSUM"])+len(h.Keywords["ZHECKSUM"]) != 0 || h.Value("ZIMAGE") == "T" {
		return fmt.Errorf("%w: checksummed or tiled FITS header", metadata.ErrUnsupported)
	}
	var cards []byte
	for i := 0; i < len(h.Raw); i += 80 {
		key := strings.TrimSpace(string(h.Raw[i : i+8]))
		if key == "END" {
			break
		}
		if changed[key] {
			if strings.HasSuffix(h.Value(key), "&") && len(h.Keywords["CONTINUE"]) != 0 {
				return metadata.ErrUnsupported
			}
			continue
		}
		cards = append(cards, h.Raw[i:i+80]...)
	}
	for _, c := range p {
		key := keys[c.Field]
		if !changed[key] {
			continue
		}
		delete(changed, key)
		for _, v := range fields[c.Field] {
			s, err := card(c.Field, v)
			if err != nil {
				return err
			}
			cards = append(cards, s...)
		}
	}
	header, err := native.FinishHeader(cards)
	if err != nil {
		return err
	}
	if len(header)-len(h.Raw) > imagelimit.MaxBytes-len(b) {
		return imagelimit.ErrInputTooLarge
	}
	for _, part := range [][]byte{b[:h.Offset-len(h.Raw)], header, b[h.Offset:]} {
		if err := streamio.Write(ctx, dst, part); err != nil {
			return err
		}
	}
	return nil
}
