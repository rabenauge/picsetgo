package png

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"io"
	"strings"

	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/packet"
	"github.com/rabenauge/picsetgo/metadata/internal/streamio"
	"github.com/rabenauge/picsetgo/metadata/tiff"
)

// Sanitize examines text by keyword, including localized and compressed
// variants excluded from the normalized text view. IDAT and fdAT stay intact.
func (Adapter) Sanitize(ctx context.Context, src io.Reader, dst io.Writer, p metadata.Privacy) error {
	if err := p.Validate(); err != nil {
		return err
	}
	data, err := streamio.ReadAll(ctx, src)
	if err != nil {
		return err
	}
	if _, err := parse(ctx, data, false); err != nil {
		return err
	}
	var out bytes.Buffer
	out.WriteString(signature)
	for pos := 8; pos < len(data); {
		if err := ctx.Err(); err != nil {
			return err
		}
		end := pos + 12 + int(binary.BigEndian.Uint32(data[pos:]))
		raw := data[pos:end]
		pos = end
		kind := string(raw[4:8])
		b := raw[8 : len(raw)-4]
		var value []byte
		switch kind {
		case "eXIf":
			value, err = tiff.SanitizeEXIF(ctx, b, p)
		case "tEXt", "iTXt", "zTXt":
			key, _, _ := bytes.Cut(b, []byte{0})
			keyword := strings.ToLower(string(key))
			switch {
			case keyword == "xml:com.adobe.xmp":
				if p.Removes(metadata.StripMetadata) && p&metadata.KeepCopyright == 0 {
					continue
				}
				text, parseErr := readText(kind, b, maxTextBytes, true)
				if parseErr != nil {
					return parseErr
				}
				value, err = packet.SanitizeXMP([]byte(text.value), p, maxTextBytes)
				if len(value) > 0 {
					kind = "iTXt"
					value = append([]byte("XML:com.adobe.xmp\x00\x00\x00\x00\x00"), value...)
				}
			case strings.HasPrefix(keyword, "raw profile type "):
				if p.Removes(metadata.StripMetadata) && p&metadata.KeepCopyright == 0 {
					continue
				}
				return fmt.Errorf("%w: opaque PNG raw profile", metadata.ErrUnsupported)
			case keyword == "copyright" && p&metadata.KeepCopyright != 0:
				out.Write(raw)
				continue
			case p.Removes(metadata.StripMetadata) || packet.PrivateName(keyword, p):
				continue
			default:
				out.Write(raw)
				continue
			}
		case "IHDR", "PLTE", "IDAT", "IEND", "acTL", "fcTL", "fdAT", "tRNS", "bKGD", "gAMA", "cHRM", "iCCP", "sRGB", "sBIT", "cICP", "mDCV", "cLLI":
			out.Write(raw)
			continue
		default:
			if !p.Removes(metadata.StripMetadata) && !(kind == "tIME" && p.Removes(metadata.RemoveHistory)) {
				out.Write(raw)
			}
			continue
		}
		if err != nil {
			return err
		}
		if len(value) == 0 {
			continue
		}
		out.Write(binary.BigEndian.AppendUint32(nil, uint32(len(value))))
		start := out.Len()
		out.WriteString(kind)
		out.Write(value)
		out.Write(binary.BigEndian.AppendUint32(nil, crc32.ChecksumIEEE(out.Bytes()[start:])))
	}
	if _, err := parse(ctx, out.Bytes(), false); err != nil {
		return err
	}
	return streamio.Write(ctx, dst, out.Bytes())
}
