package gif

import (
	"bytes"
	"context"

	"github.com/rabenauge/picsetgo/metadata"
)

// FrameIndex returns playback headers and a lazy reader for standalone GIF
// rectangles. A still image has no playback index.
func FrameIndex(data []byte) (*metadata.AnimationMetadata, func(int) []byte, error) {
	ctx := context.Background()
	d, err := parse(ctx, data)
	if err != nil {
		return nil, nil, err
	}
	m := &metadata.Metadata{Width: d.width, Height: d.height}
	d.playback(m, data)
	return m.Animation, func(i int) []byte {
		if i < 0 || i >= len(d.frames) {
			return nil
		}
		f := d.frames[i]
		end, _ := skipImage(ctx, data, f.start+1, d.width, d.height) // validated during scan
		buf := bytes.Clone(data[:d.headerEnd])
		if f.control != 0 {
			buf = append(buf, data[f.control:f.control+8]...)
		}
		buf = append(buf, data[f.start:end]...)
		return append(buf, 0x3b)
	}, nil
}
