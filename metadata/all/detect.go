package all

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"strings"

	"github.com/rabenauge/picsetgo/internal/bmff"
	"github.com/rabenauge/picsetgo/internal/ctrtexture"
	"github.com/rabenauge/picsetgo/internal/fits"
	"github.com/rabenauge/picsetgo/internal/gxtexture"
	"github.com/rabenauge/picsetgo/internal/heif"
	"github.com/rabenauge/picsetgo/internal/jlsfile"
	"github.com/rabenauge/picsetgo/internal/nintex"
	"github.com/rabenauge/picsetgo/internal/pcxfile"
	"github.com/rabenauge/picsetgo/internal/pxrfile"
	"github.com/rabenauge/picsetgo/internal/sctfile"
	"github.com/rabenauge/picsetgo/internal/workbench"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/layered"
	"github.com/rabenauge/picsetgo/metadata/retro"
)

// Selected builds only need the RAW probe for camera RAW and TIFF.
var identifyRAW metadata.Detector

// An MPO build probes the MPF directory before falling back to JPEG.
var identifyMPO metadata.Detector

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
	// Check layout footers before interpreting arbitrary pixel bytes as file magic.
	if size > ctrtexture.FooterSize {
		var tail [ctrtexture.FooterSize]byte
		if _, err := src.ReadAt(tail[:], size-ctrtexture.FooterSize); err != nil {
			return "", err
		}
		if nintex.MatchBFLIM(tail[:]) {
			return "bflim", nil
		}
		if (size-ctrtexture.FooterSize)%32 == 0 && ctrtexture.MatchFooter(tail[:]) {
			return "bclim", nil
		}
	}
	var header [16]byte
	b := header[:min(size, 16)]
	if len(b) > 0 {
		if _, err := src.ReadAt(b, 0); err != nil {
			return "", err
		}
	}
	if fits.IsGzip(b) && fits.MatchGzip(io.NewSectionReader(src, 0, size)) {
		return "fits", nil
	}
	h := string(b)
	if strings.HasPrefix(h, "PK\x03\x04") {
		if format := layered.Detect(src, size); format != "" {
			return format, nil
		}
	}
	if strings.HasPrefix(h, "\xff\xd8\xff") && jlsfile.Probe(io.NewSectionReader(src, 0, size)) {
		return "jpegls", nil
	}
	if identifyMPO != nil && strings.HasPrefix(h, "\xff\xd8\xff") {
		return identifyMPO(ctx, src, size)
	}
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
	if len(b) >= 3 && b[0] == 'P' && strings.IndexByte("1234567FfHh", b[1]) >= 0 && strings.IndexByte(" \t\n\r\v\f", b[2]) >= 0 {
		return "netpbm", nil
	}
	if len(h) >= 12 {
		switch h[:4] {
		case "FOR4":
			if h[8:12] == "CIMG" {
				return "mayaiff", nil
			}
		case "FORM":
			switch h[8:12] {
			case "ILBM", "ACBM", "PBM ", "ANIM", "RGB8", "RGBN", "DEEP", "RGFX", "IMAG":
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
	if strings.HasPrefix(h, "\x89PNG\r\n\x1a\n") && workbench.MatchPNGAt(src, size) {
		return "amigaicon", nil
	}
	if len(b) >= 6 && (h[:4] == "\x00\x00\x01\x00" || h[:4] == "\x00\x00\x02\x00") && iconDirectory(src, size, int(binary.LittleEndian.Uint16(b[4:]))) {
		if b[2] == 2 {
			return "cur", nil
		}
		return "ico", nil
	}
	for _, sig := range signatures {
		if strings.HasPrefix(h, sig.magic) {
			return sig.format, nil
		}
	}
	if size >= 82 {
		var head [82]byte
		if _, err := src.ReadAt(head[:], 0); err != nil {
			return "", err
		}
		if sctfile.Match(head[:]) {
			return "sct", nil
		}
	}
	if len(b) >= 10 {
		switch h[:4] {
		case "GBIX", "GCIX", "PVRT":
			tag := b
			if h[:4] != "PVRT" {
				n := int64(binary.LittleEndian.Uint32(b[4:]))
				if n < 4 || n > size-18 {
					break
				}
				tag = make([]byte, 10)
				if _, err := src.ReadAt(tag, 8+n); err != nil {
					return "", err
				}
			}
			switch string(tag[:4]) {
			case "GVRT":
				return "gvr", nil
			case "XVRT":
				return "xvr", nil
			case "PVRT":
				if tag[9] >= 0x70 && tag[9] <= 0x7c {
					return "xvr", nil
				}
				if strings.IndexByte("\x01\x02\x03\x04\x05\x06\x07\x08\x09\x0b\x0d\x10\x11\x12", tag[9]) >= 0 {
					return "pvr", nil
				}
			}
		case "4\x00\x00\x00", "\x00\x00\x004":
			if size >= 52 {
				var tag [4]byte
				if _, err := src.ReadAt(tag[:], 44); err != nil {
					return "", err
				}
				if h[0] == 52 && string(tag[:]) == "PVR!" || h[0] == 0 && string(tag[:]) == "!RVP" {
					return "pvr", nil
				}
			}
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
	if size >= 44 && binary.BigEndian.Uint32(b) <= 10 {
		var head [20]byte
		if _, err := src.ReadAt(head[:], 0); err != nil {
			return "", err
		}
		if nintex.MatchTXTR(head[:], size) {
			return "txtr", nil
		}
	}
	if size >= 64 && b[0] <= 14 {
		var header [gxtexture.BTIHeaderSize]byte
		if _, err := src.ReadAt(header[:], 0); err != nil {
			return "", err
		}
		if gxtexture.MatchBTI(header[:], size) {
			return "bti", nil
		}
	}
	// Check size-based screen layouts only after stronger signatures.
	if format, err := retro.Detect(src, size, b); format != "" || err != nil {
		return format, err
	}
	return "", fmt.Errorf("%w: unrecognized metadata format", metadata.ErrUnsupported)
}

var signatures = []struct{ magic, format string }{
	{pcxfile.DCXMagic, "dcx"}, {pxrfile.Magic, "pxr"}, {fits.Magic, "fits"}, {"XISF0100", "xisf"}, {"LUCAM-RECORDER", "ser"},
	{"BM", "bmp"}, {"icns", "icns"}, {"\xe3\x10\x00\x01", "amigaicon"},
	{"\x89PNG\r\n\x1a\n", "png"}, {"\xff\xd8\xff", "jpeg"},
	{"II*\x00", "tiff"}, {"MM\x00*", "tiff"}, {"II+\x00", "tiff"}, {"MM\x00+", "tiff"},
	{"8BPS", "psd"}, {"GIF87a", "gif"}, {"GIF89a", "gif"},
	{"\x76\x2f\x31\x01", "openexr"}, {"#?RADIANCE", "radiance"}, {"#?RGBE", "radiance"}, {"#?AUTOPANO", "radiance"},
	{nintex.GTXMagic, "gtx"}, {nintex.XTXMagic, "xtx"},
	{"GXT\x00", "gxt"}, {"CTPK", "ctpk"}, {"GNF ", "gnf"}, {"BNTX", "bntx"}, {"\x13\xab\xa1\x5c", "astc"}, {"sB\x13\x00\x4d\x00", "basis"},
	{"BLP1", "blp"}, {"BLP2", "blp"}, {"MIG.00.1", "gim"}, {".GIM1.00", "gim"},
	{"GVRT", "gvr"}, {"XVRT", "xvr"}, {"PKM 10", "pkm"}, {"PKM 20", "pkm"},
	{"PVR\x03", "pvr"}, {"\x03RVP", "pvr"}, {"TEX0", "tex0"}, {"TIM2", "tim2"},
	{"\x10\x00\x00\x00", "tim"}, {"\x00\x20\xaf\x30", "tpl"}, {"VTF\x00", "vtf"},
	{"DDS ", "dds"}, {"\xabKTX 11\xbb\r\n\x1a\n", "ktx1"}, {"\xabKTX 20\xbb\r\n\x1a\n", "ktx2"},
	{"\xff\x0a", "jpegxl"}, {"\x00\x00\x00\x0cJXL \r\n\x87\n", "jpegxl"},
	{"\x00\x00\x00\x0cjP  \r\n\x87\n", "jp2"}, {"\xff\x4f\xff\x51", "j2k"},
	{"II\xbc\x00", "jpegxr"}, {"II\xbc\x01", "jpegxr"},
}

// A common TGA prefix also matches CUR. Check the directory and an image
// signature without loading the complete icon family or the pixel data.
func iconDirectory(src io.ReaderAt, size int64, count int) bool {
	end := int64(6 + count*16)
	if count == 0 || end > size {
		return false
	}
	entries := make([]byte, count*16)
	if _, err := src.ReadAt(entries, 6); err != nil {
		return false
	}
	for i := range count {
		e := entries[i*16:]
		n := int64(binary.LittleEndian.Uint32(e[8:]))
		off := int64(binary.LittleEndian.Uint32(e[12:]))
		if off < end || n < 8 || n > size-off {
			continue
		}
		var header [8]byte
		if _, err := src.ReadAt(header[:], off); err != nil {
			continue
		}
		if string(header[:]) == "\x89PNG\r\n\x1a\n" {
			return true
		}
		switch binary.LittleEndian.Uint32(header[:]) {
		case 12, 40, 52, 56, 108, 124:
			return true
		}
	}
	return false
}
