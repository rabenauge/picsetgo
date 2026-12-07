//go:build unix || windows

package openexr

import codec "github.com/mrjoshuak/go-openexr/exr"

func newScanlineWriter(w *scanlineBuffer, names []string, data, display box2i) (scanlineWriter, error) {
	width, height, _ := windowSize(data)
	h := codec.NewScanlineHeader(width, height)
	window := func(b box2i) codec.Box2i {
		return codec.Box2i{
			Min: codec.V2i{X: b.Min.X, Y: b.Min.Y},
			Max: codec.V2i{X: b.Max.X, Y: b.Max.Y},
		}
	}
	h.SetDataWindow(window(data))
	h.SetDisplayWindow(window(display))
	h.SetCompression(codec.CompressionZIP)
	channels := codec.NewChannelList()
	for _, name := range names {
		channels.Add(codec.NewChannel(name, codec.PixelTypeFloat))
	}
	h.SetChannels(channels)
	return codec.NewWriter(w, h)
}
