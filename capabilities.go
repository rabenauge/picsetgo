package picsetgo

import (
	"maps"
	"slices"
)

// CodecCapabilities describes the codecs registered for one key. Decoder and
// Encoder retain their own extensions, MIME types and descriptions. Either
// can be nil. A registered decoder can recognize a signature even if its
// backend is unavailable. PaletteExtension identifies a possible companion.
type CodecCapabilities struct {
	Format           string            `json:"format"`
	CanDecode        bool              `json:"canDecode"`
	CanEncode        bool              `json:"canEncode"`
	Decoder          *FormatInfo       `json:"decoder,omitempty"`
	PaletteExtension string            `json:"paletteExtension,omitempty"`
	Encoder          *ExportFormatInfo `json:"encoder,omitempty"`
}

// RegisteredCodecCapabilities returns independent snapshots in lexical key
// order. For duplicate decoder keys the first registration supplies the
// description. See [github.com/rabenauge/picsetgo/capabilities] to include
// metadata adapters.
func RegisteredCodecCapabilities() []CodecCapabilities {
	index := make(map[string]CodecCapabilities)
	for _, d := range registeredDecoders() {
		name := normalizeFormatName(d.Format())
		if _, exists := index[name]; !exists {
			index[name] = describeDecoder(name, d)
		}
	}
	for _, info := range RegisteredExportFormatInfos() {
		c := index[info.Format]
		c.Format, c.Encoder, c.CanEncode = info.Format, &info, true
		index[info.Format] = c
	}
	out := make([]CodecCapabilities, 0, len(index))
	for _, name := range slices.Sorted(maps.Keys(index)) {
		out = append(out, index[name])
	}
	return out
}

// LookupCodecCapabilities looks up a decoder or encoder by key, ignoring
// case and surrounding whitespace.
func LookupCodecCapabilities(format string) (CodecCapabilities, bool) {
	name := normalizeFormatName(format)
	var c CodecCapabilities
	for _, d := range registeredDecoders() {
		if normalizeFormatName(d.Format()) == name {
			c = describeDecoder(name, d)
			break
		}
	}
	if info, err := ExportFormat(name); err == nil {
		c.Format, c.Encoder, c.CanEncode = name, &info, true
	}
	return c, c.Decoder != nil || c.Encoder != nil
}

func describeDecoder(name string, d Decoder) CodecCapabilities {
	info := decoderFormatInfo(d)
	c := CodecCapabilities{Format: name, Decoder: &info, CanDecode: true}
	if backend, ok := d.(interface{ CanDecode() bool }); ok {
		c.CanDecode = backend.CanDecode()
	}
	if palette, ok := d.(interface{ PaletteExtension() string }); ok {
		c.PaletteExtension = palette.PaletteExtension()
	}
	return c
}
