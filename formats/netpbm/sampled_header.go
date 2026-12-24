package netpbm

import (
	"bytes"
	"strconv"
	"strings"
)

// SampleError identifies invalid data separately from unsupported modes/sequences.
type SampleError struct{ Code, Message string }

func (e *SampleError) Error() string         { return e.Code + ": " + e.Message }
func sampleError(code, message string) error { return &SampleError{code, message} }
func invalidSample(message string) error     { return sampleError("INVALID_FILE", message) }

// SampleHeader describes the unquantized sample layout. InspectSamples does not
// allocate pixel or sample buffers. Offsets are private implementation details.
type SampleHeader struct {
	// MetadataBytes conservatively bounds decoded comment strings and slice growth.
	MetadataBytes                                         int64
	FormatID, ModeID, SampleType, ChannelModel, ByteOrder string
	Width, Height, Channels, MaxSampleValue               int
	ScaleFactor                                           float64
	offset                                                int
	magic                                                 string
	pamTuple                                              string
	comments                                              []string
}

const maxSamplePixels = 16_777_216
const maxSampleInput = 64 << 20

type sampleScanner struct {
	data          []byte
	offset        int
	comments      []string
	collect       bool
	metadataBytes int64
}

func sampleSpace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\r' || b == '\v' || b == '\f'
}
func latinSample(b []byte) string {
	ascii := true
	for _, v := range b {
		if v >= 128 {
			ascii = false
			break
		}
	}
	if ascii {
		return string(b)
	}
	var out strings.Builder
	out.Grow(len(b) * 2)
	for _, v := range b {
		out.WriteRune(rune(v))
	}
	return out.String()
}
func (s *sampleScanner) comment(start, end int) {
	s.metadataBytes += 64 + 4*int64(end-start)
	if s.collect {
		s.comments = append(s.comments, latinSample(s.data[start:end]))
	}
}
func remainingSampleComments(data []byte, start int) int64 {
	var size int64
	for i := start; i < len(data); i++ {
		if data[i] != '#' {
			continue
		}
		i++
		begin := i
		for i < len(data) && data[i] != '\n' && data[i] != '\r' {
			i++
		}
		size += 64 + 4*int64(i-begin)
	}
	return size
}
func (s *sampleScanner) token() (string, error) {
	for s.offset < len(s.data) {
		b := s.data[s.offset]
		if sampleSpace(b) {
			s.offset++
			continue
		}
		if b != '#' {
			break
		}
		s.offset++
		start := s.offset
		for s.offset < len(s.data) && s.data[s.offset] != '\n' && s.data[s.offset] != '\r' {
			s.offset++
		}
		s.comment(start, s.offset)
	}
	start := s.offset
	for s.offset < len(s.data) && !sampleSpace(s.data[s.offset]) && s.data[s.offset] != '#' {
		b := s.data[s.offset]
		if b < 0x21 || b > 0x7e {
			return "", invalidSample("header contains a non-ASCII token")
		}
		s.offset++
	}
	return string(s.data[start:s.offset]), nil
}
func unsignedSample(token string, zero bool) (int, error) {
	if token == "" {
		return 0, invalidSample("missing integer")
	}
	for _, c := range []byte(token) {
		if c < '0' || c > '9' {
			return 0, invalidSample("invalid unsigned integer")
		}
	}
	n, e := strconv.ParseUint(token, 10, 64)
	if e != nil || n > 9_007_199_254_740_991 || (!zero && n == 0) {
		return 0, invalidSample("unsafe or invalid integer")
	}
	// All supported platform ints must represent headers before multiplication.
	if uint64(int(n)) != n {
		return 0, sampleError("LIMIT_EXCEEDED", "header exceeds machine limits")
	}
	return int(n), nil
}
func (s *sampleScanner) rawStart(expected int, floating bool) (int, error) {
	if s.offset >= len(s.data) || (!sampleSpace(s.data[s.offset]) && (floating || s.data[s.offset] != '#')) {
		return 0, invalidSample("missing raster separator")
	}
	if sampleSpace(s.data[s.offset]) {
		first := s.data[s.offset]
		s.offset++
		if first == '\r' && s.offset < len(s.data) && s.data[s.offset] == '\n' {
			s.offset++
		}
		// A float map has exactly one separator (or CRLF). A following
		// whitespace or '#' byte is part of the first sample.
		if floating || len(s.data)-s.offset == expected || first == '\n' || first == '\r' {
			return s.offset, nil
		}
		for s.offset < len(s.data) && s.data[s.offset] != '\n' && s.data[s.offset] != '\r' && sampleSpace(s.data[s.offset]) {
			s.offset++
		}
	}
	if s.offset < len(s.data) && s.data[s.offset] == '#' {
		s.offset++
		start := s.offset
		for s.offset < len(s.data) && s.data[s.offset] != '\n' && s.data[s.offset] != '\r' {
			s.offset++
		}
		s.comment(start, s.offset)
		if s.offset >= len(s.data) {
			return 0, invalidSample("unterminated raster comment")
		}
		first := s.data[s.offset]
		s.offset++
		if first == '\r' && s.offset < len(s.data) && s.data[s.offset] == '\n' {
			s.offset++
		}
	}
	return s.offset, nil
}
func sampleGeometry(h SampleHeader) error {
	if h.Width < 1 || h.Height < 1 || h.Width > maxSamplePixels/h.Height {
		return sampleError("LIMIT_EXCEEDED", "image exceeds pixel limit")
	}
	return nil
}
func (h SampleHeader) rawBytes() int {
	if h.magic == "P4" {
		return h.bitmapRowBytes() * h.Height
	}
	return h.Width * h.Height * h.Channels * h.sampleSize()
}

func floatMagic(kind byte) bool {
	return kind == 'F' || kind == 'f' || kind == 'H' || kind == 'h'
}

func (h SampleHeader) floating() bool {
	return h.SampleType == "float32" || h.SampleType == "float16"
}

func (h SampleHeader) floatName() string {
	if h.SampleType == "float16" {
		return "PHM"
	}
	return "PFM"
}

// Magic returns the original two-byte format identifier.
func (h SampleHeader) Magic() string { return h.magic }

func sampledMagic(b []byte) bool {
	return len(b) >= 2 && b[0] == 'P' && ((b[1] >= '1' && b[1] <= '7') || floatMagic(b[1]))
}

func sampledEnd(data []byte, end int, floating bool) error {
	if end > len(data) {
		return invalidSample("truncated raster")
	}
	if end == len(data) {
		return nil
	}
	i := end
	for i < len(data) && sampleSpace(data[i]) {
		i++
	}
	if !floating && sampledMagic(data[i:]) {
		return sampleError("UNSUPPORTED_SEQUENCE", "image sequences are not supported")
	}
	return invalidSample("unexpected data after raster")
}

// InspectSamples validates a bounded header and raw payload length, without
// allocating samples. Maximum pixel count is 16,777,216; encoded input is 64 MiB.
func InspectSamples(data []byte) (SampleHeader, error) { return inspectSamples(data, false) }
func inspectSamples(data []byte, collect bool) (SampleHeader, error) {
	h := SampleHeader{}
	if len(data) < 2 || len(data) > maxSampleInput || !sampledMagic(data) {
		return h, invalidSample("not a bounded Netpbm image")
	}
	if data[1] == '7' {
		return inspectSamplePAM(data, collect)
	}
	if floatMagic(data[1]) {
		comments := headerComments{collect: collect}
		h, _, err := readImportHeader(bytes.NewReader(data), true, &comments)
		if err != nil {
			if _, ok := err.(*SampleError); !ok {
				err = invalidSample(err.Error())
			}
			return h, err
		}
		s := sampleScanner{data: data, offset: h.offset}
		h.offset, err = s.rawStart(h.rawBytes(), true)
		if err != nil {
			return h, err
		}
		h.comments = comments.values
		return h, sampledEnd(data, h.offset+h.rawBytes(), true)
	}
	s := sampleScanner{data: data, collect: collect}
	magic, err := s.token()
	if err != nil {
		return h, err
	}
	if len(magic) != 2 || !sampledMagic([]byte(magic)) || magic == "P7" {
		return h, invalidSample("invalid magic")
	}
	h, e := readPNMHeader(magic[1], s.token, true)
	if e != nil {
		return h, e
	}
	if e = sampleGeometry(h); e != nil {
		return h, e
	}
	if h.ModeID == "raw" {
		h.offset, e = s.rawStart(h.rawBytes(), false)
		if e != nil {
			return h, e
		}
		if e = sampledEnd(data, h.offset+h.rawBytes(), false); e != nil {
			return h, e
		}
	} else {
		h.offset = s.offset
	}
	h.comments = s.comments
	h.MetadataBytes = s.metadataBytes
	if h.ModeID == "plain" {
		h.MetadataBytes += remainingSampleComments(data, h.offset)
	}
	return h, nil
}

// Accept decimal floats only, matching the source format's lexical contract.
func validSampleFloat(s string) bool {
	if s == "" {
		return false
	}
	i := 0
	if s[i] == '+' || s[i] == '-' {
		i++
		if i == len(s) {
			return false
		}
	}
	digits := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
		digits++
	}
	if i < len(s) && s[i] == '.' {
		i++
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			i++
			digits++
		}
	}
	if digits == 0 {
		return false
	}
	if i < len(s) && (s[i] == 'e' || s[i] == 'E') {
		i++
		if i < len(s) && (s[i] == '+' || s[i] == '-') {
			i++
		}
		start := i
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			i++
		}
		if i == start {
			return false
		}
	}
	return i == len(s)
}
func inspectSamplePAM(data []byte, collect bool) (SampleHeader, error) {
	offset := 0
	line := func() (string, error) {
		if offset >= len(data) {
			return "", invalidSample("unterminated PAM header")
		}
		n := bytes.IndexByte(data[offset:], '\n')
		if n < 0 {
			return "", invalidSample("unterminated PAM header")
		}
		v := latinSample(bytes.TrimSuffix(data[offset:offset+n], []byte{'\r'}))
		offset += n + 1
		return v, nil
	}
	first, err := line()
	if err != nil || first != "P7" {
		return SampleHeader{}, invalidSample("expected P7 line")
	}
	var comments []string
	var metadataBytes int64
	h, err := readPAMHeader(line, func(raw string) {
		metadataBytes += 64 + 4*int64(len(raw))
		if collect {
			comments = append(comments, raw[strings.IndexByte(raw, '#')+1:])
		}
	}, true)
	if err != nil {
		return h, err
	}
	if err := sampleGeometry(h); err != nil {
		return h, err
	}
	h.offset, h.MetadataBytes, h.comments = offset, metadataBytes, comments
	if err := sampledEnd(data, h.offset+h.rawBytes(), false); err != nil {
		return h, err
	}
	return h, nil
}
