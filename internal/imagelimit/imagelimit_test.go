package imagelimit

import "testing"

func TestPixelCountRejectsOversizedDimensions(t *testing.T) {
	if _, err := PixelCount(100_001, 1_001); err == nil {
		t.Fatal("PixelCount accepted oversized dimensions")
	}
}

func TestBytesRejectsOverflow(t *testing.T) {
	maxInt := int(^uint(0) >> 1)
	if _, err := Bytes(maxInt, 2); err == nil {
		t.Fatal("Bytes accepted overflowing byte count")
	}
}

func TestBytesRejectsOversizedCount(t *testing.T) {
	if _, err := Bytes(MaxBytes + 1); err == nil {
		t.Fatal("Bytes accepted oversized count")
	}
}
