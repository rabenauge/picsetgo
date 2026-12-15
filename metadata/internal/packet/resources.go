package packet

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"

	"github.com/rabenauge/picsetgo/internal/photoshopresource"
	"github.com/rabenauge/picsetgo/metadata"
)

// SanitizeResources processes each Photoshop resource independently, even
// when several resources share an ID. A nil EXIF handler prevents recursion.
func SanitizeResources(ctx context.Context, data []byte, p metadata.Privacy, exif func(context.Context, []byte, metadata.Privacy) ([]byte, error)) ([]byte, error) {
	const limit = 16 << 20
	var out []byte
	for count := 0; len(data) > 0; count++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if count >= 65536 {
			return nil, fmt.Errorf("%w: too many Photoshop resources", metadata.ErrUnsupported)
		}
		r := bytes.NewReader(data)
		sig, id, n, err := photoshopresource.Header(r)
		if err != nil {
			return nil, err
		}
		if n+n%2 > int64(r.Len()) {
			return nil, fmt.Errorf("truncated Photoshop resource %d", id)
		}
		start := len(data) - r.Len()
		end := start + int(n)
		raw := data[:end+int(n%2)]
		data = data[len(raw):]
		if sig != "8BIM" {
			if !p.Removes(metadata.StripMetadata) {
				out = append(out, raw...)
			}
			continue
		}
		value := raw[start:end]
		switch id {
		case 1028:
			value, err = SanitizeIIM(value, p, limit)
		case 1060:
			value, err = SanitizeXMP(value, p, limit)
		case 1058, 1059:
			if p.Removes(metadata.StripMetadata) && p&metadata.KeepCopyright == 0 {
				continue
			}
			if exif == nil {
				return nil, fmt.Errorf("%w: recursive Photoshop EXIF", metadata.ErrUnsupported)
			}
			value, err = exif(ctx, value, p)
		case 1033, 1036:
			if p.Removes(metadata.RemoveThumbnails) {
				continue
			}
		case 1061:
			// Discard the optional digest if any IIM dataset can change.
			if p.Removes(metadata.RemovePersonalData | metadata.RemoveGPS | metadata.RemoveThumbnails) {
				continue
			}
		case 1008, 1020:
			if p.Removes(metadata.RemoveComments) {
				continue
			}
		case 1034, 1035, 1051, 1054: // copyright indicator and URLs
			if p.Removes(metadata.RemovePersonalData) {
				continue
			}
		case 1006, 1007, 1018, 1019, 1022, 1024, 1026, 1037, 1039, 1041, 1042, 1043, 1044, 1045, 1046, 1047, 1049, 1053, 1057, 1064, 1065, 1066, 1067, 1069, 1070, 1072, 1075, 1077, 1078:
			// Channel, layer, rendering, composite and animation resources.
		case 1052:
			if p.Removes(metadata.RemoveHistory) {
				continue
			}
		default:
			if p.Removes(metadata.StripMetadata) {
				continue
			}
		}
		if err != nil {
			return nil, err
		}
		if value == nil {
			continue
		}
		if bytes.Equal(value, raw[start:end]) {
			out = append(out, raw...)
			continue
		}
		out = append(out, raw[:start-4]...)
		out = binary.BigEndian.AppendUint32(out, uint32(len(value)))
		out = append(out, value...)
		if len(value)%2 != 0 {
			out = append(out, 0)
		}
	}
	return out, nil
}
