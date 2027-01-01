// Adapted from go-jpeg2000 v1.5.12 internal/entropy/mqc.go.
// Copyright 2024 Joshua Kolden. Apache-2.0, see docs/licenses/go-jpeg2000-LICENSE.
// PicSetGo packs paired states and uses a bounded block-local input slice.
package jpeg2000

// The low bit of each state is the most probable symbol. The table
// stores transitions for symbol zero. XOR with the current symbol to
// get the corresponding transitions for either polarity.
var mqStates = [...]struct {
	qe       uint32
	mps, lps byte
}{
	{0x5601, 2, 3},
	{0x3401, 4, 12},
	{0x1801, 6, 18},
	{0x0AC1, 8, 24},
	{0x0521, 10, 58},
	{0x0221, 76, 66},
	{0x5601, 14, 13},
	{0x5401, 16, 28},
	{0x4801, 18, 28},
	{0x3801, 20, 28},
	{0x3001, 22, 34},
	{0x2401, 24, 36},
	{0x1C01, 26, 40},
	{0x1601, 58, 42},
	{0x5601, 30, 29},
	{0x5401, 32, 28},
	{0x5101, 34, 30},
	{0x4801, 36, 32},
	{0x3801, 38, 34},
	{0x3401, 40, 36},
	{0x3001, 42, 38},
	{0x2801, 44, 38},
	{0x2401, 46, 40},
	{0x2201, 48, 42},
	{0x1C01, 50, 44},
	{0x1801, 52, 46},
	{0x1601, 54, 48},
	{0x1401, 56, 50},
	{0x1201, 58, 52},
	{0x1101, 60, 54},
	{0x0AC1, 62, 56},
	{0x09C1, 64, 58},
	{0x08A1, 66, 60},
	{0x0521, 68, 62},
	{0x0441, 70, 64},
	{0x02A1, 72, 66},
	{0x0221, 74, 68},
	{0x0141, 76, 70},
	{0x0111, 78, 72},
	{0x0085, 80, 74},
	{0x0049, 82, 76},
	{0x0025, 84, 78},
	{0x0015, 86, 80},
	{0x0009, 88, 82},
	{0x0005, 90, 84},
	{0x0001, 90, 86},
	{0x5601, 92, 92},
}

type mqDecoder struct {
	a, c  uint32
	left  int
	data  []byte
	state [19]byte
}

func (m *mqDecoder) start(data []byte) {
	*m = mqDecoder{a: 0x8000, c: uint32(data[0]) << 16, data: data, state: [19]byte{0: 8, 17: 6, 18: 92}}
	m.byteIn()
	m.c <<= 7
	m.left -= 7
}

func (m *mqDecoder) byteIn() {
	m.left = 8
	if len(m.data) < 2 || m.data[0] == 255 && m.data[1] > 0x8f {
		m.c += 0xff00
		return
	}
	if m.data[0] == 255 {
		m.left = 7
	}
	m.data = m.data[1:]
	m.c += uint32(m.data[0]) << (16 - m.left)
}

// Decode one decision, exchanging the two subintervals when the
// interval for the most probable symbol would be the smaller one.
func (m *mqDecoder) bit(ctx byte) byte {
	s := m.state[ctx]
	t, symbol := mqStates[s>>1], s&1
	m.a -= t.qe
	lower := m.c>>16 < t.qe
	exchange := m.a < t.qe
	if lower {
		m.a = t.qe
	} else {
		m.c -= t.qe << 16
		if m.a >= 0x8000 {
			return symbol
		}
	}
	if lower == exchange {
		m.state[ctx] = t.mps ^ symbol
	} else {
		m.state[ctx] = t.lps ^ symbol
		symbol ^= 1
	}
	for m.a < 0x8000 {
		if m.left == 0 {
			m.byteIn()
		}
		m.a <<= 1
		m.c <<= 1
		m.left--
	}
	return symbol
}
