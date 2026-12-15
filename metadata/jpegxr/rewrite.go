package jpegxr

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/jpegxrfile"
	"github.com/rabenauge/picsetgo/metadata"
	"github.com/rabenauge/picsetgo/metadata/internal/packet"
	"github.com/rabenauge/picsetgo/metadata/internal/streamio"
)

type replacement struct {
	kind uint16
	data []byte // Nil removes the tag.
}

func (a Adapter) Rewrite(ctx context.Context, src io.Reader, dst io.Writer, patch metadata.Patch) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := a.ValidatePatch(patch); err != nil {
		return err
	}
	d, m, err := a.open(ctx, src)
	if err != nil {
		return err
	}
	if len(patch) > 0 && m.xmpError != nil {
		return m.xmpError
	}
	var photo, rest metadata.Patch
	for _, c := range patch {
		if _, ok := m.capture[c.Field]; ok {
			photo = append(photo, c)
			if _, present := m.xmpFields[c.Field]; !present {
				continue
			}
		}
		rest = append(rest, c)
	}
	edits, err := a.edits(m, rest)
	if err != nil {
		return err
	}
	var tail []byte
	changedPhoto := false
	if len(photo) > 0 {
		var pointers [][]byte
		pointers, tail, err = m.photo.Edit(photo, maxMetadata-m.size)
		if err != nil {
			return err
		}
		if pointers != nil {
			page := &d.pages[a.Page]
			page.entries = slices.DeleteFunc(page.entries, func(e entry) bool { return e.tag() == tagEXIF || e.tag() == tagGPS })
			for _, raw := range pointers {
				page.entries = append(page.entries, entry(raw))
			}
			changedPhoto = true
		}
	}
	if len(edits) == 0 && !changedPhoto {
		return streamio.Write(ctx, dst, d.data)
	}
	blocks := len(m.native)
	for tag, edit := range edits {
		if tag == tagXMP {
			if m.xmp == nil {
				blocks++
			}
			continue
		}
		if edit.data == nil {
			blocks--
			continue
		}
		if _, existed := m.ifdFields[textTags[tag].field]; !existed {
			blocks++
		}
	}
	if blocks > maxMetadataBlocks {
		return fmt.Errorf("%w: too many JPEG XR metadata blocks after rewrite", metadata.ErrUnsupported)
	}
	return d.write(ctx, dst, a.Page, edits, tail)
}

func (a Adapter) edits(m *inspection, patch metadata.Patch) (map[uint16]replacement, error) {
	if len(patch) == 0 {
		return nil, nil
	}
	if m.xmpError != nil {
		return nil, m.xmpError
	}
	var xmpPatch, ifdPatch metadata.Patch
	created := make(map[metadata.Field]bool)
	for _, change := range patch {
		_, inIFD := m.ifdFields[change.Field]
		_, inXMP := m.xmpFields[change.Field]
		if !inIFD && !inXMP && (change.Op != metadata.Remove || created[change.Field]) {
			inIFD = a.NewFieldStandard == "JXR" && nativeTags[change.Field] != 0
			inXMP = !inIFD
			created[change.Field] = true
		}
		if inIFD {
			ifdPatch = append(ifdPatch, change)
		}
		if inXMP {
			xmpPatch = append(xmpPatch, change)
		}
	}

	edits := make(map[uint16]replacement)
	size := m.size
	caps := a.Capabilities()
	if len(ifdPatch) != 0 {
		final, err := caps.Apply(m.ifdFields, ifdPatch)
		if err != nil {
			return nil, err
		}
		for field, tag := range nativeTags {
			before, after := m.ifdFields[field], final[field]
			if slices.Equal(before, after) {
				continue
			}
			if len(after) > maxChanges {
				return nil, fmt.Errorf("%w: too many JPEG XR native %s values", metadata.ErrInvalidPatch, field)
			}
			var data []byte
			if len(after) != 0 {
				data = append([]byte(strings.Join(after, "\x00")), 0)
				if bytes.Contains(data, []byte{0, 0}) {
					return nil, fmt.Errorf("%w: JPEG XR native %s would contain consecutive null bytes", metadata.ErrInvalidPatch, field)
				}
			}
			size += len(data) - nativeTextSize(before)
			edits[tag] = replacement{kind: 2, data: data}
		}
	}
	if size > maxMetadata {
		return nil, metadataLimit()
	}
	if len(xmpPatch) != 0 {
		if m.xmp == nil {
			final, err := caps.Apply(nil, xmpPatch)
			if err != nil {
				return nil, err
			}
			if len(final) == 0 {
				return edits, nil
			}
		}
		original := bytes.TrimRight(m.xmp, "\x00")
		next, err := packet.RewriteXMP(original, xmpPatch, maxMetadata-size+len(m.xmp))
		if err != nil {
			return nil, err
		}
		if !bytes.Equal(original, next) {
			edits[tagXMP] = replacement{kind: 1, data: next}
		}
	}
	return edits, nil
}

func nativeTextSize(values []string) int {
	size := len(values)
	for _, value := range values {
		size += len(value)
	}
	return size
}

func (d *document) write(ctx context.Context, dst io.Writer, pageIndex int, edits map[uint16]replacement, suffix []byte) error {
	// Copy the chain through the last changed directory and leave every old
	// file-relative offset intact. Include any page with an EOF-based count.
	last, entryCount := pageIndex, 0
	for i, p := range d.pages {
		entryCount += len(p.entries)
		if len(p.normalLengths) != 0 {
			last = max(last, i)
		}
	}

	align := func() {
		if (len(d.data)+len(suffix))%2 != 0 {
			suffix = append(suffix, 0)
		}
	}
	replacementEntries := make(map[uint16]entry)
	for _, tag := range slices.Sorted(maps.Keys(edits)) {
		value := edits[tag]
		if value.data == nil {
			continue
		}
		var e entry
		le.PutUint16(e[:], tag)
		le.PutUint16(e[2:], value.kind)
		le.PutUint32(e[4:], uint32(len(value.data)))
		if len(value.data) <= 4 {
			copy(e[8:], value.data)
		} else {
			align()
			le.PutUint32(e[8:], uint32(len(d.data)+len(suffix)))
			suffix = append(suffix, value.data...)
		}
		replacementEntries[tag] = e
	}

	next := d.pages[last].next
	for i := last; i >= 0; i-- {
		if err := ctx.Err(); err != nil {
			return err
		}
		p := d.pages[i]
		var entries []entry
		if i == pageIndex {
			for _, e := range p.entries {
				if _, changed := edits[e.tag()]; !changed {
					entries = append(entries, e)
				}
			}
			for _, e := range replacementEntries {
				entries = append(entries, e)
			}
			slices.SortFunc(entries, func(a, b entry) int { return int(a.tag()) - int(b.tag()) })
		} else {
			entries = slices.Clone(p.entries)
		}
		if len(entries) > 65535 || entryCount+len(entries)-len(p.entries) > maxEntries {
			return fmt.Errorf("%w: JPEG XR image directory entry limit", metadata.ErrUnsupported)
		}
		align()
		off := uint32(len(d.data) + len(suffix))
		// Keep the GUID forward of the rewritten directory for stream readers.
		guidOffset := off + uint32(6+len(entries)*jpegxrfile.EntrySize)
		suffix = le.AppendUint16(suffix, uint16(len(entries)))
		for _, e := range entries {
			if e.tag() == jpegxrfile.PixelFormat {
				le.PutUint32(e[8:], guidOffset)
			}
			if length, ok := p.normalLengths[e.tag()]; ok {
				le.PutUint16(e[2:], 4) // An originally short field may now need ULONG.
				le.PutUint32(e[8:], length)
			}
			suffix = append(suffix, e[:]...)
		}
		suffix = le.AppendUint32(suffix, next)
		suffix = append(suffix, p.guid...)
		next = off
	}
	if len(suffix) > imagelimit.MaxBytes-len(d.data) {
		return imagelimit.ErrInputTooLarge
	}
	header := le.AppendUint32(bytes.Clone(d.data[:4]), next)
	for _, part := range [][]byte{header, d.data[jpegxrfile.HeaderSize:], suffix} {
		if err := streamio.Write(ctx, dst, part); err != nil {
			return err
		}
	}
	return nil
}

func (a Adapter) RewriteICC(ctx context.Context, src io.Reader, dst io.Writer, profile []byte) error {
	d, m, err := a.open(ctx, src)
	if err != nil {
		return err
	}
	if profile != nil {
		layout, _ := jpegxrfile.LookupPixelFormat([16]byte(d.pages[a.Page].guid))
		if err := metadata.ValidateICCProfile(profile, layout.ColorModel()); err != nil {
			return err
		}
	}
	found := false
	for _, block := range m.native {
		if block.Standard == "ICC" {
			if found {
				return fmt.Errorf("%w: repeated ICC profile", metadata.ErrUnsupported)
			}
			found = true
			m.size -= len(block.Data)
		}
	}
	if !found && profile == nil {
		return streamio.Write(ctx, dst, d.data)
	}
	if m.size+len(profile) > maxMetadata {
		return fmt.Errorf("%w: metadata exceeds 16 MiB", metadata.ErrUnsupported)
	}

	return d.write(ctx, dst, a.Page, map[uint16]replacement{tagICC: {kind: 7, data: profile}}, nil)
}
