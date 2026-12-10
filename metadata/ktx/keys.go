package ktx

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/rabenauge/picsetgo/metadata"
)

const (
	orientationKey = "KTXorientation"
	swizzleKey     = "KTXswizzle"
	writerKey      = "KTXwriter"
	writerParams   = "KTXwriterScParams"
)

type keyValue struct {
	name  string
	value []byte
}

func parseKeys(ctx context.Context, data []byte, order binary.ByteOrder, unique bool) ([]keyValue, error) {
	if len(data)%4 != 0 {
		return nil, fmt.Errorf("unaligned KTX key/value section")
	}
	var keys []keyValue
	seen := make(map[string]bool)
	for len(data) != 0 {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if len(keys) == maxKeys {
			return nil, fmt.Errorf("%w: too many KTX keys", metadata.ErrUnsupported)
		}
		n := order.Uint32(data)
		data = data[4:]
		if n < 2 || n > uint32(len(data)) {
			return nil, fmt.Errorf("invalid KTX key/value length")
		}
		key, value, found := bytes.Cut(data[:n], []byte{0})
		name := string(key)
		if !found || !validKey(name) {
			return nil, fmt.Errorf("invalid KTX key encoding or terminator")
		}
		if unique && seen[name] {
			return nil, fmt.Errorf("duplicate KTX2 key %q", name)
		}
		seen[name] = true
		padded := align(int(n), 4)
		if !zero(data[n:padded]) {
			return nil, fmt.Errorf("invalid KTX value padding")
		}
		keys = append(keys, keyValue{name, value})
		data = data[padded:]
	}
	return keys, nil
}

func validKey(key string) bool { return key != "" && validText(key) }

func vendorKey(key string) bool {
	return validKey(key) && !strings.HasPrefix(key, "KTX") && !strings.HasPrefix(key, "ktx")
}

func validText(value string) bool {
	return utf8.ValidString(value) && !strings.HasPrefix(value, "\ufeff") && strings.IndexByte(value, 0) < 0
}

func textValue(raw []byte) (string, bool) {
	value := string(bytes.TrimSuffix(raw, []byte{0}))
	return value, validText(value)
}

func validOrientation(version Version, value string, axes int, cubemap bool) bool {
	if version == Version1 {
		// KTX1 uses labeled axes, unlike KTX2's positional characters.
		parts := strings.Split(value, ",")
		prefixes := [...]string{"S=", "T=", "R="}
		if len(parts) > len(prefixes) {
			return false
		}
		var orientation [3]byte
		for i, part := range parts {
			if len(part) != 3 || !strings.HasPrefix(part, prefixes[i]) {
				return false
			}
			orientation[i] = part[2]
		}
		value = string(orientation[:len(parts)])
	}
	if len(value) < 1 || len(value) > 3 || (axes != 0 && len(value) != axes) {
		return false
	}
	for i, c := range value {
		if !strings.ContainsRune([...]string{"rl", "du", "oi"}[i], c) {
			return false
		}
	}
	return version == Version1 || !cubemap || value == "rd"
}

func validSwizzle(value string) bool {
	return len(value) == 4 && strings.Trim(value, "rgba01") == ""
}

type keyEdit struct {
	key    string
	value  []byte
	remove bool
	text   bool
}

// applyEdits keeps untouched entries in place. KTX2 additionally requires
// sorted keys after a change, and identifies the last writer.
func (d *document) applyEdits(edits []keyEdit) ([]keyValue, error) {
	keys := slices.Clone(d.keys)
	index := make(map[string]int, len(keys))
	duplicates := make(map[string]bool)
	for i, ent := range keys {
		if _, ok := index[ent.name]; ok {
			duplicates[ent.name] = true
		}
		index[ent.name] = i
	}
	final := make(map[string]keyEdit, len(edits))
	for _, edit := range edits {
		final[edit.key] = edit
	}
	_, explicitWriter := final[writerKey]
	changed := false
	for _, op := range edits {
		edit, ok := final[op.key]
		if !ok {
			continue
		}
		delete(final, edit.key)
		if duplicates[edit.key] {
			return nil, fmt.Errorf("%w: duplicate KTX1 key %q", metadata.ErrUnsupported, edit.key)
		}
		i, exists := index[edit.key]
		if edit.remove {
			if exists {
				keys[i].name = ""
				delete(index, edit.key)
				changed = true
			}
			continue
		}
		if edit.key == orientationKey {
			axes := 1
			if d.height != 0 {
				axes = 2
			}
			if d.texture.Depth != 0 {
				axes = 3
			}
			value, _ := textValue(edit.value)
			if !validOrientation(d.version, value, axes, d.texture.FaceCount == 6) {
				return nil, fmt.Errorf("%w: KTX orientation does not match texture layout", metadata.ErrInvalidPatch)
			}
		}
		if edit.key == swizzleKey && d.rgbaChannels != 0 {
			value, _ := textValue(edit.value)
			for _, c := range value {
				channel := strings.IndexRune("rgba", c)
				if channel >= 0 && d.rgbaChannels&(1<<channel) == 0 {
					return nil, fmt.Errorf("%w: KTX swizzle references absent channel %q", metadata.ErrInvalidPatch, c)
				}
			}
		}
		if exists {
			if bytes.Equal(keys[i].value, edit.value) ||
				(edit.text && bytes.Equal(bytes.TrimSuffix(keys[i].value, []byte{0}), edit.value[:len(edit.value)-1])) {
				continue
			}
			keys[i].value = edit.value
		} else {
			index[edit.key] = len(keys)
			keys = append(keys, keyValue{edit.key, edit.value})
		}
		changed = true
	}
	if !changed {
		return nil, nil
	}
	if d.version == Version2 {
		writer, hasWriter := index[writerKey]
		_, hasParams := index[writerParams]
		if !hasWriter && hasParams {
			if explicitWriter {
				return nil, fmt.Errorf("%w: KTXwriterScParams requires KTXwriter", metadata.ErrInvalidPatch)
			}
			keys = append(keys, keyValue{writerKey, []byte("picsetgo\x00")})
		} else if hasWriter && !explicitWriter {
			keys[writer].value = []byte("picsetgo\x00")
		}
	}
	keys = slices.DeleteFunc(keys, func(k keyValue) bool { return k.name == "" })
	if d.version == Version2 {
		slices.SortFunc(keys, func(a, b keyValue) int { return strings.Compare(a.name, b.name) })
	}
	return keys, nil
}

func (d *document) encodeKeys(keys []keyValue) ([]byte, error) {
	maxBytes := maxMetadataBytes
	if d.version == Version2 {
		maxBytes -= len(d.prefix) - d.dfdStart
	}
	if len(keys) > maxKeys {
		return nil, fmt.Errorf("%w: KTX key count exceeds limit", metadata.ErrUnsupported)
	}
	size := 0
	for _, key := range keys {
		size += 4 + align(len(key.name)+1+len(key.value), 4)
		if size > maxBytes {
			return nil, fmt.Errorf("%w: KTX key/value section exceeds byte limit", metadata.ErrUnsupported)
		}
	}
	data := make([]byte, 0, size)
	var length [4]byte
	for _, key := range keys {
		n := len(key.name) + 1 + len(key.value)
		d.order.PutUint32(length[:], uint32(n))
		data = append(data, length[:]...)
		data = append(data, key.name...)
		data = append(data, 0)
		data = append(data, key.value...)
		data = append(data, make([]byte, -n&3)...)
	}
	return data, nil
}
