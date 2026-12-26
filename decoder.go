package picsetgo

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"sync"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

// ErrInputTooLarge indicates that the encoded input exceeds 512 MiB.
var ErrInputTooLarge = imagelimit.ErrInputTooLarge

// Decoder identifies and decodes one graphics format. A decoder with an
// optional backend may implement CanDecode() bool to report build availability
// in [CodecCapabilities]. The default is true.
type Decoder interface {
	Format() string
	Match(data []byte) bool
	Decode(data []byte) (*Image, error)
}

// SignatureMatcher optionally identifies a format by an unambiguous signature.
// Decode checks these matches before ordinary Match heuristics. Registration
// order breaks ties, apart from footer signatures and jointly opted-in
// container specializations.
// A recognized decoding error never falls through.
// Implementations should only return true for their format's file signature.
type SignatureMatcher interface {
	MatchSignature(data []byte) bool
}

// StructureMatcher optionally identifies formats without an unambiguous
// signature by validating the complete file layout. Decode checks these
// matches after signatures and before ordinary Match heuristics.
type StructureMatcher interface {
	MatchStructure(data []byte) bool
}

// FormatInfo is a machine-readable description of one registered decoder.
type FormatInfo struct {
	Format      string   `json:"format"`
	Description string   `json:"description,omitempty"`
	Extensions  []string `json:"extensions,omitempty"`
	MimeTypes   []string `json:"mimeTypes,omitempty"`
}

// FormatDescriber can be implemented by decoders that expose structured format
// metadata for APIs, CLIs, and frontends.
type FormatDescriber interface {
	FormatInfo() FormatInfo
}

// DecodeError reports that a decoder recognized the input format but could not
// decode its contents. The input may be damaged, non-standard, or an
// unsupported variant of the recognized format.
type DecodeError struct {
	Format string
	Err    error
}

func (e *DecodeError) Error() string {
	return fmt.Sprintf("decode %s: recognized input could not be decoded; file may be corrupt, non-standard, or use an unsupported variant: %v", e.Format, e.Err)
}

func (e *DecodeError) Unwrap() error { return e.Err }

var (
	mu       sync.RWMutex
	decoders []Decoder
)

// Register adds a decoder. Format packages normally call this from init().
func Register(d Decoder) {
	if d == nil {
		panic("picsetgo: Register called with nil decoder")
	}
	mu.Lock()
	defer mu.Unlock()
	decoders = append(decoders, d)
}

// RegisteredFormats returns the format names currently known to the registry.
func RegisteredFormats() []string {
	mu.RLock()
	defer mu.RUnlock()
	out := make([]string, 0, len(decoders))
	for _, d := range decoders {
		out = append(out, d.Format())
	}
	return out
}

// RegisteredFormatInfos returns machine-readable descriptions for all currently
// registered decoders. Decoders without explicit metadata still appear with
// their format name.
func RegisteredFormatInfos() []FormatInfo {
	registered := registeredDecoders()
	out := make([]FormatInfo, 0, len(registered))
	for _, d := range registered {
		out = append(out, decoderFormatInfo(d))
	}
	return out
}

func decoderFormatInfo(d Decoder) FormatInfo {
	var info FormatInfo
	if describer, ok := d.(FormatDescriber); ok {
		info = describer.FormatInfo()
		info.Extensions = slices.Clone(info.Extensions)
		info.MimeTypes = slices.Clone(info.MimeTypes)
	}
	if info.Format == "" {
		info.Format = d.Format()
	}
	return info
}

// Decode detects the source format and decodes it.
func Decode(data []byte) (*Image, error) {
	if len(data) > imagelimit.MaxBytes {
		return nil, imagelimit.ErrInputTooLarge
	}
	return decodeBytes(data, registeredDecoders())
}

type paletteDecoder interface {
	SignatureMatcher
	DecodeWithPalette(texture, palette []byte) (*Image, error)
}

// DecodeWithPalette decodes a texture with a separate palette file. The
// texture signature selects the registered decoder, which validates the
// supplied palette against the texture. Both arguments contain complete files.
func DecodeWithPalette(texture, palette []byte) (*Image, error) {
	if len(texture) > imagelimit.MaxBytes || len(palette) > imagelimit.MaxBytes-len(texture) {
		return nil, ErrInputTooLarge
	}
	d := signatureDecoder(texture, registeredDecoders())
	if d == nil {
		return nil, errors.New("unknown or unsupported texture signature")
	}
	paired, ok := d.(paletteDecoder)
	if !ok {
		return nil, fmt.Errorf("%s does not accept a companion palette", d.Format())
	}
	img, err := paired.DecodeWithPalette(texture, palette)
	return readerDecodeResult(d, img, err)
}

// DecodeBySignature decodes a registered format's signature match. It returns
// nil, nil when nothing matches, allowing callers to try their own decoder.
func DecodeBySignature(data []byte) (*Image, error) {
	if len(data) > imagelimit.MaxBytes {
		return nil, imagelimit.ErrInputTooLarge
	}
	selected := signatureDecoder(data, registeredDecoders())
	if selected == nil {
		return nil, nil
	}
	return decodeWith(selected, data)
}

func registeredDecoders() []Decoder {
	mu.RLock()
	defer mu.RUnlock()
	return append([]Decoder(nil), decoders...)
}

// Both decoders must opt in before a more specific container can precede
// its general signature. Other registered formats keep their priority.
func specializations(base Decoder, later []Decoder) []Decoder {
	parent, ok := base.(interface{ AllowsSpecialization() bool })
	if !ok || !parent.AllowsSpecialization() {
		return nil
	}
	var matches []Decoder
	for _, d := range later {
		if s, ok := d.(interface{ SpecializesFormat() string }); ok && s.SpecializesFormat() == base.Format() {
			matches = append(matches, d)
		}
	}
	return matches
}

func signatureDecoder(data []byte, registered []Decoder) Decoder {
	// A layout image starts with arbitrary pixel data, which can spell a
	// different format's signature. Prefer a confirmed footer in a full file.
	for _, d := range registered {
		if f, ok := d.(interface{ MatchFooterSignature([]byte) bool }); ok && f.MatchFooterSignature(data) {
			return d
		}
	}
	for i, d := range registered {
		if signature, ok := d.(SignatureMatcher); ok && signature.MatchSignature(data) {
			for _, child := range specializations(d, registered[i+1:]) {
				if sig, ok := child.(SignatureMatcher); ok && sig.MatchSignature(data) {
					return child
				}
			}
			return d
		}
	}
	return nil
}

func decodeBytes(data []byte, registered []Decoder) (*Image, error) {
	if d := selectDecoder(data, registered); d != nil {
		return decodeWith(d, data)
	}
	return nil, errors.New("unknown or unsupported image format")
}

func selectDecoder(data []byte, registered []Decoder) Decoder {
	if selected := signatureDecoder(data, registered); selected != nil {
		return selected
	}
	for _, d := range registered {
		if structural, ok := d.(StructureMatcher); ok && structural.MatchStructure(data) {
			return d
		}
	}
	for _, d := range registered {
		if d.Match(data) {
			return d
		}
	}
	return nil
}

func decodeWith(selected Decoder, data []byte) (*Image, error) {
	img, err := selected.Decode(data)
	if err != nil {
		return nil, &DecodeError{Format: selected.Format(), Err: err}
	}
	return img, nil
}

// DecodeFile reads and decodes a graphics file.
func DecodeFile(path string) (*Image, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	if info, err := file.Stat(); err == nil && info.Mode().IsRegular() && info.Size() > imagelimit.MaxBytes {
		return nil, imagelimit.ErrInputTooLarge
	}
	return DecodeReader(file)
}
