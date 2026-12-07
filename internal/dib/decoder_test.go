package dib

import (
	"testing"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

func TestStride(t *testing.T) {
	for _, tc := range []struct{ width, depth, want int }{{1, 1, 4}, {9, 1, 4}, {33, 1, 8}, {3, 4, 4}, {5, 8, 8}, {1, 16, 4}, {3, 24, 12}, {2, 32, 8}} {
		got, err := Stride(tc.width, tc.depth)
		if err != nil || got != tc.want {
			t.Fatalf("Stride(%d,%d)=%d,%v want %d", tc.width, tc.depth, got, err, tc.want)
		}
	}
	maxInt := int(^uint(0) >> 1)
	for _, tc := range []struct{ width, depth int }{{maxInt, 32}, {maxInt, 1}, {maxInt - 16, 1}, {imagelimit.MaxBytes, 32}, {-1, 8}} {
		if _, err := Stride(tc.width, tc.depth); err == nil {
			t.Fatalf("accepted overflowing stride %d*%d", tc.width, tc.depth)
		}
	}
}
