package jpegxr

import "testing"

func TestEntropyGrayDC(t *testing.T) {
	// A significant coefficient uses level symbol 1 (magnitude 3), so
	// the DC base is 2. Its eight refinement bits encode 33, then sign 1.
	r := &bitReader{data: []byte{0xc4, 0x30}}
	e := newEntropy(yOnly, 1)
	var coefficients [1][16]int64
	if err := e.decodeDC(r, coefficients[:], true); err != nil {
		t.Fatal(err)
	}
	if got := coefficients[0][0]; got != -545 {
		t.Fatalf("DC coefficient = %d, want -545", got)
	}
}

func TestEntropyGrayLowpass(t *testing.T) {
	// A coded block with one contiguous coefficient of magnitude 1 and
	// negative sign. All 15 of the four-bit refinements are zero.
	r := &bitReader{data: []byte{0x8a, 0, 0, 0, 0, 0, 0, 0, 0}}
	e := newEntropy(yOnly, 1)
	var coefficients [1][16]int64
	coefficients[0][0] = 123
	if err := e.decodeLP(r, coefficients[:], true, true); err != nil {
		t.Fatal(err)
	}
	if got := coefficients[0]; got != [16]int64{123, -16} {
		t.Fatalf("DC and LP coefficients = %v, want [123 -16 0 ...]", got)
	}
}

func TestEntropyGrayHighpass(t *testing.T) {
	// The differential mask has bits 1 and 2 set. The first macroblock
	// reconstructs to CBP 1. Its first horizontal AC coefficient is -1.
	r := &bitReader{data: []byte{0x42, 0x8a}}
	e := newEntropy(yOnly, 1)
	var coefficients [1][256]int64
	var cbp [1]uint16
	if err := e.decodeHP(r, nil, [][]int64{coefficients[0][:]}, nil, nil, cbp[:], 0, []int64{3}, 0, true, true); err != nil {
		t.Fatal(err)
	}
	if cbp[0] != 1 || coefficients[0] != [256]int64{5: -3} {
		t.Fatalf("CBP = %#x, first AC = %v, want CBP 1 and -3 at position 5", cbp[0], coefficients[0][:16])
	}
}

func TestEntropyRejectsRunPastBlock(t *testing.T) {
	// First index 0 requires a run before the nonzero coefficient, but
	// location 15 has a single remaining slot and no room for that run.
	r := &bitReader{data: []byte{0x20}}
	e := newEntropy(yOnly, 1)
	e.decodeRunLevel(r, 5, 15, nil, make([]int64, 16))
	if r.err == nil {
		t.Fatal("out-of-range run accepted")
	}
}

func TestEntropySubsampledLowpass(t *testing.T) {
	for _, tc := range []struct {
		format int
		first  int
	}{{yuv420, 1}, {yuv422, 4}} {
		// Chroma-only lowpass mask, followed by one negative coefficient.
		r := &bitReader{data: []byte{0x85}}
		e := newEntropy(tc.format, 3)
		e.lpModel.width = [2]int{0, 0}
		var coefficients [3][16]int64
		if err := e.decodeLP(r, coefficients[:], true, true); err != nil {
			t.Fatalf("color format %d: %v", tc.format, err)
		}
		var want [3][16]int64
		want[1][tc.first] = -1
		if coefficients != want {
			t.Fatalf("color format %d: LP coefficients = %v, want %v", tc.format, coefficients, want)
		}
	}
}

func TestEntropyChromaFlex(t *testing.T) {
	for _, tc := range []struct {
		format int
		cbp    []byte
		blocks int
	}{
		{yuv420, []byte{0x47, 0}, 4},
		{yuv422, []byte{0x47, 0x20}, 8},
		{yuv444, []byte{0x47, 0x20}, 16},
	} {
		// Differential masks Y=1, U=1, V=0 predict all-zero coded
		// masks at a tile origin. Only the first U coefficient has a
		// nonzero flex bit and it includes a negative sign.
		r := &bitReader{data: tc.cbp}
		flex := &bitReader{data: make([]byte, (tc.blocks*2*15+1+7)/8)}
		flex.data[0] = 0xc0
		e := newEntropy(tc.format, 3)
		e.hpModel.width = [2]int{0, 2}
		var coefficients [3][256]int64
		var cbp [3]uint16
		if err := e.decodeHP(r, flex, [][]int64{coefficients[0][:], coefficients[1][:tc.blocks*16], coefficients[2][:tc.blocks*16]}, nil, nil, cbp[:], 1, []int64{2, 3, 4}, 1, true, true); err != nil {
			t.Fatalf("color format %d: %v", tc.format, err)
		}
		var want [3][256]int64
		want[1][5] = -6
		if coefficients != want || cbp != [3]uint16{} {
			t.Fatalf("color format %d: CBP = %v, first U block = %v, want CBP 0 and -6 at position 5", tc.format, cbp, coefficients[1][:16])
		}
	}
}

func TestEntropyRejectsHighpassQuantizationOverflow(t *testing.T) {
	// One coded block with an escape-coded 29-bit magnitude. The
	// coefficient fits in the stream but exceeds the range after ×8.
	r := &bitReader{data: []byte{0x42, 0x82, 0x0f, 0xfc, 0, 0, 0, 0}}
	e := newEntropy(yOnly, 1)
	var coefficients [1][256]int64
	var cbp [1]uint16
	if err := e.decodeHP(r, nil, [][]int64{coefficients[0][:]}, nil, nil, cbp[:], 0, []int64{8}, 0, true, true); err != errEntropyRange {
		t.Fatalf("highpass overflow error = %v, want %v", err, errEntropyRange)
	}
}
