package picsetgo

import (
	"maps"
	"slices"
)

// DecoderFeatures describes the pixel data and operations exposed by a format
// package. A nil flag or zero bit depth means the decoder has not declared it.
// A true flag means at least one supported variant can provide that feature.
type DecoderFeatures struct {
	// Animation includes generated palette cycles in Image.Frames.
	SupportsAnimation    *bool `json:"supportsAnimation,omitempty"`
	SupportsTransparency *bool `json:"supportsTransparency,omitempty"`
	// HDR means native high dynamic range samples are accessible.
	SupportsHDR *bool `json:"supportsHDR,omitempty"`
	// MaxBitDepth is the maximum retained bits per color channel.
	MaxBitDepth int `json:"maxBitDepth,omitempty"`
	// A caller can select a stored mip level.
	SupportsMipmaps *bool `json:"supportsMipmaps,omitempty"`
	// A caller can access distinct images beyond frames, previews and mip levels.
	SupportsMultipleImages *bool `json:"supportsMultipleImages,omitempty"`
	// The decoder can read a preview stored in the input.
	SupportsEmbeddedPreview *bool `json:"supportsEmbeddedPreview,omitempty"`
}

// DecoderFeatureProvider optionally declares a decoder's format-specific features.
type DecoderFeatureProvider interface {
	DecoderFeatures() DecoderFeatures
}

// DecoderCapabilities combines declarations with the interfaces used by
// DecodeWithPalette and the forward-only streaming path in DecodeReader.
type DecoderCapabilities struct {
	SupportsCollection bool `json:"supportsCollection"` // Native entry enumeration beyond single-image fallback.
	DecoderFeatures
	SupportsExternalPalette bool `json:"supportsExternalPalette"`
	SupportsStreaming       bool `json:"supportsStreaming"`
}

// CodecCapabilities describes the codecs registered for one key. Decoder and
// Encoder retain their own extensions, MIME types and descriptions. Either
// can be nil. A registered decoder can recognize a signature even if its
// backend is unavailable. PaletteExtension identifies a possible companion.
type CodecCapabilities struct {
	Format              string               `json:"format"`
	CanDecode           bool                 `json:"canDecode"`
	CanEncode           bool                 `json:"canEncode"`
	Decoder             *FormatInfo          `json:"decoder,omitempty"`
	DecoderCapabilities *DecoderCapabilities `json:"decoderCapabilities,omitempty"`
	PaletteExtension    string               `json:"paletteExtension,omitempty"`
	Encoder             *ExportFormatInfo    `json:"encoder,omitempty"`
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
	features := &DecoderCapabilities{}
	if provider, ok := d.(DecoderFeatureProvider); ok {
		features.DecoderFeatures = provider.DecoderFeatures()
		features.SupportsAnimation = cloneBool(features.SupportsAnimation)
		features.SupportsTransparency = cloneBool(features.SupportsTransparency)
		features.SupportsHDR = cloneBool(features.SupportsHDR)
		features.SupportsMipmaps = cloneBool(features.SupportsMipmaps)
		features.SupportsMultipleImages = cloneBool(features.SupportsMultipleImages)
		features.SupportsEmbeddedPreview = cloneBool(features.SupportsEmbeddedPreview)
	}
	_, features.SupportsCollection = d.(CollectionDecoder)
	_, features.SupportsStreaming = d.(streamingDecoder)
	_, features.SupportsExternalPalette = d.(paletteDecoder)
	c := CodecCapabilities{Format: name, Decoder: &info, CanDecode: true, DecoderCapabilities: features}
	if backend, ok := d.(interface{ CanDecode() bool }); ok {
		c.CanDecode = backend.CanDecode()
	}
	if palette, ok := d.(interface{ PaletteExtension() string }); ok {
		c.PaletteExtension = palette.PaletteExtension()
	}
	return c
}

func cloneBool(value *bool) *bool {
	if value == nil {
		return nil
	}
	return new(*value)
}
