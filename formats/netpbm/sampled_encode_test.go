package netpbm

import (
	"bytes"
	"context"
	"errors"
	"io"
	"math"
	"testing"
)

type sampleShortWriter struct{}

func (sampleShortWriter) Write(p []byte) (int, error) { return len(p) / 2, nil }

type sampleFailWriter struct{ err error }

func (w sampleFailWriter) Write([]byte) (int, error) { return 0, w.err }

type sampleCancelWriter struct {
	out    bytes.Buffer
	cancel context.CancelFunc
}

func (w *sampleCancelWriter) Write(p []byte) (int, error) {
	n, e := w.out.Write(p)
	w.cancel()
	return n, e
}
func encodeTestSamples(t *testing.T) *SampledImage {
	t.Helper()
	s, e := DecodeSamplesContext(context.Background(), []byte("P2\n2 1\n255\n0 255"), PreviewOptions{})
	if e != nil {
		t.Fatal(e)
	}
	return s
}
func TestSampledEncodeWriterFailuresAndCancellation(t *testing.T) {
	s := encodeTestSamples(t)
	if e := EncodeSamplesContext(context.Background(), sampleShortWriter{}, s, SampleEncodeOptions{}); !errors.Is(e, io.ErrShortWrite) {
		t.Fatal("short write", e)
	}
	sentinel := errors.New("writer failure")
	if e := EncodeSamplesContext(context.Background(), sampleFailWriter{sentinel}, s, SampleEncodeOptions{}); !errors.Is(e, sentinel) {
		t.Fatal("writer error lost", e)
	}
	var typedNil *bytes.Buffer
	if e := EncodeSamplesContext(context.Background(), typedNil, s, SampleEncodeOptions{}); e == nil {
		t.Fatal("typed nil writer accepted")
	}
	if e := EncodeSamplesContext(nil, io.Discard, s, SampleEncodeOptions{}); e == nil {
		t.Fatal("nil context accepted")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	var out bytes.Buffer
	if e := EncodeSamplesContext(ctx, &out, s, SampleEncodeOptions{}); !errors.Is(e, context.Canceled) || out.Len() != 0 {
		t.Fatal("canceled before output", e, out.Len())
	}
	ctx, cancel = context.WithCancel(context.Background())
	defer cancel()
	w := &sampleCancelWriter{cancel: cancel}
	large := &SampledImage{Header: SampleHeader{FormatID: "netpbm.pgm", ModeID: "raw", SampleType: "uint", ChannelModel: "grayscale", Channels: 1, Width: 4096, Height: 16, MaxSampleValue: 255}, Unsigned: make([]uint16, 4096*16)}
	if e := EncodeSamplesContext(ctx, w, large, SampleEncodeOptions{}); !errors.Is(e, context.Canceled) || w.out.Len() >= 4096*16 {
		t.Fatal("writer cancellation not propagated before completion", e, w.out.Len())
	}
}
func TestSampledEncodeInvalidSourcesWriteNothing(t *testing.T) {
	for _, name := range []string{"nil", "geometry", "length", "model", "type", "sample-range", "comment", "format", "mode"} {
		t.Run(name, func(t *testing.T) {
			s := encodeTestSamples(t)
			o := SampleEncodeOptions{}
			switch name {
			case "nil":
				s = nil
			case "geometry":
				s.Header.Width = math.MaxInt
			case "length":
				s.Unsigned = nil
			case "model":
				s.Header.ChannelModel = "rgb"
			case "type":
				s.Header.SampleType = "int"
			case "sample-range":
				s.Unsigned[0] = 256
			case "comment":
				s.Comments = []string{"line\nnext"}
			case "format":
				o.FormatID = "unknown"
			case "mode":
				o.ModeID = "unknown"
			}
			var out bytes.Buffer
			if e := EncodeSamplesContext(context.Background(), &out, s, o); e == nil || out.Len() != 0 {
				t.Fatal("invalid source wrote data", e, out.Len())
			}
		})
	}
}
func TestSampledEncodePFMOptionsAndNativeFloatBits(t *testing.T) {
	values := []float32{0, math.Float32frombits(0x80000000), math.SmallestNonzeroFloat32, -math.MaxFloat32}
	s := &SampledImage{Header: SampleHeader{FormatID: "netpbm.pfm", ModeID: "grayscale", SampleType: "float32", ChannelModel: "grayscale", Channels: 1, Width: 2, Height: 2, ScaleFactor: 1, ByteOrder: "little-endian"}, RowOrder: "bottom-up", Floats: values}
	for _, row := range []string{"bottom-up", "top-down"} {
		for _, order := range []string{"little-endian", "big-endian"} {
			var out bytes.Buffer
			e := EncodeSamplesContext(context.Background(), &out, s, SampleEncodeOptions{PFM: &SamplePFMEncodeOptions{RowOrder: row, ByteOrder: order}})
			if e != nil {
				t.Fatal(e)
			}
			decoded, e := DecodeSamplesContext(context.Background(), out.Bytes(), PreviewOptions{RowOrder: row})
			if e != nil {
				t.Fatal(e)
			}
			for i, v := range values {
				if math.Float32bits(decoded.Floats[i]) != math.Float32bits(v) {
					t.Fatal("float bits lost", i, decoded.Floats, values)
				}
			}
		}
	}
	inf := math.Inf(1)
	for _, options := range []SamplePFMEncodeOptions{{RowOrder: "sideways"}, {ByteOrder: "unknown"}, {ScaleFactor: &inf}} {
		var out bytes.Buffer
		if e := EncodeSamplesContext(context.Background(), &out, s, SampleEncodeOptions{PFM: &options}); e == nil || out.Len() != 0 {
			t.Fatal("invalid PFM options wrote data", e, out.Len())
		}
	}
}
func TestSampledEncodeRejectsOversizedPlainOutputBeforeWriting(t *testing.T) {
	const side = 4096
	samples := make([]uint16, side*side)
	for i := range samples {
		samples[i] = 65535
	}
	s := &SampledImage{Header: SampleHeader{FormatID: "netpbm.pgm", ModeID: "plain", SampleType: "uint", ChannelModel: "grayscale", Channels: 1, Width: side, Height: side, MaxSampleValue: 65535}, Unsigned: samples}
	var out bytes.Buffer
	var typed *SampleError
	if e := EncodeSamplesContext(context.Background(), &out, s, SampleEncodeOptions{}); !errors.As(e, &typed) || typed.Code != "LIMIT_EXCEEDED" || out.Len() != 0 {
		t.Fatal("oversized encoder output accepted or partially written", e, out.Len())
	}
}

func TestSampledEncodeMeasurementMatchesExactOutput(t *testing.T) {
	source := encodeTestSamples(t)
	for _, c := range []struct {
		mode string
		want int64
	}{{"raw", 13}, {"plain", 17}} {
		size, e := SampleEncodedSizeContext(context.Background(), source, SampleEncodeOptions{ModeID: c.mode})
		if e != nil || size != c.want {
			t.Fatal("exact output size", c.mode, size, e, c.want)
		}
	}
	source.Comments = []string{"café", "界", "🙂"}
	size, e := SampleEncodedSizeContext(context.Background(), source, SampleEncodeOptions{ModeID: "raw"})
	if e != nil || size != 26 {
		t.Fatal("UTF16-lowbyte comment size", size, e)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if size, e = SampleEncodedSizeContext(ctx, source, SampleEncodeOptions{}); size != 0 || !errors.Is(e, context.Canceled) {
		t.Fatal("measurement cancellation", size, e)
	}
	if size, e = SampleEncodedSizeContext(nil, source, SampleEncodeOptions{}); size != 0 || e == nil {
		t.Fatal("nil measurement context", size, e)
	}
	source.Unsigned[0] = 256
	if size, e = SampleEncodedSizeContext(context.Background(), source, SampleEncodeOptions{}); size != 0 || e == nil {
		t.Fatal("invalid source measured as ready", size, e)
	}
}

func TestSampledEncodeMappedCommentControlsWriteNothing(t *testing.T) {
	for _, comment := range []string{"\u010a", "\u010d", "\u0100", "\U0001000a", "\U0001000d", "\U00010000", "\U00050041"} {
		t.Run(comment, func(t *testing.T) {
			source := encodeTestSamples(t)
			source.Comments = []string{"safe", comment + "INVALID"}
			var out bytes.Buffer
			var typed *SampleError
			err := EncodeSamplesContext(context.Background(), &out, source, SampleEncodeOptions{})
			if !errors.As(err, &typed) || typed.Code != "VALIDATION_FAILED" || out.Len() != 0 {
				t.Errorf("unsafe mapped comment accepted/wrote bytes: %v, %q", err, out.Bytes())
			}
			typed = nil
			size, err := SampleEncodedSizeContext(context.Background(), source, SampleEncodeOptions{})
			if !errors.As(err, &typed) || typed.Code != "VALIDATION_FAILED" || size != 0 {
				t.Errorf("unsafe mapped comment measured: %d, %v", size, err)
			}
		})
	}
	source := encodeTestSamples(t)
	source.Comments = []string{"café", "界", "🙂"}
	var out bytes.Buffer
	if err := EncodeSamplesContext(context.Background(), &out, source, SampleEncodeOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := DecodeSamplesContext(context.Background(), out.Bytes(), PreviewOptions{}); err != nil {
		t.Fatal("safe mapped comments no longer reopen", err)
	}
}

func TestSampledEncodeBilevelPolarityRequiresConversion(t *testing.T) {
	for _, from := range []string{"pbm", "pam"} {
		for _, mode := range []string{"plain", "raw"} {
			t.Run(from+"-"+mode, func(t *testing.T) {
				data := []byte("P1\n2 1\n0 1\n")
				options := SampleEncodeOptions{FormatID: "netpbm.pam", ModeID: "black-and-white"}
				if from == "pam" {
					data = append([]byte("P7\nWIDTH 2\nHEIGHT 1\nDEPTH 1\nMAXVAL 1\nTUPLTYPE BLACKANDWHITE\nENDHDR\n"), 0, 1)
					options = SampleEncodeOptions{FormatID: "netpbm.pbm", ModeID: mode}
				}
				source, err := DecodeSamplesContext(context.Background(), data, PreviewOptions{})
				if err != nil {
					t.Fatal(err)
				}
				before := append([]uint16(nil), source.Unsigned...)
				var out bytes.Buffer
				var typed *SampleError
				err = EncodeSamplesContext(context.Background(), &out, source, options)
				if !errors.As(err, &typed) || typed.Code != "VALIDATION_FAILED" || out.Len() != 0 {
					t.Errorf("opposite bilevel polarity accepted: %v, %q", err, out.Bytes())
				}
				size, err := SampleEncodedSizeContext(context.Background(), source, options)
				typed = nil
				if !errors.As(err, &typed) || typed.Code != "VALIDATION_FAILED" || size != 0 {
					t.Errorf("opposite bilevel polarity measured: %d, %v", size, err)
				}
				for i, value := range before {
					if source.Unsigned[i] != value {
						t.Error("encoding changed source samples")
					}
				}
			})
		}
	}
	// These shared sample models really are compatible across PNM/PAM.
	for _, c := range []struct{ input, mode string }{{"P2\n2 1\n255\n0 255\n", "grayscale"}, {"P3\n1 1\n255\n0 127 255\n", "rgb"}} {
		source, err := DecodeSamplesContext(context.Background(), []byte(c.input), PreviewOptions{})
		if err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		if err = EncodeSamplesContext(context.Background(), &out, source, SampleEncodeOptions{FormatID: "netpbm.pam", ModeID: c.mode}); err != nil {
			t.Fatal("compatible sample layout rejected", err)
		}
		decoded, err := DecodeSamplesContext(context.Background(), out.Bytes(), PreviewOptions{})
		if err != nil || !bytes.Equal(source.Preview.Pix, decoded.Preview.Pix) {
			t.Fatal("compatible layout changed colors", err)
		}
	}
}
