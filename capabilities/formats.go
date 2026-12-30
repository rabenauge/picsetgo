// Package capabilities combines the registered PicSetGo codecs with a
// caller-selected metadata registry. Import the desired codecs for their
// registration side effects. No image data is inspected.
package capabilities

import (
	"maps"
	"slices"
	"strings"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/metadata"
)

// Format describes one key in the current build. Metadata is nil when no
// adapter is registered. Use Metadata.Format for metadata operations.
type Format struct {
	picsetgo.CodecCapabilities
	Metadata *metadata.Capabilities `json:"metadata,omitempty"`
}

// Registered returns independent snapshots in lexical key order, including
// metadata-only keys. Each registry is sampled separately. Pass nil for
// codecs alone.
func Registered(r *metadata.Registry) []Format {
	keys := metadataKeys(r)
	index := make(map[string]Format)
	for _, codec := range picsetgo.RegisteredCodecCapabilities() {
		index[codec.Format] = Format{CodecCapabilities: codec}
	}
	for name := range keys {
		if _, ok := index[name]; !ok {
			index[name] = Format{CodecCapabilities: picsetgo.CodecCapabilities{Format: name}}
		}
	}
	out := make([]Format, 0, len(index))
	for _, name := range slices.Sorted(maps.Keys(index)) {
		out = append(out, withMetadata(index[name], r, keys))
	}
	return out
}

// Lookup returns a snapshot for a registered key, ignoring case and
// surrounding whitespace. As with [Registered], r may be nil.
func Lookup(format string, r *metadata.Registry) (Format, bool) {
	name := strings.ToLower(strings.TrimSpace(format))
	codec, ok := picsetgo.LookupCodecCapabilities(name)
	keys := metadataKeys(r)
	if !ok && keys[name] == "" {
		return Format{}, false
	}
	codec.Format = name
	return withMetadata(Format{CodecCapabilities: codec}, r, keys), true
}

// Metadata registries use exact keys. Retain the spelling required by the adapter.
func metadataKeys(r *metadata.Registry) map[string]string {
	if r == nil {
		return nil
	}
	keys := make(map[string]string)
	for _, key := range r.Formats() {
		keys[strings.ToLower(strings.TrimSpace(key))] = key
	}
	return keys
}

func withMetadata(c Format, r *metadata.Registry, keys map[string]string) Format {
	key := keys[c.Format]
	if key == "" {
		switch c.Format {
		case "ilbm", "pbm", "acbm", "anim", "rgb8", "rgbn", "deep":
			key = keys["iff"]
		case "apng":
			key = keys["png"]
		case "xyze":
			key = keys["radiance"]
		case "phm":
			key = keys["netpbm"]
		}
	}
	if key != "" {
		// Metadata adapters cannot be removed after registration.
		caps, _ := r.Capabilities(key)
		// A shared adapter describes the union of several IFF layouts. A
		// still-image alias cannot address an ANIM playback step.
		if key == "iff" && c.Format != "iff" && c.Format != "anim" {
			delete(caps.Fields, metadata.FrameDuration)
			caps.SupportsFrameMetadata = false
			caps = caps.Describe()
		}
		// Direct-color IFF variants have no CMAP edits.
		switch c.Format {
		case "deep", "rgb8", "rgbn":
			caps.NativeEdit = ""
		}
		c.Metadata = &caps
	}
	return c
}
