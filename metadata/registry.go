package metadata

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sync"
)

// CapabilityProvider describes an adapter at registration time.
type CapabilityProvider interface {
	Capabilities() Capabilities
}

// Reader reads metadata from the current stream position without decoding pixels.
// Adapters must verify the input format, respect ctx and bound allocations.
type Reader interface {
	Read(ctx context.Context, src io.Reader) (*Metadata, error)
}

// Writer rewrites metadata from src into a separate dst. Implementations must
// preserve pixel payloads and untouched native data, respect ctx, and return
// an error if lossless rewriting is impossible. A failed write can leave
// partial output in dst. The caller retains ownership of both streams.
type Writer interface {
	Rewrite(ctx context.Context, src io.Reader, dst io.Writer, patch Patch) error
}

// PatchValidator optionally checks format-specific constraints such as native
// text encoding. The registry calls it after common validation, before writing.
type PatchValidator interface {
	ValidatePatch(Patch) error
}

type entry struct {
	adapter CapabilityProvider
	caps    Capabilities
}

// Registry selects adapters by format key. Its zero value accepts explicit
// keys. [NewRegistry] can also enable content detection for file operations.
// Registry methods are safe for concurrent calls. Registered adapters must
// support concurrent calls on independent streams.
type Registry struct {
	detect  Detector
	mu      sync.RWMutex
	formats map[string]entry
}

// Register adds a format once. Advertised capabilities must match the
// adapter's Reader, Writer and Sanitizer implementations.
func (r *Registry) Register(adapter CapabilityProvider) error {
	if adapter == nil {
		return errors.New("metadata: nil adapter")
	}
	c := adapter.Capabilities()
	_, sanitizes := adapter.(Sanitizer)
	_, reads := adapter.(Reader)
	_, writes := adapter.(Writer)
	_, profiles := adapter.(ICCWriter)
	if c.Format == "" || (!reads && !writes) || reads != c.CanRead || writes != c.CanRewriteLosslessly || sanitizes != c.CanSanitize || profiles != c.CanWriteICC {
		return fmt.Errorf("metadata: inconsistent adapter capabilities for %q", c.Format)
	}
	for key, field := range c.Fields {
		if key == "" || (field.Read && !reads) || ((field.Set || field.Add || field.Remove) && !writes) || (field.Add && !field.Multiple) {
			return fmt.Errorf("metadata: inconsistent %q capabilities for %q", key, c.Format)
		}
	}
	c = c.Describe()
	// Offer a single edit for the three related EXIF/XMP declarations.
	x, y, unit := c.Fields[XResolution], c.Fields[YResolution], c.Fields[ResolutionUnit]
	if _, exists := c.Fields[DPI]; !exists && x.Set && y.Set && unit.Set {
		c.Fields[DPI] = FieldCapabilities{
			Read:   x.Read && y.Read && unit.Read,
			Set:    true,
			Remove: x.Remove && y.Remove && unit.Remove,
		}
		c = c.Describe()
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.formats[c.Format]; ok {
		return fmt.Errorf("metadata: format %q already registered", c.Format)
	}
	if r.formats == nil {
		r.formats = make(map[string]entry)
	}
	r.formats[c.Format] = entry{adapter, c}
	return nil
}

func (r *Registry) lookup(format string) (entry, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	e, ok := r.formats[format]
	if !ok {
		return entry{}, fmt.Errorf("%w: format %q", ErrUnsupported, format)
	}
	return e, nil
}

// Capabilities returns an independent snapshot of a format's capabilities.
func (r *Registry) Capabilities(format string) (Capabilities, error) {
	e, err := r.lookup(format)
	if err != nil {
		return Capabilities{}, err
	}
	return e.caps.Describe(), nil
}

// Read uses the selected format's metadata reader.
func (r *Registry) Read(ctx context.Context, format string, src io.Reader) (*Metadata, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	e, err := r.lookup(format)
	if err != nil {
		return nil, err
	}
	reader, ok := e.adapter.(Reader)
	if !ok {
		return nil, fmt.Errorf("%w: no metadata reader for %q", ErrUnsupported, format)
	}
	if src == nil {
		return nil, errors.New("metadata: missing input stream")
	}
	size := inputSize(src)
	m, err := reader.Read(ctx, src)
	if err == nil && m != nil {
		m = m.WithDetails()
		if m.Technical.FileSize == 0 {
			m.Technical.FileSize = size
		}
	}
	return m, err
}

func (e entry) prepare(p Patch) (Patch, error) {
	p, err := e.caps.prepare(p)
	if err != nil {
		return nil, err
	}
	if v, ok := e.adapter.(PatchValidator); ok {
		return p, v.ValidatePatch(p)
	}
	return p, nil
}

func (e entry) validate(p Patch) error {
	_, err := e.prepare(p)
	return err
}

// Validate checks the patch including the registered adapter's constraints.
func (r *Registry) Validate(format string, p Patch) error {
	e, err := r.lookup(format)
	if err != nil {
		return err
	}
	return e.validate(p)
}

// Update validates the complete patch before calling the lossless writer.
func (r *Registry) Update(ctx context.Context, format string, src io.Reader, dst io.Writer, p Patch) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	e, err := r.lookup(format)
	if err != nil {
		return err
	}
	p, err = e.prepare(p)
	if err != nil {
		return err
	}
	if src == nil || dst == nil {
		return errors.New("metadata: missing input or output stream")
	}
	return e.adapter.(Writer).Rewrite(ctx, src, dst, p)
}

// EntryAdapter selects a page, part or texture without changing the registered adapter.
type EntryAdapter interface {
	ForEntry(index int) CapabilityProvider
}

// ForEntry returns an independent single-format registry targeting one
// page, part or texture. Formats without native selection return ErrUnsupported.
func (r *Registry) ForEntry(format string, index int) (*Registry, error) {
	e, err := r.lookup(format)
	if err != nil {
		return nil, err
	}
	a, ok := e.adapter.(EntryAdapter)
	if !ok {
		return nil, ErrUnsupported
	}
	selected := new(Registry)
	if err := selected.Register(a.ForEntry(index)); err != nil {
		return nil, err
	}
	return selected, nil
}
