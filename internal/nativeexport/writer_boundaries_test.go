package nativeexport_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"io"
	"reflect"
	"testing"

	"github.com/rabenauge/picsetgo"
	planar "github.com/rabenauge/picsetgo/formats/amigaplanar"
	"github.com/rabenauge/picsetgo/formats/atari8"
	"github.com/rabenauge/picsetgo/formats/atarist"
	"github.com/rabenauge/picsetgo/formats/c64bitmap"
	"github.com/rabenauge/picsetgo/formats/doodle"
	"github.com/rabenauge/picsetgo/formats/iff"
	"github.com/rabenauge/picsetgo/formats/netpbm"
	"github.com/rabenauge/picsetgo/formats/zxspectrum"
)

func TestEncoderNilWriterErrorsAndPrecedence(t *testing.T) {
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	for _, encoder := range []struct {
		name              string
		encode            func(context.Context, io.Writer) error
		missing, typedNil error
		nilContext        error
		writerFirst       bool
	}{
		{"planar", func(ctx context.Context, w io.Writer) error {
			return planar.WritePlanar(ctx, w, planar.Raster{}, planar.Profile{}, "invalid")
		}, fmt.Errorf("%w: row stream needs writer", planar.ErrInvalid), nil, nil, true},
		{"ilbm", func(ctx context.Context, w io.Writer) error {
			return iff.EncodeIndexedContext(ctx, w, planar.Raster{}, planar.Profile{}, "invalid")
		}, planar.ErrInvalid, nil, nil, true},
		{"atari-st", func(ctx context.Context, w io.Writer) error {
			_, err := atarist.EncodeContext(ctx, w, atarist.Raster{}, "invalid", atarist.EncodeOptions{})
			return err
		}, errors.New("atarist: encoding needs context and writer"), nil, nil, true},
		{"c64", func(ctx context.Context, w io.Writer) error {
			return c64bitmap.EncodeContext(ctx, w, c64bitmap.Raster{}, "invalid")
		}, errors.New("c64 bitmap: missing writer"), errors.New("c64 bitmap: nil writer"), errors.New("c64 bitmap: missing context"), false},
		{"netpbm", func(ctx context.Context, w io.Writer) error {
			return netpbm.EncodeSamplesContext(ctx, w, nil, netpbm.SampleEncodeOptions{})
		}, &netpbm.SampleError{Code: "VALIDATION_FAILED", Message: "nil writer"}, nil, &netpbm.SampleError{Code: "VALIDATION_FAILED", Message: "nil context"}, false},
		{"atari8", func(ctx context.Context, w io.Writer) error {
			_, err := atari8.EncodeContext(ctx, w, nil, atari8.EncodeOptions{})
			return err
		}, errors.New("atari8: missing writer"), nil, errors.New("atari8: missing context"), false},
		{"spectrum", func(ctx context.Context, w io.Writer) error {
			_, err := zxspectrum.EncodeContext(ctx, w, nil, zxspectrum.EncodeOptions{})
			return err
		}, errors.New("zxspectrum: missing writer"), nil, errors.New("zxspectrum: missing context"), false},
	} {
		t.Run(encoder.name, func(t *testing.T) {
			for _, w := range []io.Writer{nil, (*bytes.Buffer)(nil), mapWriter(nil), sliceWriter(nil), funcWriter(nil), chanWriter(nil)} {
				want := encoder.missing
				if w != nil && encoder.typedNil != nil {
					want = encoder.typedNil
				}
				for _, ctx := range []context.Context{context.Background(), canceled, nil} {
					expected := want
					if !encoder.writerFirst {
						if ctx == nil {
							expected = encoder.nilContext
						} else if ctx.Err() != nil {
							expected = context.Canceled
						}
					}
					err := encoder.encode(ctx, w)
					if err == nil || err.Error() != expected.Error() || reflect.TypeOf(err) != reflect.TypeOf(expected) {
						t.Fatalf("context %v, writer %T: error = %T %v, want %T %v", ctx, w, err, err, expected, expected)
					}
					if errors.Is(expected, planar.ErrInvalid) && !errors.Is(err, planar.ErrInvalid) {
						t.Fatalf("lost planar error identity: %v", err)
					}
					if expected == context.Canceled && err != context.Canceled {
						t.Fatalf("lost cancellation identity: %v", err)
					}
				}
			}
		})
	}
}

func TestDoodleNilWriterErrorsAndOptionPrecedence(t *testing.T) {
	img := &picsetgo.Image{Image: image.NewNRGBA(image.Rect(0, 0, 1, 1))}
	for _, w := range []io.Writer{nil, (*bytes.Buffer)(nil), mapWriter(nil), sliceWriter(nil), funcWriter(nil), chanWriter(nil)} {
		err := (doodle.Encoder{}).Encode(w, img, nil)
		var validation *picsetgo.EncodeValidationError
		if !errors.Is(err, picsetgo.ErrInvalidEncodeOptions) || !errors.As(err, &validation) || len(validation.Issues) != 1 || validation.Issues[0].Message != "Doodle requires a writer and image" {
			t.Fatalf("writer %T: error = %v, want Doodle writer/image validation", w, err)
		}
		err = (doodle.Encoder{}).Encode(w, img, 42)
		if !errors.Is(err, picsetgo.ErrInvalidEncodeOptions) || errors.As(err, &validation) {
			t.Fatalf("writer %T: error = %v, want invalid option type before writer validation", w, err)
		}
	}
}
