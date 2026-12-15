// Package all builds a metadata registry with content detection. Call
// [NewRegistry] to get an independent registry. An empty format key on a file
// operation requests [Detect]. Streams and legacy TGA files without a footer
// require an explicit key.
//
// A full build supports ani, avif, cameraraw, dds, gif, heic, heif, iff, j2k,
// jp2, jpeg, jpegxl, jpegxr, ktx1, ktx2, openexr, png, psd, radiance, tga,
// tiff and webp. The cameraraw and j2k adapters are read-only. Selective
// builds may include fewer adapters. Use the registry's Formats and
// Capabilities methods to discover available operations.
package all

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/rabenauge/picsetgo/internal/bmff"
	"github.com/rabenauge/picsetgo/internal/heif"
	"github.com/rabenauge/picsetgo/metadata"
)

// Selected builds only need the RAW probe for camera RAW and TIFF.
var identifyRAW metadata.Detector

// NewRegistry registers the default adapters and enables Detect for file operations.
func NewRegistry() (*metadata.Registry, error) {
	r := metadata.NewRegistry(Detect)
	for _, a := range adapters {
		if err := r.Register(a); err != nil {
			return nil, err
		}
	}
	return r, nil
}

// Detect chooses a registry key by content. The adapter still has to validate
// the input. Legacy TGA without a footer requires an explicit format.
func Detect(ctx context.Context, src io.ReaderAt, size int64) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if src == nil || size < 0 {
		return "", fmt.Errorf("metadata: invalid detection input")
	}
	var header [16]byte
	b := header[:min(size, 16)]
	if len(b) > 0 {
		if _, err := src.ReadAt(b, 0); err != nil {
			return "", err
		}
	}
	h := string(b)
	if identifyRAW != nil && (strings.HasPrefix(h, "II") || strings.HasPrefix(h, "MM") || strings.HasPrefix(h, "FUJI") || len(h) >= 8 && h[4:8] == "ftyp") {
		family, err := identifyRAW(ctx, src, size)
		if err != nil {
			return "", err
		}
		if family != "" {
			return "cameraraw", nil
		}
	}
	if len(h) >= 8 && h[4:8] == "ftyp" {
		start, n, err := bmff.Header(b, uint64(size))
		if err == nil && n >= start+8 && n%4 == 0 && n <= 1<<20 {
			box := make([]byte, n)
			if _, err := src.ReadAt(box, 0); err != nil {
				return "", err
			}
			if brand, _ := heif.MetadataFormat(box, box[start:]); brand != "" {
				return brand, nil
			}
		}
	}
	if len(h) >= 12 {
		switch h[:4] {
		case "FORM":
			switch h[8:12] {
			case "ILBM", "ACBM", "PBM ", "ANIM":
				return "iff", nil
			}
		case "RIFF":
			if h[8:12] == "ACON" {
				return "ani", nil
			}
			if h[8:12] == "WEBP" {
				return "webp", nil
			}
		}
	}
	for _, sig := range signatures {
		if strings.HasPrefix(h, sig.magic) {
			return sig.format, nil
		}
	}
	const footer = "TRUEVISION-XFILE.\x00"
	if size >= 18+26 {
		var tail [len(footer)]byte
		if _, err := src.ReadAt(tail[:], size-int64(len(tail))); err != nil {
			return "", err
		}
		if string(tail[:]) == footer {
			return "tga", nil
		}
	}
	return "", fmt.Errorf("%w: unrecognized metadata format", metadata.ErrUnsupported)
}

var signatures = []struct{ magic, format string }{
	{"\x89PNG\r\n\x1a\n", "png"}, {"\xff\xd8\xff", "jpeg"},
	{"II*\x00", "tiff"}, {"MM\x00*", "tiff"}, {"II+\x00", "tiff"}, {"MM\x00+", "tiff"},
	{"8BPS", "psd"}, {"GIF87a", "gif"}, {"GIF89a", "gif"},
	{"\x76\x2f\x31\x01", "openexr"}, {"#?RADIANCE", "radiance"}, {"#?RGBE", "radiance"}, {"#?AUTOPANO", "radiance"},
	{"DDS ", "dds"}, {"\xabKTX 11\xbb\r\n\x1a\n", "ktx1"}, {"\xabKTX 20\xbb\r\n\x1a\n", "ktx2"},
	{"\xff\x0a", "jpegxl"}, {"\x00\x00\x00\x0cJXL \r\n\x87\n", "jpegxl"},
	{"\x00\x00\x00\x0cjP  \r\n\x87\n", "jp2"}, {"\xff\x4f\xff\x51", "j2k"},
	{"II\xbc\x00", "jpegxr"}, {"II\xbc\x01", "jpegxr"},
}
