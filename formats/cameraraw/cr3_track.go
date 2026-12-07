package cameraraw

import (
	"encoding/binary"
	"errors"
	"fmt"
)

func cr3Child(boxes []cr3Box, names ...string) (cr3Box, error) {
	var result cr3Box
	for _, b := range boxes {
		for _, name := range names {
			if b.name != name {
				continue
			}
			if result.name != "" {
				return cr3Box{}, fmt.Errorf("duplicate %s box", name)
			}
			result = b
		}
	}
	if result.name == "" {
		return cr3Box{}, fmt.Errorf("missing %s box", names[0])
	}
	return result, nil
}

func (p *cr3Parser) childBoxes(boxes []cr3Box, name string) ([]cr3Box, error) {
	b, err := cr3Child(boxes, name)
	if err != nil {
		return nil, err
	}
	return p.boxes(b.start, b.end)
}

func (p *cr3Parser) stillTrack(trak cr3Box, media []cr3Box) (*candidate, error) {
	boxes, err := p.boxes(trak.start, trak.end)
	if err != nil {
		return nil, err
	}
	mdia, err := p.childBoxes(boxes, "mdia")
	if err != nil {
		return nil, err
	}
	hdlr, err := cr3Child(mdia, "hdlr")
	if err != nil {
		return nil, err
	}
	h, err := hdlr.read(p.s, 0, 12)
	if err != nil {
		return nil, err
	}
	if string(h[8:]) != "vide" {
		return nil, nil
	}
	minf, err := p.childBoxes(mdia, "minf")
	if err != nil {
		return nil, err
	}
	stbl, err := p.childBoxes(minf, "stbl")
	if err != nil {
		return nil, err
	}
	stsd, err := cr3Child(stbl, "stsd")
	if err != nil {
		return nil, err
	}
	desc, err := p.singleEntry(stsd)
	if err != nil || desc.name != "CRAW" {
		return nil, err
	}
	hdr, err := desc.read(p.s, 0, 82)
	if err != nil {
		return nil, err
	}
	// Canon stores 3 and 0 in the two codec fields for a rendered JPEG.
	if binary.BigEndian.Uint32(hdr[78:]) != 3<<16 {
		return nil, nil
	}
	codec, err := p.boxes(desc.start+82, desc.end)
	if err != nil {
		return nil, err
	}
	jpeg, err := cr3Child(codec, "JPEG")
	if err != nil {
		return nil, err
	}
	if jpeg.end-jpeg.start != 4 {
		return nil, errors.New("invalid CRAW JPEG descriptor")
	}
	for _, box := range codec {
		if box.name == "CMP1" || box.name == "CDI1" {
			return nil, errors.New("conflicting CRAW codecs")
		}
	}
	if binary.BigEndian.Uint16(hdr[6:]) != 1 {
		return nil, errors.New("unsupported CRAW data reference")
	}
	if err := p.localReference(minf); err != nil {
		return nil, err
	}
	off, n, err := p.singleSample(stbl)
	if err != nil {
		return nil, err
	}
	for _, b := range media {
		if off >= b.start && off <= b.end && n > 0 && n <= b.end-off {
			return &candidate{
				kind: "jpeg", origin: "CR3 JPEG track", offset: off, length: n,
				width:  int(binary.BigEndian.Uint16(hdr[24:])),
				height: int(binary.BigEndian.Uint16(hdr[26:])),
			}, nil
		}
	}
	return nil, errors.New("JPEG sample outside mdat")
}

func (p *cr3Parser) singleEntry(b cr3Box) (cr3Box, error) {
	h, err := b.read(p.s, 0, 8)
	if err != nil {
		return cr3Box{}, err
	}
	if binary.BigEndian.Uint64(h) != 1 {
		return cr3Box{}, errors.New("expected a single version-zero table entry")
	}
	entry, err := p.boxAt(b.start+8, b.end)
	if err != nil {
		return cr3Box{}, err
	}
	if entry.end != b.end {
		return cr3Box{}, errors.New("inconsistent table length")
	}
	return entry, nil
}

func (p *cr3Parser) localReference(minf []cr3Box) error {
	boxes, err := p.childBoxes(minf, "dinf")
	if err != nil {
		return err
	}
	dref, err := cr3Child(boxes, "dref")
	if err != nil {
		return err
	}
	url, err := p.singleEntry(dref)
	if err != nil {
		return err
	}
	if url.name != "url " || url.end-url.start != 4 {
		return errors.New("expected local media data reference")
	}
	flags, err := url.read(p.s, 0, 4)
	if err != nil {
		return err
	}
	if binary.BigEndian.Uint32(flags) != 1 {
		return errors.New("external media data reference")
	}
	return nil
}

// CR3 stills use one sample in one chunk. Burst and movie tracks require
// additional frame selection semantics and are not interpreted as stills.
func (p *cr3Parser) singleSample(stbl []cr3Box) (int64, int64, error) {
	mapping, err := cr3Child(stbl, "stsc")
	if err != nil {
		return 0, 0, err
	}
	if mapping.end-mapping.start != 20 {
		return 0, 0, errors.New("unsupported stsc layout")
	}
	m, err := mapping.read(p.s, 0, 20)
	if err != nil {
		return 0, 0, err
	}
	// Version/flags, entry count, first chunk, samples/chunk, description id.
	if binary.BigEndian.Uint32(m) != 0 {
		return 0, 0, errors.New("unsupported stsc version")
	}
	for i := 4; i < 20; i += 4 {
		if binary.BigEndian.Uint32(m[i:]) != 1 {
			return 0, 0, errors.New("inconsistent sample mapping")
		}
	}
	sizes, err := cr3Child(stbl, "stsz")
	if err != nil {
		return 0, 0, err
	}
	sz, err := sizes.read(p.s, 0, 12)
	if err != nil {
		return 0, 0, err
	}
	if binary.BigEndian.Uint32(sz) != 0 || binary.BigEndian.Uint32(sz[8:]) != 1 {
		return 0, 0, errors.New("unsupported stsz layout")
	}
	length := binary.BigEndian.Uint32(sz[4:])
	if length == 0 {
		if sizes.end-sizes.start != 16 {
			return 0, 0, errors.New("invalid variable sample size table")
		}
		data, err := sizes.read(p.s, 12, 4)
		if err != nil {
			return 0, 0, err
		}
		length = binary.BigEndian.Uint32(data)
	} else if sizes.end-sizes.start != 12 {
		return 0, 0, errors.New("invalid fixed sample size table")
	}
	chunk, err := cr3Child(stbl, "stco", "co64")
	if err != nil {
		return 0, 0, err
	}
	tableSize := int64(12)
	if chunk.name == "co64" {
		tableSize = 16
	}
	if chunk.end-chunk.start != tableSize {
		return 0, 0, errors.New("invalid chunk offset table size")
	}
	v, err := chunk.read(p.s, 0, tableSize)
	if err != nil {
		return 0, 0, err
	}
	if binary.BigEndian.Uint64(v) != 1 {
		return 0, 0, errors.New("invalid chunk offset count")
	}
	off := uint64(binary.BigEndian.Uint32(v[8:]))
	if tableSize == 16 {
		off = binary.BigEndian.Uint64(v[8:])
	}
	if off > uint64(p.s.size) {
		return 0, 0, errors.New("chunk offset outside CR3")
	}
	return int64(off), int64(length), nil
}
