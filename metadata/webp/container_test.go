package webp

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"testing"
)

func testRIFFChunk(id string, payload []byte) []byte {
	p := make([]byte, 8+len(payload)+len(payload)%2)
	copy(p, id)
	binary.LittleEndian.PutUint32(p[4:], uint32(len(payload)))
	copy(p[8:], payload)
	return p
}

func testRIFF(chunks ...[]byte) []byte {
	data := append([]byte("RIFF\x00\x00\x00\x00WEBP"), bytes.Join(chunks, nil)...)
	binary.LittleEndian.PutUint32(data[4:], uint32(len(data)-8))
	return data
}

// Both bitstreams contain only headers. A metadata reader can report their
// dimensions even though there are no compressed pixels to decode.
var riffVP8 = testRIFFChunk("VP8 ", []byte{0x10, 0, 0, 0x9d, 1, 0x2a, 2, 0, 3, 0})
var riffVP8L = testRIFFChunk("VP8L", []byte{0x2f, 1, 0x80, 0, 0x10})

func riffVP8X(flags byte, w, h int) []byte {
	return testRIFFChunk("VP8X", []byte{flags, 0, 0, 0, byte(w - 1), byte((w - 1) >> 8), byte((w - 1) >> 16), byte(h - 1), byte((h - 1) >> 8), byte((h - 1) >> 16)})
}

func riffFrame(x, y, w, h byte, chunks ...[]byte) []byte {
	header := []byte{x, 0, 0, y, 0, 0, w - 1, 0, 0, h - 1, 0, 0, 0, 0, 0, 0xfc}
	return testRIFFChunk("ANMF", append(header, bytes.Join(chunks, nil)...))
}

func TestRIFFReadsHeaderDimensionsAndPreservesChunks(t *testing.T) {
	ext := testRIFFChunk("VP8X", []byte{0xff, 9, 8, 7, 3, 0, 0, 4, 0, 0, 0xee})
	exif := testRIFFChunk("EXIF", []byte{4})
	icc := testRIFFChunk("ICCP", []byte{6})
	unknown := testRIFFChunk("abcd", []byte{0xff})
	anim := testRIFFChunk("ANIM", make([]byte, 6))
	frame := riffFrame(1, 1, 2, 3, unknown, riffVP8L)
	for _, test := range []struct {
		name   string
		chunks [][]byte
		w, h   int
		alpha  bool
		count  int
	}{
		{"lossy", [][]byte{riffVP8}, 2, 3, false, 1},
		{"lossless", [][]byte{riffVP8L}, 2, 3, true, 1},
		{"extended", [][]byte{exif, unknown, ext, icc, icc, anim, frame, exif, testRIFFChunk("XMP ", nil)}, 4, 5, true, 11},
		{"uncompressed ALPH", [][]byte{riffVP8X(0x10, 2, 3), testRIFFChunk("ALPH", []byte{0xc0, 0, 1, 2, 3, 4, 5}), unknown, riffVP8}, 2, 3, true, 4},
		{"ignored ANIM", [][]byte{riffVP8X(0, 2, 3), testRIFFChunk("ANIM", nil), riffVP8}, 2, 3, false, 3},
	} {
		t.Run(test.name, func(t *testing.T) {
			src := append(testRIFF(test.chunks...), []byte("trailer")...)
			c, err := parseContainer(context.Background(), src)
			if err != nil {
				t.Fatal(err)
			}
			if c.width != test.w || c.height != test.h || c.alpha != test.alpha || c.chunkCount != test.count || string(c.trailer) != "trailer" {
				t.Fatalf("read %dx%d alpha=%v, count %d, trailer %q", c.width, c.height, c.alpha, c.chunkCount, c.trailer)
			}
			if len(c.chunks) != len(test.chunks) {
				t.Fatalf("indexed %d chunks", len(c.chunks))
			}
			for i, raw := range test.chunks {
				n := binary.LittleEndian.Uint32(raw[4:])
				if c.chunks[i].kind != string(raw[:4]) || !bytes.Equal(c.chunks[i].raw, raw) || !bytes.Equal(c.chunks[i].data, raw[8:8+n]) {
					t.Errorf("chunk %d differs", i)
				}
			}
		})
	}
}

func TestRIFFRejectsMalformedStructure(t *testing.T) {
	x := riffVP8X(0, 2, 3)
	ax := riffVP8X(2, 4, 5)
	anim := testRIFFChunk("ANIM", make([]byte, 6))
	frame := riffFrame(1, 1, 2, 3, riffVP8L)
	size := func(data []byte, n uint32) []byte {
		p := bytes.Clone(data)
		binary.LittleEndian.PutUint32(p[4:], n)
		return p
	}
	badPad := bytes.Clone(riffVP8L)
	badPad[len(badPad)-1] = 4
	for name, data := range map[string][]byte{
		"incomplete header":            []byte("RIFF"),
		"wrong signature":              []byte("RIFX\x04\x00\x00\x00WAVE"),
		"no image":                     testRIFF(),
		"invalid RIFF size":            size(testRIFF(riffVP8), 3),
		"overlarge RIFF size":          size(testRIFF(riffVP8), 0xfffffff8),
		"incomplete chunk":             testRIFF([]byte("abc")),
		"chunk crosses end":            testRIFF(size(riffVP8, 0xffffffff)),
		"missing pad":                  testRIFF(riffVP8L[:len(riffVP8L)-1]),
		"bad pad":                      testRIFF(badPad),
		"short VP8X":                   testRIFF(testRIFFChunk("VP8X", make([]byte, 9)), riffVP8),
		"canvas area overflow":         testRIFF(riffVP8X(2, 65536, 65536), anim, frame),
		"short VP8L":                   testRIFF(testRIFFChunk("VP8L", []byte{0x2f})),
		"VP8L version":                 testRIFF(testRIFFChunk("VP8L", []byte{0x2f, 0, 0, 0, 0x20})),
		"wrong VP8L signature":         testRIFF(testRIFFChunk("VP8L", []byte{0, 1, 0, 0, 0})),
		"short VP8":                    testRIFF(testRIFFChunk("VP8 ", make([]byte, 9))),
		"non keyframe":                 testRIFF(testRIFFChunk("VP8 ", []byte{0x11, 0, 0, 0x9d, 1, 0x2a, 2, 0, 3, 0})),
		"bad VP8 sync":                 testRIFF(testRIFFChunk("VP8 ", []byte{0x10, 0, 0, 0, 1, 0x2a, 2, 0, 3, 0})),
		"zero width":                   testRIFF(testRIFFChunk("VP8 ", []byte{0x10, 0, 0, 0x9d, 1, 0x2a, 0, 0, 3, 0})),
		"truncated partition":          testRIFF(testRIFFChunk("VP8 ", []byte{0x30, 0, 0, 0x9d, 1, 0x2a, 2, 0, 3, 0})),
		"still canvas mismatch":        testRIFF(riffVP8X(0, 4, 5), riffVP8),
		"repeated image":               testRIFF(riffVP8, riffVP8L),
		"misplaced VP8X":               testRIFF(riffVP8, x),
		"second VP8X":                  testRIFF(x, x, riffVP8),
		"missing EXIF":                 testRIFF(riffVP8X(8, 2, 3), riffVP8),
		"missing ICC flag":             testRIFF(x, testRIFFChunk("ICCP", nil), riffVP8),
		"misplaced ICC":                testRIFF(riffVP8X(32, 2, 3), riffVP8, testRIFFChunk("ICCP", nil)),
		"metadata in simple image":     testRIFF(riffVP8, testRIFFChunk("EXIF", nil)),
		"empty ALPH":                   testRIFF(riffVP8X(16, 2, 3), testRIFFChunk("ALPH", nil), riffVP8),
		"raw ALPH size":                testRIFF(riffVP8X(16, 2, 3), testRIFFChunk("ALPH", []byte{0, 1}), riffVP8),
		"ALPH after image":             testRIFF(riffVP8X(16, 2, 3), riffVP8, testRIFFChunk("ALPH", []byte{1, 1})),
		"ALPH plus lossless":           testRIFF(riffVP8X(16, 2, 3), testRIFFChunk("ALPH", []byte{1, 1}), riffVP8L),
		"missing ANIM":                 testRIFF(ax, frame),
		"missing frames":               testRIFF(ax, anim),
		"short ANIM":                   testRIFF(ax, testRIFFChunk("ANIM", nil), frame),
		"repeated ANIM":                testRIFF(ax, anim, anim, frame),
		"top level animated bitstream": testRIFF(ax, anim, frame, riffVP8L),
		"frame outside canvas":         testRIFF(ax, anim, riffFrame(2, 1, 2, 3, riffVP8L)),
		"frame dimensions disagree":    testRIFF(ax, anim, riffFrame(0, 0, 3, 3, riffVP8L)),
		"missing frame image":          testRIFF(ax, anim, riffFrame(0, 0, 2, 3)),
		"nested frame":                 testRIFF(ax, anim, riffFrame(0, 0, 2, 3, frame, riffVP8L)),
		"truncated frame chunk":        testRIFF(ax, anim, riffFrame(0, 0, 2, 3, riffVP8L[:8])),
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := parseContainer(context.Background(), data); err == nil {
				t.Fatal("accepted malformed input")
			}
		})
	}
}

func TestRIFFLimitsNestedChunkCountAndHonorsCancellation(t *testing.T) {
	unknown := bytes.Repeat(testRIFFChunk("skip", nil), maxChunks-3)
	src := testRIFF(riffVP8X(2, 2, 3), testRIFFChunk("ANIM", make([]byte, 6)), riffFrame(0, 0, 2, 3, riffVP8L, unknown))
	if _, err := parseContainer(context.Background(), src); err == nil {
		t.Fatal("accepted excess nested chunks")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := parseContainer(ctx, src); !errors.Is(err, context.Canceled) {
		t.Errorf("canceled parse returned %v", err)
	}
}
