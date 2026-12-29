package picsetgo

import (
	"fmt"
	"io"
	"mime"
	"reflect"
	"slices"
	"strings"
	"sync"
)

// ExportFormatInfo describes a registered encoder, independently of decoders.
// The first extension is the default file suffix; the first MIME type is used
// for data URLs. Capabilities describe encoder limits, not lossless-conversion
// guarantees (for example, GIF may quantize colors to a palette).
type ExportFormatInfo struct {
	FormatInfo
	SupportsAnimation    bool `json:"supportsAnimation"`
	SupportsTransparency bool `json:"supportsTransparency"`
	SupportsPartialAlpha bool `json:"supportsPartialAlpha"`
	// MaxBitDepth is the maximum number of bits per color channel, not bits
	// per pixel or palette index. Zero means unspecified.
	MaxBitDepth int `json:"maxBitDepth,omitempty"`
}

// Encoder writes one graphics format. Implementations must support concurrent
// calls, leave the writer open, and not mutate the image or options. FormatInfo
// is read once during registration. Encode receives nil options for defaults,
// or an encoder-specific options value, and must reject unsupported options
// with ErrInvalidEncodeOptions. A still export receives an image without Frames.
// Animation frames retain their source semantics (see Image and its metadata).
type Encoder interface {
	FormatInfo() ExportFormatInfo
	Encode(w io.Writer, img *Image, options any) error
}

type registeredEncoder struct {
	encoder Encoder
	info    ExportFormatInfo
}

var (
	encoderMu         sync.RWMutex
	encoders          map[string]registeredEncoder
	encoderExtensions map[string]string
	encoderNames      []string
)

// RegisterEncoder adds an encoder. Names and extensions are case insensitive;
// extensions are stored with a leading dot. Names, extensions and MIME types
// must be nonempty. Duplicate names or extensions return an error without
// changing the registry; existing encoders cannot be replaced. Packages may
// register in init and panic if registration fails. PNG, GIF and APNG are built in.
func RegisterEncoder(e Encoder) error {
	if nilInterface(e) {
		return fmt.Errorf("picsetgo: cannot register nil encoder")
	}
	info, err := validatedExportInfo(e.FormatInfo())
	if err != nil {
		return err
	}
	encoderMu.Lock()
	defer encoderMu.Unlock()
	if _, exists := encoders[info.Format]; exists {
		return fmt.Errorf("picsetgo: export format %q already registered", info.Format)
	}
	for _, ext := range info.Extensions {
		if name, exists := encoderExtensions[ext]; exists {
			return fmt.Errorf("picsetgo: export extension %q already registered by %q", ext, name)
		}
	}
	if encoders == nil {
		encoders = make(map[string]registeredEncoder)
		encoderExtensions = make(map[string]string)
	}
	encoders[info.Format] = registeredEncoder{encoder: e, info: info}
	for _, ext := range info.Extensions {
		encoderExtensions[ext] = info.Format
	}
	encoderNames = append(encoderNames, info.Format)
	return nil
}

// RegisteredExportFormats returns an independent snapshot in registration order.
func RegisteredExportFormats() []string {
	encoderMu.RLock()
	defer encoderMu.RUnlock()
	return append([]string{}, encoderNames...)
}

// RegisteredExportFormatInfos returns metadata snapshots in registration order.
// Editing the returned values or slices cannot change the registry.
func RegisteredExportFormatInfos() []ExportFormatInfo {
	encoderMu.RLock()
	defer encoderMu.RUnlock()
	infos := make([]ExportFormatInfo, 0, len(encoderNames))
	for _, name := range encoderNames {
		infos = append(infos, cloneExportInfo(encoders[name].info))
	}
	return infos
}

// ExportFormat looks up a format name, ignoring case and surrounding whitespace.
// Unknown names return an error wrapping ErrUnsupportedExportFormat.
func ExportFormat(format string) (ExportFormatInfo, error) {
	entry, err := lookupEncoder(format)
	if err != nil {
		return ExportFormatInfo{}, err
	}
	return cloneExportInfo(entry.info), nil
}

// ExportFormatByExtension looks up a suffix such as ".png" or "PNG", not a
// filename. Unknown extensions return an error wrapping ErrUnsupportedExportFormat.
func ExportFormatByExtension(extension string) (ExportFormatInfo, error) {
	ext := normalizeExtension(extension)
	encoderMu.RLock()
	defer encoderMu.RUnlock()
	name, ok := encoderExtensions[ext]
	if !ok {
		return ExportFormatInfo{}, fmt.Errorf("%w for extension %q", ErrUnsupportedExportFormat, extension)
	}
	return cloneExportInfo(encoders[name].info), nil
}

func lookupEncoder(format string) (registeredEncoder, error) {
	name := normalizeFormatName(format)
	encoderMu.RLock()
	entry, ok := encoders[name]
	encoderMu.RUnlock()
	if !ok {
		return registeredEncoder{}, fmt.Errorf("%w %q", ErrUnsupportedExportFormat, format)
	}
	return entry, nil
}

func cloneExportInfo(info ExportFormatInfo) ExportFormatInfo {
	info.Extensions = slices.Clone(info.Extensions)
	info.MimeTypes = slices.Clone(info.MimeTypes)
	return info
}

func normalizeFormatName(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}

func normalizeExtension(ext string) string {
	return "." + strings.TrimPrefix(normalizeFormatName(ext), ".")
}

func validExportName(name string) bool {
	if name == "" {
		return false
	}
	for _, c := range name {
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-' || c == '_' || c == '+') {
			return false
		}
	}
	return true
}

func validatedExportInfo(original ExportFormatInfo) (ExportFormatInfo, error) {
	info := cloneExportInfo(original)
	info.Format = normalizeFormatName(info.Format)
	if !validExportName(info.Format) {
		return info, fmt.Errorf("picsetgo: invalid export format name %q", info.Format)
	}
	if len(info.Extensions) == 0 || len(info.MimeTypes) == 0 {
		return info, fmt.Errorf("picsetgo: export format %q requires extensions and MIME types", info.Format)
	}
	seen := make(map[string]bool)
	for i, ext := range info.Extensions {
		ext = normalizeExtension(ext)
		if !validExportName(strings.TrimPrefix(ext, ".")) || seen[ext] {
			return info, fmt.Errorf("picsetgo: invalid or duplicate export extension %q", ext)
		}
		info.Extensions[i], seen[ext] = ext, true
	}
	for i, value := range info.MimeTypes {
		mediaType, params, err := mime.ParseMediaType(strings.TrimSpace(value))
		if err != nil || len(params) != 0 || strings.Count(mediaType, "/") != 1 || strings.Contains(mediaType, "*") {
			return info, fmt.Errorf("picsetgo: invalid export MIME type %q", value)
		}
		info.MimeTypes[i] = mediaType
	}
	if info.MaxBitDepth < 0 || info.SupportsPartialAlpha && !info.SupportsTransparency {
		return info, fmt.Errorf("picsetgo: inconsistent capabilities for export format %q", info.Format)
	}
	return info, nil
}

// Interfaces can hold typed nil pointers. Reject these before invoking methods.
func nilInterface(value any) bool {
	if value == nil {
		return true
	}
	v := reflect.ValueOf(value)
	switch v.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		return v.IsNil()
	default:
		return false
	}
}
