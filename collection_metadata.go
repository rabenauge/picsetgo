package picsetgo

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/rabenauge/picsetgo/metadata"
)

type registryFactory func() (*metadata.Registry, error)

var collectionRegistry atomic.Pointer[registryFactory]

// RegisterCollectionMetadata installs the default registry for subsequently
// opened collections. formats/all installs metadata/all.NewRegistry.
// The factory is evaluated once, only when metadata is requested.
func RegisterCollectionMetadata(factory func() (*metadata.Registry, error)) {
	if factory == nil {
		collectionRegistry.Store(nil)
		return
	}
	f := registryFactory(sync.OnceValues(factory))
	collectionRegistry.Store(&f)
}

// EntryMetadata combines the native metadata with the selected descriptor.
// Frame is the individual playback step, including its original time base.
// Page, part and texture adapters report the selected entry’s fields.
type EntryMetadata struct {
	*metadata.Metadata
	Entry EntryInfo                        `json:"entry"`
	Frame *metadata.AnimationFrameMetadata `json:"frame,omitempty"`
}

func (c *Collection) adapter(info EntryInfo) (*metadata.Registry, string, error) {
	if c.registry == nil {
		return nil, "", metadata.ErrUnsupported
	}
	r, err := (*c.registry)()
	if err != nil {
		return nil, "", err
	}
	if r == nil {
		return nil, "", metadata.ErrUnsupported
	}
	key := info.Format
	switch key {
	case "ilbm", "pbm", "acbm", "anim", "rgb8", "rgbn", "deep":
		key = "iff"
	case "xyze":
		key = "radiance"
	case "phm":
		key = "netpbm"
	}
	if info.Kind == EntryIcon && (key == "ico" || key == "cur" || key == "icns") || info.Kind == EntryPage || info.Kind == EntryPart || key == "ser" || key == "gtx" || key == "xtx" || key == "ctpk" || key == "gxt" || key == "bntx" || key == "gnf" {
		r, err = r.ForEntry(key, info.SourceIndex)
	}
	return r, key, err
}

func (c *Collection) readMetadata(info EntryInfo, b []byte) (*metadata.Metadata, error) {
	r, key, err := c.adapter(info)
	if err == nil {
		if _, err = r.Capabilities(key); err == nil {
			return r.Read(context.Background(), key, bytes.NewReader(b))
		}
	}
	if !errors.Is(err, metadata.ErrUnsupported) {
		return nil, err
	}
	return &metadata.Metadata{Format: info.Format, Width: info.Width, Height: info.Height}, nil
}

// GlobalMetadata reads the original container with the default native
// selection (first page, part or texture). No pixels are decoded.
func (c *Collection) GlobalMetadata() (*metadata.Metadata, error) {
	e, b, err := c.entry(0)
	if err != nil {
		return nil, err
	}
	return c.readMetadata(e.Info, b)
}

// Metadata reads a fresh snapshot. Without an adapter, the descriptor and
// basic format and size fields are still available.
func (c *Collection) Metadata(index int) (*EntryMetadata, error) {
	e, b, err := c.entry(index)
	if err != nil {
		return nil, err
	}
	m, err := c.readMetadata(e.Info, b)
	if err != nil {
		return nil, err
	}
	out := &EntryMetadata{Metadata: m, Entry: e.Info}
	i := e.Info.SourceIndex
	if e.Info.Kind == EntryFrame && m.Animation != nil && i >= 0 && i < len(m.Animation.FrameMetadata) {
		f := m.Animation.FrameMetadata[i]
		if i < len(m.FrameFields) {
			f.Fields = m.FrameFields[i]
		}
		out.Frame = &f
	}
	return out, nil
}

// UpdateMetadata writes a complete, losslessly edited container to dst.
// The open source stays unchanged. An edit never falls back to another
// entry or to a global operation when a local scope is unavailable.
func (c *Collection) UpdateMetadata(index int, dst io.Writer, patch metadata.Patch) error {
	e, b, err := c.entry(index)
	if err != nil {
		return err
	}
	if nilInterface(dst) {
		return errors.New("nil metadata destination")
	}
	switch e.Info.Kind {
	case EntryFrame:
		patch = slices.Clone(patch)
		for i, ch := range patch {
			if ch.Frame != nil && *ch.Frame != e.Info.SourceIndex {
				return fmt.Errorf("%w: conflicting frame index", metadata.ErrInvalidPatch)
			}
			patch[i].Frame = new(e.Info.SourceIndex)
		}
	case EntryPage, EntryPart:
		// The registry selects the native directory.
	case EntryImage:
		if c.Len() != 1 {
			return metadata.ErrUnsupported
		}
	default:
		return fmt.Errorf("%w: local %s metadata", metadata.ErrUnsupported, e.Info.Kind)
	}
	r, key, err := c.adapter(e.Info)
	if err != nil {
		return err
	}
	return r.Update(context.Background(), key, bytes.NewReader(b), dst, patch)
}

// WithMetadataRegistry returns an independent view using r for inspection
// and edits. It shares the borrowed input and can be closed separately.
func (c *Collection) WithMetadataRegistry(r *metadata.Registry) *Collection {
	c.mu.RLock()
	defer c.mu.RUnlock()
	f := registryFactory(func() (*metadata.Registry, error) {
		if r == nil {
			return nil, metadata.ErrUnsupported
		}
		return r, nil
	})
	return &Collection{entries: c.entries, data: c.data, registry: &f}
}

// UpdateGlobalMetadata writes an edited copy using the default native
// adapter. Use UpdateMetadata for frame, page or part changes.
func (c *Collection) UpdateGlobalMetadata(dst io.Writer, patch metadata.Patch) error {
	e, b, err := c.entry(0)
	if err != nil {
		return err
	}
	if nilInterface(dst) {
		return errors.New("nil metadata destination")
	}
	for _, ch := range patch {
		if ch.Frame != nil {
			return fmt.Errorf("%w: expected a global change", metadata.ErrInvalidPatch)
		}
	}
	r, key, err := c.adapter(e.Info)
	if err != nil {
		return err
	}
	return r.Update(context.Background(), key, bytes.NewReader(b), dst, patch)
}
