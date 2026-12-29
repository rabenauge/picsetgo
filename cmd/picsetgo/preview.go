package main

import (
	"bufio"
	"bytes"
	"fmt"
	"image"
	_ "image/png"
	"io"
	"os"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"golang.org/x/image/draw"
)

const pngSignature = "\x89PNG\r\n\x1a\n"

func decodeFileWithPNG(path string, playback bool) (*picsetgo.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var header [8]byte
	prefix, r, err := inputWithPrefix(f, header[:])
	if err != nil {
		return nil, err
	}
	if !bytes.Equal(prefix, []byte(pngSignature)) {
		return picsetgo.DecodeReader(r)
	}
	data, err := imagelimit.ReadInput(r)
	if err != nil {
		return nil, err
	}
	return decodeInput(data, playback)
}

func decodeInput(data []byte, playback bool) (*picsetgo.Image, error) {
	if playback && bytes.HasPrefix(data, []byte(pngSignature)) && bytes.Contains(data, []byte("acTL")) {
		return picsetgo.DecodeAnimation(data, picsetgo.DecodeLimits{})
	}
	return decodePreviewImage(data)
}

// Retain random access for regular files and leave the prefix unread in both cases.
func inputWithPrefix(f *os.File, header []byte) ([]byte, io.Reader, error) {
	if info, err := f.Stat(); err == nil && info.Mode().IsRegular() {
		if info.Size() > imagelimit.MaxBytes {
			return nil, nil, picsetgo.ErrInputTooLarge
		}
		n, err := f.ReadAt(header, 0)
		if err != nil && err != io.EOF {
			return nil, nil, err
		}
		return header[:n], f, nil
	}
	buffered := bufio.NewReaderSize(f, 16)
	prefix, err := buffered.Peek(len(header))
	if err != nil && err != io.EOF {
		return nil, nil, err
	}
	return prefix, buffered, nil
}

func decodePreviewImage(data []byte) (*picsetgo.Image, error) {
	var format string
	switch {
	case bytes.HasPrefix(data, []byte(pngSignature)):
		format = "png"
	case bytes.HasPrefix(data, []byte("\xff\xd8")):
		format = "jpeg"
	default:
		return picsetgo.Decode(data)
	}
	if img, err := picsetgo.DecodeBySignature(data); img != nil || err != nil {
		return img, err
	}
	img, err := decodePreviewStandard(data)
	if err != nil {
		return nil, &picsetgo.DecodeError{Format: format, Err: err}
	}
	return &picsetgo.Image{Format: format, Image: img}, nil
}

// Read ordinary PNG inputs and preview PNG or JPEG outputs.
func decodePreviewStandard(data []byte) (image.Image, error) {
	reader := bytes.NewReader(data)
	config, _, err := image.DecodeConfig(reader)
	if err != nil {
		return nil, err
	}
	if err := imagelimit.Dimensions(config.Width, config.Height); err != nil {
		return nil, err
	}
	if _, err := imagelimit.Bytes(config.Width, config.Height, 8); err != nil {
		return nil, err
	}
	reader.Reset(data)
	pixels, _, err := image.Decode(reader)
	return pixels, err
}

func showPreview(stdout, stderr io.Writer, src image.Image) int {
	if err := picsetgo.Encode(stdout, &picsetgo.Image{Image: fitPreview(src)}, "sixel", nil); err != nil {
		fmt.Fprintf(stderr, "error: preview: %v\n", err)
		return 1
	}
	n, err := io.WriteString(stdout, "\n")
	if err == nil && n != 1 {
		err = io.ErrShortWrite
	}
	if err != nil {
		fmt.Fprintf(stderr, "error: preview: %v\n", err)
		return 1
	}
	return 0
}

func fitPreview(src image.Image) image.Image {
	const maxWidth, maxHeight = 320, 240
	bounds := src.Bounds()
	w, h := int64(bounds.Dx()), int64(bounds.Dy())
	if w <= maxWidth && h <= maxHeight {
		return src
	}
	if w*maxHeight >= h*maxWidth {
		h, w = max(1, h*maxWidth/w), maxWidth
	} else {
		w, h = max(1, w*maxHeight/h), maxHeight
	}
	dst := image.NewNRGBA(image.Rect(0, 0, int(w), int(h)))
	draw.ApproxBiLinear.Scale(dst, dst.Bounds(), src, bounds, draw.Src, nil)
	return dst
}
