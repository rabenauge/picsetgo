package jpeg_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	stdjpeg "image/jpeg"
	"testing"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/formats/jpeg"
	"github.com/rabenauge/picsetgo/metadata"
	jpegmeta "github.com/rabenauge/picsetgo/metadata/jpeg"
)

func TestImportJPEGBySignature(t *testing.T) {
	src := image.NewGray(image.Rect(0, 0, 3, 2))
	for i := range src.Pix {
		src.Pix[i] = 128
	}
	var encoded bytes.Buffer
	if err := stdjpeg.Encode(&encoded, src, nil); err != nil {
		t.Fatal(err)
	}
	img, err := picsetgo.DecodeBySignature(encoded.Bytes())
	if err != nil || img == nil {
		t.Fatalf("JPEG signature decode = %v, %v", img, err)
	}
	if img.Format != "jpeg" || img.Bounds() != src.Bounds() || img.At(2, 1) != (color.Gray{Y: 128}) {
		t.Fatalf("format %s, bounds %v, pixel %v", img.Format, img.Bounds(), img.At(2, 1))
	}
}

func taggedJPEG(t *testing.T, order binary.ByteOrder, orientation uint16) []byte {
	t.Helper()
	src := image.NewGray(image.Rect(0, 0, 3, 2))
	copy(src.Pix, []byte{0, 48, 96, 144, 192, 240})
	var buf bytes.Buffer
	if err := stdjpeg.Encode(&buf, src, &stdjpeg.Options{Quality: 100}); err != nil {
		t.Fatal(err)
	}
	// APP1 contains a single SHORT in IFD0, followed by a null IFD link.
	b := []byte("\xff\xd8\xff\xe1\x00\x22Exif\x00\x00")
	dir := make([]byte, 26)
	if order == binary.BigEndian {
		copy(dir, "MM")
	} else {
		copy(dir, "II")
	}
	order.PutUint16(dir[2:], 42)
	order.PutUint32(dir[4:], 8)
	order.PutUint16(dir[8:], 1)
	order.PutUint16(dir[10:], 0x112)
	order.PutUint16(dir[12:], 3)
	order.PutUint32(dir[14:], 1)
	order.PutUint16(dir[18:], orientation)
	return append(append(b, dir...), buf.Bytes()[2:]...)
}

func TestPreviewEXIFOrientation(t *testing.T) {
	for i, indices := range [][6]int{
		{0, 1, 2, 3, 4, 5}, {2, 1, 0, 5, 4, 3}, {5, 4, 3, 2, 1, 0}, {3, 4, 5, 0, 1, 2},
		{0, 3, 1, 4, 2, 5}, {3, 0, 4, 1, 5, 2}, {5, 2, 4, 1, 3, 0}, {2, 5, 1, 4, 0, 3},
	} {
		for _, order := range []binary.ByteOrder{binary.LittleEndian, binary.BigEndian} {
			data := taggedJPEG(t, order, uint16(i+1))
			before := bytes.Clone(data)
			stored, err := picsetgo.DecodeWithLimits(data, picsetgo.DecodeLimits{MaxWidth: 3, MaxHeight: 2})
			if err != nil || stored.Bounds().Size() != image.Pt(3, 2) {
				t.Fatalf("stored size: %v", err)
			}
			plain, err := picsetgo.DecodePreviewBytes(t.Context(), data, picsetgo.PreviewOptions{})
			if err != nil || plain.Bounds() != stored.Bounds() || plain.At(0, 0) != stored.At(0, 0) {
				t.Fatalf("default preview changed: %v", err)
			}
			got, err := picsetgo.DecodePreview(t.Context(), bytes.NewReader(data), picsetgo.PreviewOptions{FullSize: true, AutoOrient: true})
			want := image.Pt(3, 2)
			if i+1 >= 5 {
				want = image.Pt(2, 3)
			}
			if err != nil || got.Bounds().Size() != want {
				t.Fatalf("orientation %d %v: expected %v, got %v, %v", i+1, order, want, got.Bounds(), err)
			}
			for j, k := range indices {
				if color.NRGBAModel.Convert(got.At(j%want.X, j/want.X)) != color.NRGBAModel.Convert(stored.At(k%3, k/3)) {
					t.Fatalf("orientation %d %v: incorrect pixel %d", i+1, order, j)
				}
			}
			if !bytes.Equal(data, before) {
				t.Fatal("modified JPEG input")
			}
		}
	}
}

func TestPreviewEXIFFitAndLimits(t *testing.T) {
	b := taggedJPEG(t, binary.BigEndian, 6)
	// The six displayed pixels fit in 24 bytes, but image/jpeg retains an 8x8 gray block.
	o := picsetgo.PreviewOptions{AutoOrient: true, MaxWidth: 2, MaxHeight: 3, MaxPixels: 6, MaxDecodedBytes: 64}
	got, err := picsetgo.DecodePreviewBytes(t.Context(), b, o)
	if err != nil || got.Bounds().Size() != image.Pt(2, 3) {
		t.Fatalf("portrait fit: %v %v", got.Bounds(), err)
	}
	o.MaxDecodedBytes--
	if _, err := picsetgo.DecodePreviewBytes(t.Context(), b, o); !errors.Is(err, picsetgo.ErrDecodeLimit) {
		t.Fatalf("byte budget: %v", err)
	}
	for _, value := range []uint16{0, 9, 65535} {
		b := taggedJPEG(t, binary.LittleEndian, value)
		got, err := picsetgo.DecodePreviewBytes(t.Context(), b, picsetgo.PreviewOptions{AutoOrient: true})
		if err != nil || got.Bounds().Size() != image.Pt(3, 2) {
			t.Fatalf("invalid orientation %d: %v", value, err)
		}
	}
}

type cancelOnPixelRead struct {
	image.Image
	cancel context.CancelFunc
}

func (im cancelOnPixelRead) At(x, y int) color.Color {
	im.cancel()
	return im.Image.At(x, y)
}

func TestPreviewEXIFCancelledDuringRotation(t *testing.T) {
	swap, turn := (jpeg.Decoder{}).PreviewTransform(taggedJPEG(t, binary.BigEndian, 6))
	if !swap || turn == nil {
		t.Fatal("missing portrait transform")
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	src := cancelOnPixelRead{image.NewGray(image.Rect(0, 0, 160, 80)), cancel}
	got, err := turn(ctx, src)
	if got != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled rotation: got image=%t, err=%v", got != nil, err)
	}
}

func TestColorJPEGBlockBudget(t *testing.T) {
	var buf bytes.Buffer
	if err := stdjpeg.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 5, 3)), nil); err != nil {
		t.Fatal(err)
	}
	// One 4:2:0 MCU contains four luma and two chroma blocks.
	if _, err := picsetgo.DecodeWithLimits(buf.Bytes(), picsetgo.DecodeLimits{MaxDecodedBytes: 383}); !errors.Is(err, picsetgo.ErrDecodeLimit) {
		t.Fatal(err)
	}
	if _, err := picsetgo.DecodeWithLimits(buf.Bytes(), picsetgo.DecodeLimits{MaxDecodedBytes: 384}); err != nil {
		t.Fatal(err)
	}
}

func TestCollectionEXIFThumbnail(t *testing.T) {
	var buf bytes.Buffer
	if err := stdjpeg.Encode(&buf, image.NewGray(image.Rect(0, 0, 2, 1)), nil); err != nil {
		t.Fatal(err)
	}
	b := make([]byte, 44)
	copy(b, "II\x2a\x00")
	le := binary.LittleEndian
	le.PutUint32(b[4:], 8)
	le.PutUint32(b[10:], 14)
	le.PutUint16(b[14:], 2)
	for i, v := range []int{44, buf.Len()} {
		row := b[16+i*12:]
		le.PutUint16(row, uint16(513+i))
		le.PutUint16(row[2:], 4)
		le.PutUint32(row[4:], 1)
		le.PutUint32(row[8:], uint32(v))
	}
	b = append(b, buf.Bytes()...)
	data := binary.BigEndian.AppendUint16([]byte{255, 216, 255, 225}, uint16(len(b)+8))
	data = append(data, "Exif\x00\x00"...)
	data = append(data, b...)
	data = append(data, buf.Bytes()[2:]...)
	c, err := picsetgo.OpenCollectionBytes(data)
	if err != nil || c.Len() != 2 {
		t.Fatalf("thumbnail: %v", err)
	}
	defer c.Close()
	m, err := (jpegmeta.Adapter{}).Read(t.Context(), bytes.NewReader(data))
	if err != nil || len(m.Previews) != 1 {
		t.Fatalf("preview read: %+v, %v", m, err)
	}
	p := m.Previews[0]
	if p.Valid != nil || p.Offset == nil || p.Type != metadata.PreviewThumbnail || !bytes.Equal(data[*p.Offset:*p.Offset+p.Size], buf.Bytes()) {
		t.Fatalf("bad preview: %+v", p)
	}
	_, verified, err := c.DecodeEmbedded(metadata.PreviewThumbnail, 8, 8, picsetgo.DecodeLimits{})
	if err != nil || verified.Valid == nil || !*verified.Valid {
		t.Fatalf("decode: %+v, %v", verified, err)
	}
	if _, err = c.Decode(1); err != nil {
		t.Fatal(err)
	}
}
