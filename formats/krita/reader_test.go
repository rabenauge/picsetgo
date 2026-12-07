package krita_test

import (
	"archive/zip"
	"bytes"
	"errors"
	"image"
	"io"
	"reflect"
	"testing"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/formats/krita"
)

func TestSeekableKritaReadsSavedCanvasWithoutLayerPayload(t *testing.T) {
	const prefix = "stream prefix"
	canvas := image.NewGray(image.Rect(0, 0, 2, 3))
	canvas.Pix[0] = 91
	data := archive(t,
		member{name: "mergedimage.png", data: projection(t, canvas), method: zip.Deflate},
		member{name: "layers/layer1", data: make([]byte, 2<<20), method: zip.Store},
		member{name: "mimetype", data: []byte(kritaMediaType), method: zip.Deflate},
	)
	directory, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	layer := directory.File[1]
	start, err := layer.DataOffset()
	if err != nil {
		t.Fatal(err)
	}
	newSource := func() *canvasReaderAt {
		r := &canvasReaderAt{
			Reader: bytes.NewReader(append([]byte(prefix), data...)),
			// Allow the ZIP reader's search for the central directory at EOF.
			layerEnd:   len(prefix) + int(start) + int(layer.CompressedSize64) - 64*1024,
			layerStart: len(prefix) + int(start),
		}
		if _, err := r.Seek(int64(len(prefix)), io.SeekStart); err != nil {
			t.Fatal(err)
		}
		return r
	}
	for _, tc := range []struct {
		name   string
		decode func(io.Reader) (image.Image, error)
	}{
		{"direct", krita.Decode},
		{"registry", func(r io.Reader) (image.Image, error) { return picsetgo.DecodeReader(r) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newSource()
			img, err := tc.decode(r)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(img.(*picsetgo.Image).Image, canvas) {
				t.Fatal("decoded pixels differ from saved canvas")
			}
			if r.bytesRead >= 128*1024 {
				t.Fatalf("read %d bytes from the archive", r.bytesRead)
			}
		})
	}
	cfg, err := krita.DecodeConfig(newSource())
	if err != nil || cfg.Width != 2 || cfg.Height != 3 {
		t.Fatalf("DecodeConfig = %+v, %v", cfg, err)
	}
}

type canvasReaderAt struct {
	*bytes.Reader
	layerStart, layerEnd int
	bytesRead            int
}

func (*canvasReaderAt) Read([]byte) (int, error) {
	return 0, errors.New("sequential read would buffer the ZIP archive")
}

func (r *canvasReaderAt) ReadAt(p []byte, offset int64) (int, error) {
	if offset < int64(r.layerEnd) && offset+int64(len(p)) > int64(r.layerStart) {
		return 0, errors.New("attempted to read the unrelated layer payload")
	}
	n, err := r.Reader.ReadAt(p, offset)
	r.bytesRead += n
	return n, err
}

func TestKritaReaderAtKeepsRecognizedErrorForMissingDirectory(t *testing.T) {
	mime := member{name: "mimetype", data: []byte(kritaMediaType), extra: []byte{0xfe, 0xca, 1, 0, 9}}
	data := archive(t, mime)
	headerLen := 30 + len(mime.name) + len(mime.extra) + len(mime.data)
	img, err := picsetgo.DecodeReader(bytes.NewReader(data[:headerLen]))
	var recognized *picsetgo.DecodeError
	if img != nil || !errors.As(err, &recognized) || recognized.Format != "krita" {
		t.Fatalf("truncated Krita archive returned %v, %v", img, err)
	}
}
