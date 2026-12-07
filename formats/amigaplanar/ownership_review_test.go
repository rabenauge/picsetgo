package amigaplanar_test

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"io"
	"reflect"
	"testing"

	planar "github.com/rabenauge/picsetgo/formats/amigaplanar"
	"github.com/rabenauge/picsetgo/formats/amigaraw"
	"github.com/rabenauge/picsetgo/formats/iff"
)

type nilMapWriter map[string]int

func (nilMapWriter) Write([]byte) (int, error) { panic("nil map writer called") }

type nilSliceWriter []byte

func (nilSliceWriter) Write([]byte) (int, error) { panic("nil slice writer called") }

type nilFuncWriter func([]byte) (int, error)

func (nilFuncWriter) Write([]byte) (int, error) { panic("nil function writer called") }

type nilChanWriter chan []byte

func (nilChanWriter) Write([]byte) (int, error) { panic("nil channel writer called") }

func TestAmigaEncodersRejectNilWritersBeforeWriting(t *testing.T) {
	raster := planar.Raster{Width: 1, Height: 1, Indices: []byte{0}, Palette: []color.NRGBA{{A: 255}}}
	for _, writer := range []io.Writer{nil, (*bytes.Buffer)(nil), nilMapWriter(nil), nilSliceWriter(nil), nilFuncWriter(nil), nilChanWriter(nil)} {
		for _, encoder := range []struct {
			name string
			call func(io.Writer) error
		}{
			{"planar", func(w io.Writer) error {
				return planar.WritePlanar(context.Background(), w, raster, planar.Profile{}, "")
			}},
			{"raw", func(w io.Writer) error {
				return amigaraw.EncodeContext(context.Background(), w, raster, planar.Profile{}, "")
			}},
			{"ilbm", func(w io.Writer) error {
				return iff.EncodeIndexedContext(context.Background(), w, raster, planar.Profile{}, "")
			}},
			{"ilbm-byterun1", func(w io.Writer) error {
				return iff.EncodeIndexedContext(context.Background(), w, raster, planar.Profile{}, "byterun1")
			}},
		} {
			name := "nil-interface"
			if writer != nil {
				name = reflect.TypeOf(writer).String()
			}
			t.Run(encoder.name+"/"+name, func(t *testing.T) {
				defer func() {
					if value := recover(); value != nil {
						t.Fatalf("nil writer invoked: %v", value)
					}
				}()
				if err := encoder.call(writer); !errors.Is(err, planar.ErrInvalid) {
					t.Fatalf("nil writer error = %v, want ErrInvalid", err)
				}
			})
		}
	}
}

type lastPixelCancelImage struct{ cancel context.CancelFunc }

func (lastPixelCancelImage) Bounds() image.Rectangle     { return image.Rect(0, 0, 1, 1) }
func (lastPixelCancelImage) ColorModel() color.Model     { return color.NRGBAModel }
func (img lastPixelCancelImage) At(int, int) color.Color { img.cancel(); return color.NRGBA{A: 255} }

func TestAmigaPreparationCancellationAtLastPixelDiscardsResult(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	got, err := planar.PrepareContext(ctx, lastPixelCancelImage{cancel}, nil, planar.Profile{}, 0)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("last-pixel cancellation error = %v, want context.Canceled", err)
	}
	if !reflect.DeepEqual(got, planar.Raster{}) {
		t.Errorf("cancelled preparation returned an owned raster: %+v", got)
	}
}
