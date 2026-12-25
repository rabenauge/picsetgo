// Package nativeexport contains shared strict native-encoder boundaries.
package nativeexport

import (
	"image"
	"image/color"
	"io"
	"reflect"

	"github.com/rabenauge/picsetgo"
)

func Invalid(code, message string, x, y, width, height int) error {
	return &picsetgo.EncodeValidationError{Issues: []picsetgo.EncodeIssue{{
		Code: code, Message: message, X: x, Y: y, Width: width, Height: height,
	}}}
}

// NilWriter reports whether w is nil or holds a typed nil writer.
// Callers retain responsibility for their own validation errors and order.
func NilWriter(w io.Writer) bool {
	if w == nil {
		return true
	}
	v := reflect.ValueOf(w)
	switch v.Kind() {
	case reflect.Pointer, reflect.Map, reflect.Slice, reflect.Interface, reflect.Func, reflect.Chan:
		return v.IsNil()
	}
	return false
}

// Write detects a writer that reports an incomplete write without an error.
func Write(w io.Writer, data []byte) error {
	n, err := w.Write(data)
	if err == nil && n != len(data) {
		return io.ErrShortWrite
	}
	return err
}

// OverWhite composites a color against white for opaque 8-bit formats.
func OverWhite(c color.Color) color.RGBA {
	r, g, b, a := c.RGBA()
	white := 0xffff - a
	return color.RGBA{R: uint8((r + white) >> 8), G: uint8((g + white) >> 8), B: uint8((b + white) >> 8), A: 255}
}

// Color8 rejects precision loss rather than silently rounding 16-bit channels.
// Hidden RGB is immaterial for a fully transparent pixel.
func Color8(c color.Color) (color.NRGBA, bool) {
	if c == nil {
		return color.NRGBA{}, false
	}
	value := reflect.ValueOf(c)
	if value.Kind() == reflect.Pointer && value.IsNil() {
		return color.NRGBA{}, false
	}
	r, g, b, a := c.RGBA()
	if a == 0 {
		return color.NRGBA{}, true
	}
	// At full opacity premultiplied and straight RGB have the same value.
	if a != 65535 || r%257 != 0 || g%257 != 0 || b%257 != 0 {
		return color.NRGBA{}, false
	}
	return color.NRGBA{uint8(r / 257), uint8(g / 257), uint8(b / 257), 255}, true
}

// NilImage reports whether an image is nil or holds a typed nil.
func NilImage(img image.Image) bool {
	if img == nil {
		return true
	}
	value := reflect.ValueOf(img)
	switch value.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		return value.IsNil()
	}
	return false
}
