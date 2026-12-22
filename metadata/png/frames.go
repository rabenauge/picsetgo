package png

import (
	"bytes"
	"context"
	"encoding/binary"
	"hash/crc32"

	"github.com/rabenauge/picsetgo/metadata"
)

// FrameIndex returns playback headers, a standalone PNG reader for the
// frame rectangles, and whether IDAT is a separate default image.
func FrameIndex(data []byte) (*metadata.AnimationMetadata, func(int) []byte, bool, error) {
	if !bytes.Contains(data, []byte("acTL")) {
		return nil, nil, false, nil
	}
	d, err := parse(context.Background(), data, false)
	if err != nil || d.actl == nil {
		return nil, nil, false, err
	}
	m := &metadata.Metadata{Width: d.width, Height: d.height, Technical: &d.tech}
	d.playback(m)
	be := binary.BigEndian
	var starts []int
	var palette, alpha []byte
	poster := false
	// parse has already checked chunk lengths, sequence numbers and CRCs.
	for pos := 33; pos < len(data); {
		end := pos + 12 + int(be.Uint32(data[pos:]))
		switch string(data[pos+4 : pos+8]) {
		case "PLTE":
			palette = data[pos:end]
		case "tRNS":
			alpha = data[pos:end]
		case "fcTL":
			starts = append(starts, pos)
		case "IDAT":
			poster = len(starts) == 0
		case "IEND":
			starts = append(starts, pos)
			pos = len(data)
			continue
		}
		pos = end
	}
	return m.Animation, func(i int) []byte {
		if i < 0 || i >= len(d.frames) {
			return nil
		}
		out := bytes.Clone(data[:33])
		copy(out[16:24], d.frames[i][8:16])
		be.PutUint32(out[29:], crc32.ChecksumIEEE(out[12:29]))
		out = append(out, palette...)
		out = append(out, alpha...)
		for pos := starts[i]; pos < starts[i+1]; {
			end := pos + 12 + int(be.Uint32(data[pos:]))
			switch string(data[pos+4 : pos+8]) {
			case "IDAT":
				out = append(out, data[pos:end]...)
			case "fdAT":
				out = be.AppendUint32(out, uint32(end-pos-16))
				start := len(out)
				out = append(out, "IDAT"...)
				out = append(out, data[pos+12:end-4]...)
				out = be.AppendUint32(out, crc32.ChecksumIEEE(out[start:]))
			}
			pos = end
		}
		return append(out, data[starts[len(d.frames)]:starts[len(d.frames)]+12]...)
	}, poster, nil
}
