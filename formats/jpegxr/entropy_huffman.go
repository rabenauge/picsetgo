package jpegxr

// The VLC codewords and discriminator tables are from JPEG XR T.832 and
// jxrlib's image/sys/adapthuff.c (Copyright © Microsoft Corp.).
// See LICENSE.jxrlib for the BSD terms.

// The leading 1 marks the length of each codeword, including any leading
// zeros in the actual code. The same numbering indexes the decoding tree.
var entropyCodeTrees = [...][]entropyCodeTree{
	4: {
		makeEntropyCodeTree(0b11, 0b101, 0b1000, 0b1001),
	},
	5: {
		makeEntropyCodeTree(0b11, 0b101, 0b1001, 0b10000, 0b10001),
		makeEntropyCodeTree(0b11, 0b1000, 0b1001, 0b1010, 0b1011),
	},
	6: {
		makeEntropyCodeTree(0b11, 0b100000, 0b1001, 0b100001, 0b101, 0b10001),
		makeEntropyCodeTree(0b101, 0b10000, 0b110, 0b10001, 0b111, 0b1001),
		makeEntropyCodeTree(0b10000, 0b10001, 0b101, 0b110, 0b111, 0b1001),
		makeEntropyCodeTree(0b100000, 0b100001, 0b101, 0b11, 0b10001, 0b1001),
	},
	7: {
		makeEntropyCodeTree(0b101, 0b110, 0b111, 0b1001, 0b10001, 0b100000, 0b100001),
		makeEntropyCodeTree(0b11, 0b101, 0b1001, 0b10001, 0b100001, 0b1000000, 0b1000001),
	},
	8: {
		makeEntropyCodeTree(0b110, 0b1001, 0b100001, 0b10001, 0b111, 0b1010, 0b100000, 0b1011),
	},
	9: {
		makeEntropyCodeTree(0b1010, 0b100000, 0b10010, 0b100001, 0b100010, 0b11, 0b1011, 0b100011, 0b10011),
		makeEntropyCodeTree(0b11, 0b1001, 0b1010, 0b10001, 0b1000001, 0b1011, 0b100001, 0b10000000, 0b10000001),
	},
	12: {
		makeEntropyCodeTree(0b100001, 0b1000001, 0b10000000, 0b10000001, 0b100100, 0b1010, 0b100101, 0b11, 0b100110, 0b10001, 0b100111, 0b1011),
		makeEntropyCodeTree(0b10010, 0b100010, 0b1000000, 0b1000001, 0b10011, 0b1010, 0b100011, 0b111, 0b1011, 0b1100, 0b100001, 0b1101),
		makeEntropyCodeTree(0b111, 0b1001, 0b10000000, 0b10000001, 0b100001, 0b1010, 0b10000010, 0b1011, 0b1100, 0b1101, 0b10000011, 0b10001),
		makeEntropyCodeTree(0b1001, 0b111, 0b10000000, 0b100001, 0b100010, 0b1010, 0b10000001, 0b1011, 0b100011, 0b1100, 0b1000001, 0b1101),
		makeEntropyCodeTree(0b1010, 0b11, 0b10000001, 0b10001, 0b10000010, 0b1011, 0b100000000, 0b10010, 0b10000011, 0b10011, 0b100000001, 0b100001),
	},
}

var entropyCodeDeltas = [...][][]int{
	5: {
		{0, -1, 0, 1, 1},
	},
	6: {
		{-1, 1, 1, 1, 0, 1},
		{-2, 0, 0, 2, 0, 0},
		{-1, -1, 0, 1, -2, 0},
	},
	7: {
		{1, 0, -1, -1, -1, -1, -1},
	},
	9: {
		{2, 2, 1, 1, -1, -2, -2, -2, -3},
	},
	12: {
		{1, 1, 1, 1, 1, 0, 0, -1, 2, 1, 0, 0},
		{2, 2, -1, -1, -1, 0, -2, -1, 0, 0, -2, -1},
		{-1, 1, 0, 2, 0, 0, 0, 0, -2, 0, 1, 1},
		{0, 1, 0, 1, -2, 0, -1, -1, -2, -1, -2, -2},
	},
}

// Each JPEG XR VLC codeword has at most eight bits. Empty entries denote
// internal nodes and leaf entries store one plus the decoded symbol.
type entropyCodeTree [1 << 9]uint8

func makeEntropyCodeTree(words ...uint16) (tree entropyCodeTree) {
	for symbol, word := range words {
		tree[word] = uint8(symbol + 1)
	}
	return tree
}

type entropyHuffman struct {
	alphabet int
	table    int
	lower    int
	upper    int
}

func newEntropyHuffman(alphabet int) entropyHuffman {
	h := entropyHuffman{alphabet: alphabet}
	if alphabet == 6 || alphabet == 12 {
		h.table = 1
	}
	return h
}

func (h *entropyHuffman) symbol(r *bitReader) int {
	tree := &entropyCodeTrees[h.alphabet][h.table]
	for node := 1; node < len(tree) && r.err == nil; {
		if val := tree[node]; val != 0 {
			return int(val) - 1
		}
		node = 2*node + int(r.read(1))
	}
	if r.err == nil {
		r.err = errEntropyCode
	}
	return 0
}

func (h *entropyHuffman) decode(r *bitReader) int {
	symbol := h.symbol(r)
	if r.err != nil {
		return 0
	}
	delta := entropyCodeDeltas[h.alphabet]
	if len(delta) == 1 {
		discriminator := delta[0][symbol]
		h.lower += discriminator
		h.upper += discriminator
	} else if len(delta) > 1 {
		h.lower += delta[max(0, h.table-1)][symbol]
		h.upper += delta[min(h.table, len(delta)-1)][symbol]
	}
	return symbol
}

func (h *entropyHuffman) adapt() {
	const threshold = 8
	const limit = 8 * threshold
	if h.table > 0 && h.lower < -threshold {
		h.table--
		h.lower, h.upper = 0, 0
	} else if h.table+1 < len(entropyCodeTrees[h.alphabet]) && h.upper > threshold {
		h.table++
		h.lower, h.upper = 0, 0
	} else {
		h.lower = min(limit, max(-limit, h.lower))
		h.upper = min(limit, max(-limit, h.upper))
	}
}
