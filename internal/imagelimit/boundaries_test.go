package imagelimit

import (
	"math"
	"testing"
)

func TestPixelCountBoundaries(t *testing.T) {
	for _, tc := range []struct {
		name                string
		width, height, want int
		wantErr             bool
	}{
		{"single pixel", 1, 1, 1, false},
		{"exact limit", 10000, 10000, MaxPixels, false},
		{"above limit", 10000, 10001, 0, true},
		{"zero width", 0, 1, 0, true},
		{"zero height", 1, 0, 0, true},
		{"negative width", -1, 1, 0, true},
		{"negative height", 1, -1, 0, true},
		{"both negative", -1, -1, 0, true},
		{"multiplication overflow", math.MaxInt, 2, 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := PixelCount(tc.width, tc.height)
			if (err != nil) != tc.wantErr || got != tc.want {
				t.Fatalf("PixelCount = (%d, %v), want (%d, error=%v)", got, err, tc.want, tc.wantErr)
			}
			if err := Dimensions(tc.width, tc.height); (err != nil) != tc.wantErr {
				t.Fatalf("Dimensions error=%v, want error=%v", err, tc.wantErr)
			}
		})
	}
}

func TestCountArithmeticBoundaries(t *testing.T) {
	for _, tc := range []struct {
		name    string
		fn      func(...int) (int, error)
		parts   []int
		want    int
		wantErr bool
	}{
		{"sum empty", Sum, nil, 0, false},
		{"sum multiple", Sum, []int{2, 0, 3, 4}, 9, false},
		{"sum exact integer limit", Sum, []int{math.MaxInt - 1, 1}, math.MaxInt, false},
		{"sum overflow", Sum, []int{math.MaxInt, 1}, 0, true},
		{"sum negative", Sum, []int{2, -1}, 0, true},
		{"multiply empty", Mul, nil, 1, false},
		{"multiply multiple", Mul, []int{2, 3, 4}, 24, false},
		{"multiply zero", Mul, []int{math.MaxInt, 0, 2}, 0, false},
		{"multiply exact integer limit", Mul, []int{math.MaxInt, 1}, math.MaxInt, false},
		{"multiply overflow", Mul, []int{math.MaxInt/2 + 1, 2}, 0, true},
		{"multiply negative", Mul, []int{-1, -1}, 0, true},
		{"multiply negative after zero", Mul, []int{0, -1}, 0, true},
		{"add exact byte limit", Add, []int{MaxBytes - 16, 16}, MaxBytes, false},
		{"add above byte limit", Add, []int{MaxBytes, 1}, 0, true},
		{"add integer overflow", Add, []int{math.MaxInt, 1}, 0, true},
		{"add negative", Add, []int{-1}, 0, true},
		{"bytes exact limit", Bytes, []int{MaxBytes / 8, 8}, MaxBytes, false},
		{"bytes above limit", Bytes, []int{MaxBytes/8 + 1, 8}, 0, true},
		{"bytes zero", Bytes, []int{0, 8}, 0, false},
		{"bytes negative", Bytes, []int{8, -1}, 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := tc.fn(tc.parts...)
			if (err != nil) != tc.wantErr || got != tc.want {
				t.Fatalf("result=(%d, %v), want (%d, error=%v)", got, err, tc.want, tc.wantErr)
			}
		})
	}
}
