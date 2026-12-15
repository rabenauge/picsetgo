package metadata

import (
	"context"
	"fmt"
	"io"
)

// Privacy combines removal actions with bitwise OR. Actions cover recognized
// metadata only. Free text, private fields and image content can identify people.
type Privacy uint16

const (
	RemoveGPS Privacy = 1 << iota
	RemoveCameraSerial
	RemoveLensSerial
	// RemovePersonalData also removes authors, contacts, rights and all six
	// targeted categories. Combine it with KeepCopyright to retain notices.
	RemovePersonalData
	RemoveThumbnails
	RemoveHistory
	RemoveComments
	StripMetadata
	KeepCopyright
)

// Validate checks the action mask. KeepCopyright requires either
// RemovePersonalData or StripMetadata.
func (p Privacy) Validate() error {
	if p == 0 || p >= KeepCopyright<<1 || p&KeepCopyright != 0 && p&(StripMetadata|RemovePersonalData) == 0 {
		return fmt.Errorf("%w: choose privacy actions, optionally keep copyright with strip or personal data removal", ErrInvalidPatch)
	}
	return nil
}

// Removes reports whether any requested action is included, accounting for
// broader actions. KeepCopyright is a modifier and must be checked separately.
func (p Privacy) Removes(actions Privacy) bool {
	if p&StripMetadata != 0 {
		p |= RemovePersonalData
	}
	if p&RemovePersonalData != 0 {
		p |= RemoveGPS | RemoveLensSerial | RemoveCameraSerial | RemoveHistory | RemoveThumbnails | RemoveComments
	}
	return p&actions != 0
}

// Sanitizer removes recognized metadata from a container without transcoding.
// Implementations must process all copies or report an error.
type Sanitizer interface {
	Sanitize(context.Context, io.Reader, io.Writer, Privacy) error
}

// Sanitize writes the original format to a separate stream. Discard output
// on error. Use SanitizeFile for staged replacement.
func (r *Registry) Sanitize(ctx context.Context, format string, src io.Reader, dst io.Writer, p Privacy) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := p.Validate(); err != nil {
		return err
	}
	e, err := r.lookup(format)
	if err != nil {
		return err
	}
	s, ok := e.adapter.(Sanitizer)
	if !ok {
		return fmt.Errorf("%w: no metadata sanitizer for %q", ErrUnsupported, format)
	}
	if src == nil || dst == nil {
		return fmt.Errorf("metadata: missing privacy input or output")
	}
	return s.Sanitize(ctx, src, dst, p)
}

// SanitizeFile accepts an empty format for detection and equal paths for
// in-place edits. It uses the same replacement semantics as RewriteFile.
func (r *Registry) SanitizeFile(ctx context.Context, format, src, dst string, p Privacy) error {
	if err := p.Validate(); err != nil {
		return err
	}
	return r.rewriteFile(ctx, format, src, dst, func(key string, in io.Reader, out io.Writer) error {
		return r.Sanitize(ctx, key, in, out, p)
	})
}
