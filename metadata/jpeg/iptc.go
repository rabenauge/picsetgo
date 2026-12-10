package jpeg

import (
	"bytes"
	"crypto/md5" // Photoshop's IPTCDigest is defined as MD5 of the IIM resource.
	"encoding/binary"
	"fmt"

	"github.com/rabenauge/picsetgo/internal/photoshopresource"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/packet"
)

const photoshopID = "Photoshop 3.0\x00"
const iimResource = 0x0404
const iimDigest = 0x0425

type adobeResource struct {
	id                uint16
	header, data, pad []byte
}

// A resource ID is scoped to its signature. Private signatures may reuse a
// Photoshop ID for entirely different data.
func (r adobeResource) isPhotoshopID(id uint16) bool {
	return r.id == id && string(r.header[:4]) == "8BIM"
}

func readAdobeResources(payload []byte) ([]adobeResource, error) {
	if len(payload) > appPayloadLimit || !bytes.HasPrefix(payload, []byte(photoshopID)) {
		return nil, fmt.Errorf("jpeg: invalid Photoshop APP13 header")
	}
	var resources []adobeResource
	for body := payload[len(photoshopID):]; len(body) > 0; {
		reader := bytes.NewReader(body)
		_, id, n, err := photoshopresource.Header(reader)
		if err != nil {
			return nil, fmt.Errorf("jpeg: Photoshop image resource: %w", err)
		}
		if n+n%2 > int64(reader.Len()) {
			return nil, fmt.Errorf("jpeg: truncated Photoshop image resource %04x", id)
		}
		start := len(body) - reader.Len()
		end := start + int(n)
		padded := end + int(n%2)
		resources = append(resources, adobeResource{id, body[:start], body[start:end], body[end:padded]})
		body = body[padded:]
	}
	return resources, nil
}

func parseIPTC(payload []byte) (metadata.Fields, error) {
	resources, err := readAdobeResources(payload)
	if err != nil {
		return nil, err
	}
	out := make(metadata.Fields)
	for _, r := range resources {
		if !r.isPhotoshopID(iimResource) {
			continue
		}
		fields, err := packet.ParseIIM(r.data, appPayloadLimit)
		if err != nil {
			return nil, err
		}
		for k, v := range fields {
			out[k] = append(out[k], v...)
		}
	}
	return out, nil
}

func editIIM(raw []byte, patch metadata.Patch) ([]byte, error) {
	return packet.RewriteIIM(raw, patch, appPayloadLimit)
}

func rewriteIPTC(payload []byte, patch metadata.Patch) ([]byte, error) {
	src := payload
	if src == nil {
		src = []byte(photoshopID)
	}
	resources, err := readAdobeResources(src)
	if err != nil {
		return nil, err
	}
	index := -1
	var raw []byte
	for i, r := range resources {
		if r.isPhotoshopID(iimResource) {
			if index >= 0 {
				return nil, fmt.Errorf("%w: multiple IPTC resources in one APP13", metadata.ErrUnsupported)
			}
			index = i
			raw = r.data
		}
	}
	next, err := editIIM(raw, patch)
	if err != nil {
		return nil, err
	}
	if bytes.Equal(raw, next) {
		return payload, nil
	}
	if index < 0 {
		index = len(resources)
		resources = append(resources, adobeResource{id: iimResource, header: []byte("8BIM\x04\x04\x00\x00\x00\x00\x00\x00")})
	}
	result := []byte(photoshopID)
	digest := md5.Sum(next)
	for i, r := range resources {
		start := len(result)
		result = append(result, r.header...)
		switch {
		case i == index:
			binary.BigEndian.PutUint32(result[len(result)-4:], uint32(len(next)))
			result = append(result, next...)
			if len(next)%2 == 1 {
				if len(r.pad) > 0 {
					result = append(result, r.pad...)
				} else {
					result = append(result, 0)
				}
			}
		case r.isPhotoshopID(iimDigest):
			old := md5.Sum(raw)
			if !bytes.Equal(r.data, old[:]) {
				return nil, fmt.Errorf("%w: existing Photoshop IPTC digest does not match IIM data", metadata.ErrUnsupported)
			}
			result = append(result, digest[:]...)
		default:
			result = append(result, r.data...)
			result = append(result, r.pad...)
		}
		if len(result) > appPayloadLimit {
			return nil, fmt.Errorf("%w: Photoshop resource %04x at %d exceeds APP13 size limit", metadata.ErrUnsupported, r.id, start)
		}
	}
	return result, nil
}
