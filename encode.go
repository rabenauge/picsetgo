package picsetgo

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
)

var (
	ErrUnsupportedExportFormat = errors.New("unsupported output format")
	ErrInvalidEncodeOptions    = errors.New("invalid encode options")
	ErrAnimationNotSupported   = errors.New("output format does not support animation")
)

// AnimationMode controls how Frames are passed to an encoder.
type AnimationMode uint8

const (
	// AnimationAuto exports all frames if supported, otherwise Image.Image.
	// This preserves the historical PNG/GIF helper behavior.
	AnimationAuto AnimationMode = iota
	// AnimationFirstFrame exports Image.Image without animation. It does not
	// composite partial GIF frames onto their logical screen.
	AnimationFirstFrame
	// AnimationAllFrames rejects encoders without animation support when the
	// source has Frames. A source without Frames is still exported normally.
	AnimationAllFrames
)

// EncodeOptions controls an export. Nil is equivalent to the zero value.
type EncodeOptions struct {
	Animation AnimationMode
	// FormatOptions is nil for defaults or an encoder-specific typed options
	// value, such as *PNGOptions. Encoders validate the type and values.
	FormatOptions any
}

// EncodeError identifies an output format and preserves the underlying error.
type EncodeError struct {
	Format string
	Err    error
}

func (e *EncodeError) Error() string { return fmt.Sprintf("encode %s: %v", e.Format, e.Err) }
func (e *EncodeError) Unwrap() error { return e.Err }

// Encode writes img in a registered format. It never closes w. On failure the
// writer may contain partial output; use EncodeBytes to buffer before saving.
// The source image and options remain owned by the caller and must not be
// changed concurrently with encoding. Errors are wrapped in *EncodeError.
func Encode(w io.Writer, img *Image, format string, options *EncodeOptions) error {
	entry, err := lookupEncoder(format)
	if err != nil {
		return &EncodeError{Format: normalizeExportName(format), Err: err}
	}
	err = encodeWith(entry, w, img, options)
	if err != nil {
		return &EncodeError{Format: entry.info.Format, Err: err}
	}
	return nil
}

func encodeWith(entry registeredEncoder, w io.Writer, img *Image, options *EncodeOptions) error {
	if nilInterface(w) {
		return errors.New("nil writer")
	}
	if img == nil || nilInterface(img.Image) {
		return errors.New("nil image")
	}
	var opts EncodeOptions
	if options != nil {
		opts = *options
	}
	switch opts.Animation {
	case AnimationAuto, AnimationFirstFrame:
	case AnimationAllFrames:
		if len(img.Frames) > 0 && !entry.info.SupportsAnimation {
			return ErrAnimationNotSupported
		}
	default:
		return fmt.Errorf("%w: unknown animation mode %d", ErrInvalidEncodeOptions, opts.Animation)
	}
	if opts.Animation == AnimationFirstFrame || len(img.Frames) > 0 && !entry.info.SupportsAnimation {
		still := *img
		still.Frames = nil
		if opts.Animation == AnimationFirstFrame {
			if m, ok := still.Hardware.(interface{ StillMetadata() Metadata }); ok {
				still.Hardware = m.StillMetadata()
			}
		}
		img = &still
	}
	return entry.encoder.Encode(w, img, opts.FormatOptions)
}

// EncodeBytes buffers an export, returning nil bytes on any error.
func EncodeBytes(img *Image, format string, options *EncodeOptions) ([]byte, error) {
	var buf bytes.Buffer
	if err := Encode(&buf, img, format, options); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// EncodeDataURLAs uses the encoder's first registered MIME type. Successful
// encoding does not imply that a browser can display the selected format.
func EncodeDataURLAs(img *Image, format string, options *EncodeOptions) (string, error) {
	info, err := ExportFormat(format)
	if err != nil {
		return "", &EncodeError{Format: normalizeExportName(format), Err: err}
	}
	data, err := EncodeBytes(img, info.Format, options)
	if err != nil {
		return "", err
	}
	return "data:" + info.MimeTypes[0] + ";base64," + base64.StdEncoding.EncodeToString(data), nil
}
