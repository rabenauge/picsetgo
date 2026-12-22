package openexr

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"

	"github.com/rabenauge/picsetgo"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

func (d Decoder) Decode(data []byte) (*picsetgo.Image, error) {
	return d.DecodeLimited(data, picsetgo.DecodeLimits{})
}

func (d Decoder) DecodeLimited(data []byte, limits picsetgo.DecodeLimits) (*picsetgo.Image, error) {
	if !d.Match(data) {
		return nil, errors.New("not an OpenEXR image")
	}
	if len(data) > imagelimit.MaxBytes {
		return nil, errors.New("OpenEXR input size limit exceeded")
	}
	raw, h, err := readHeader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	names, err := selectChannels(h)
	if err != nil {
		return nil, err
	}
	if err = validateChunks(data, len(raw), h); err != nil {
		return nil, err
	}
	width, height, _ := windowSize(h.DataWindow())
	dw := h.DataWindow()
	planes := make(map[string][]float32)
	for _, name := range names {
		if name != "" {
			planes[name] = nil
		}
	}
	// Grayscale may share one plane across all three display channels.
	if err := limits.CheckRaster(width, height, len(planes)*4); err != nil {
		return nil, err
	}
	for name := range planes {
		planes[name] = make([]float32, width*height)
	}
	nonfinite, err := readPixels(data, len(raw), h, planes)
	if err != nil {
		return nil, err
	}
	img := &FloatImage{Rect: image.Rect(0, 0, width, height), R: planes[names[0]], G: planes[names[1]], B: planes[names[2]], A: planes[names[3]]}
	channelTypes := make(map[string]string)
	for i := 0; i < h.Channels().Len(); i++ {
		ch := h.Channels().At(i)
		channelTypes[ch.Name] = ch.Type.String()
	}
	warnings := []string{"OpenEXR image.Image/PNG output is a Reinhard-tonemapped sRGB preview; native HDR samples remain in *openexr.FloatImage."}
	if len(planes) < h.Channels().Len() {
		warnings = append(warnings, "Additional OpenEXR channels were not imported.")
	}
	if h.Has("chromaticities") {
		warnings = append(warnings, "OpenEXR chromaticities are not applied; the preview assumes linear sRGB/Rec.709 primaries.")
	}
	td := h.TileDescription()
	multipleLevels := td != nil && td.Mode != levelOne
	if multipleLevels {
		warnings = append(warnings, "Only the highest-resolution OpenEXR tile level was imported.")
	}
	if nonfinite > 0 {
		warnings = append(warnings, fmt.Sprintf("%d non-finite OpenEXR samples are preserved; the preview maps them to zero.", nonfinite))
	}
	box := func(w box2i) []int32 { return []int32{w.Min.X, w.Min.Y, w.Max.X, w.Max.Y} }
	meta := map[string]any{
		"width": width, "height": height, "compression": h.Compression().String(), "tiled": h.IsTiled(),
		"channels": channelTypes, "selectedChannels": names,
		"dataWindow": box(dw), "displayWindow": box(h.DisplayWindow()), "preview": "reinhard-srgb", "premultipliedAlpha": true,
	}
	if multipleLevels {
		meta["multipleTileLevels"] = true
	}
	if omitted := h.Channels().Len() - len(planes); omitted > 0 {
		meta["omittedChannels"] = omitted
	}
	return &picsetgo.Image{Image: img, Format: d.Format(), Warnings: warnings, Meta: meta}, nil
}

// DecodeConfig reads only the bounded header and reports the SDR preview model.
func DecodeConfig(r io.Reader) (image.Config, error) {
	_, h, err := readHeader(r)
	if err != nil {
		return image.Config{}, err
	}
	if _, err = selectChannels(h); err != nil {
		return image.Config{}, err
	}
	w, hgt, _ := windowSize(h.DataWindow())
	return image.Config{ColorModel: color.NRGBA64Model, Width: w, Height: hgt}, nil
}
