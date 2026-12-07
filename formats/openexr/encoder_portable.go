//go:build !unix && !windows

package openexr

import "encoding/binary"

// The pinned go-openexr container writer shares a package with mmap APIs
// unavailable here. Write the single-part header and chunk offsets locally.
// FLOAT packing and the library's ZIP compression are shared by all targets.
type portableScanlineWriter struct {
	buf             *scanlineBuffer
	nextOffsetEntry int
}

func newScanlineWriter(w *scanlineBuffer, names []string, data, display box2i) (scanlineWriter, error) {
	var channels []byte
	for _, name := range names {
		channels = append(channels, name...)
		channels = append(channels, 0)
		channels = binary.LittleEndian.AppendUint32(channels, uint32(pixelFloat))
		channels = binary.LittleEndian.AppendUint32(channels, 0) // pLinear and reserved bytes
		channels = binary.LittleEndian.AppendUint32(channels, 1) // X sampling
		channels = binary.LittleEndian.AppendUint32(channels, 1) // Y sampling
	}
	channels = append(channels, 0)
	header := []byte{0x76, 0x2f, 0x31, 0x01, 2, 0, 0, 0}
	appendAttr := func(name, kind string, value []byte) {
		header = append(header, name...)
		header = append(header, 0)
		header = append(header, kind...)
		header = append(header, 0)
		header = binary.LittleEndian.AppendUint32(header, uint32(len(value)))
		header = append(header, value...)
	}
	window := func(b box2i) []byte {
		var box []byte
		for _, coord := range []int32{b.Min.X, b.Min.Y, b.Max.X, b.Max.Y} {
			box = binary.LittleEndian.AppendUint32(box, uint32(coord))
		}
		return box
	}
	one := []byte{0, 0, 128, 63}
	appendAttr("channels", "chlist", channels)
	appendAttr("compression", "compression", []byte{byte(compressionZIP)})
	appendAttr("dataWindow", "box2i", window(data))
	appendAttr("displayWindow", "box2i", window(display))
	appendAttr("lineOrder", "lineOrder", []byte{0})
	appendAttr("pixelAspectRatio", "float", one)
	appendAttr("screenWindowCenter", "v2f", make([]byte, 8))
	appendAttr("screenWindowWidth", "float", one)
	header = append(header, 0)
	file := &portableScanlineWriter{buf: w, nextOffsetEntry: len(header)}
	_, height, _ := windowSize(data)
	_, err := w.Write(append(header, make([]byte, ((height+zipScanlines-1)/zipScanlines)*8)...))
	return file, err
}

func (w *portableScanlineWriter) WriteChunk(y int32, data []byte) error {
	binary.LittleEndian.PutUint64(w.buf.data[w.nextOffsetEntry:], uint64(w.buf.pos))
	w.nextOffsetEntry += 8
	var chunkHeader [8]byte
	binary.LittleEndian.PutUint32(chunkHeader[:4], uint32(y))
	binary.LittleEndian.PutUint32(chunkHeader[4:], uint32(len(data)))
	if _, err := w.buf.Write(chunkHeader[:]); err != nil {
		return err
	}
	_, err := w.buf.Write(data)
	return err
}

func (*portableScanlineWriter) Close() error { return nil }
