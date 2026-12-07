package jxl

import (
	"errors"
	"io"
	"testing"
)

func TestWorkBudget(t *testing.T) {
	const mib = 1 << 20
	d := Decoder{
		Header: &ImageHeader{Size: SizeHeader{Width: 128, Height: 128}},
		limits: Limits{MaxPixels: 1 << 20, MaxBytes: 2 * mib, MaxFrames: 3},
	}
	f := &FrameHeader{Width: 128, Height: 128, XSize: 128, YSize: 128}
	if err := d.checkFrame(f); err != nil {
		t.Fatal(err)
	}
	// A large cropped frame must be bounded independently of the canvas.
	f.Width, f.Height, f.XSize, f.YSize = 1024, 1024, 1024, 1024
	if err := d.checkFrame(f); !errors.Is(err, ErrLimit) {
		t.Fatalf("cropped frame limit: %v", err)
	}
	f.Width, f.Height, f.XSize, f.YSize = 128, 128, 128, 128
	// The complete encoded input and saved frames compete with the next frame.
	d.encodedBytes = 1 * mib
	d.refs[0] = &refFrame{color: [3]*Plane{newPlane(512, 512)}}
	if err := d.checkFrame(f); !errors.Is(err, ErrLimit) {
		t.Fatalf("retained allocation limit: %v", err)
	}
	d.nframes = d.limits.MaxFrames
	if _, _, err := d.decodeOneFrame(); !errors.Is(err, ErrLimit) {
		t.Fatalf("frame count limit: %v", err)
	}
}

func TestCanvasBudgetForExtraChannelBlending(t *testing.T) {
	d := Decoder{
		Header: &ImageHeader{
			Size:          SizeHeader{Width: 128, Height: 128},
			ExtraChannels: make([]ExtraChannelInfo, 1),
		},
		limits: Limits{MaxPixels: 1 << 20, MaxBytes: 1 << 20},
	}
	f := &FrameHeader{Width: 128, Height: 128, XSize: 128, YSize: 128, IsLast: true}
	if err := d.checkFrame(f); err != nil {
		t.Fatal(err)
	}
	f.ECBlending = []BlendingInfo{{Mode: BlendAdd}}
	if err := d.checkFrame(f); !errors.Is(err, ErrLimit) {
		t.Fatalf("extra-channel canvas allocation limit: %v", err)
	}
}

func TestReadImageHeaderIncomplete(t *testing.T) {
	for _, data := range [][]byte{{}, {255}, {255, 10}} {
		if _, err := ReadImageHeader(data); !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Fatalf("header %x: got %v", data, err)
		}
	}
}

func TestContainerPacketLimits(t *testing.T) {
	cases := []struct {
		name   string
		data   []byte
		budget uint64
		want   error
	}{
		{"short size", []byte("\x00\x00\x00\x07jxlc"), 100, ErrInvalid},
		{"truncated size", []byte("\x00\x00\x00\x10jxlc"), 100, io.ErrUnexpectedEOF},
		{"out of order", []byte("\x00\x00\x00\x0ejxlp\x80\x00\x00\x01\xff\x0a"), 100, ErrInvalid},
		{"missing last", []byte("\x00\x00\x00\x0ejxlp\x00\x00\x00\x00\xff\x0a"), 100, io.ErrUnexpectedEOF},
		{"fragment allocation", []byte("\x00\x00\x00\x0djxlp\x00\x00\x00\x00\xff\x00\x00\x00\x0djxlp\x80\x00\x00\x01\x0a"), 39, ErrLimit},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			data := append(append([]byte(nil), containerSig...), tc.data...)
			if _, err := parseContainer(data, tc.budget); !errors.Is(err, tc.want) {
				t.Fatalf("parseContainer returned %v, want %v", err, tc.want)
			}
		})
	}
}

func TestModularAllocationBudget(t *testing.T) {
	channels := []*Channel{{W: 10, H: 10}, {W: 20, H: 20}}
	if _, err := modularSampleCount(channels, 500); err != nil {
		t.Fatal(err)
	}
	if _, err := modularSampleCount(channels, 499); !errors.Is(err, ErrLimit) {
		t.Fatalf("aggregate channel budget returned %v", err)
	}
	if _, err := modularSampleCount([]*Channel{{W: 1 << 20, H: 1 << 20}}, 1<<27); !errors.Is(err, ErrLimit) {
		t.Fatalf("overflowing channel area returned %v", err)
	}
}

func TestModularScratchFitsFrameBudget(t *testing.T) {
	for _, available := range []uint64{0, 4 << 20, 12 << 20, 48 << 20} {
		fd := frameDecoder{
			fh:           &FrameHeader{NumLFGroups: 4, NumGroups: 16},
			featureBytes: available,
		}
		fd.reserveModularScratch()
		reserved := uint64(fd.groupWorkers+1) * 4 * fd.paletteSamples
		if reserved+fd.featureBytes != available || fd.groupWorkers < 1 ||
			fd.groupWorkers > min(16, numWorkers()) || fd.paletteSamples > 1<<20 {
			t.Fatalf("budget %d: reserved %d, remaining %d, workers %d", available, reserved, fd.featureBytes, fd.groupWorkers)
		}
	}
}

func TestSplinePointBudget(t *testing.T) {
	line := []splinePoint{{0, 0}, {10, 0}}
	if pts, err := equallySpaced(line, 20); err != nil || len(pts) < 10 {
		t.Fatalf("sampled %d points, %v", len(pts), err)
	}
	if _, err := equallySpaced(line, 4); !errors.Is(err, ErrLimit) {
		t.Fatalf("spline budget returned %v", err)
	}
}
