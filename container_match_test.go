package picsetgo

import (
	"bytes"
	"io"
	"testing"
)

type testContainer struct{ name string }

func (d testContainer) Format() string                { return d.name }
func (d testContainer) Match(b []byte) bool           { return d.MatchSignature(b) }
func (d testContainer) MatchSignature(b []byte) bool  { return len(b) >= 4 && string(b[:4]) == "CONT" }
func (d testContainer) Decode([]byte) (*Image, error) { return &Image{Format: d.name}, nil }

type baseContainer struct{ testContainer }

func (baseContainer) AllowsSpecialization() bool { return true }

type innerContainer struct{ testContainer }

func (innerContainer) SpecializesFormat() string    { return "base" }
func (innerContainer) MatchSignature(b []byte) bool { return string(b) == "CONT-special" }

func TestConfirmedContainerSpecialization(t *testing.T) {
	base := baseContainer{testContainer{"base"}}
	specific := innerContainer{testContainer{"specific"}}
	foreign := testContainer{"foreign"}
	for _, order := range [][]Decoder{{base, specific}, {specific, base}, {foreign, base, specific}, {base, foreign, specific}, {base}} {
		for _, input := range []string{"CONT-special", "CONT-normal"} {
			want := "base"
			if order[0].Format() == "foreign" {
				want = "foreign"
			} else if len(order) > 1 && input == "CONT-special" {
				want = "specific"
			}
			d := signatureDecoder([]byte(input), order)
			if d == nil || d.Format() != want {
				t.Errorf("%v %q: got %v, want %s", order, input, d, want)
			}
		}
	}
}

func (d testContainer) MatchReaderAtPrefix(b []byte) bool { return d.MatchSignature(b) }
func (d testContainer) DecodeReaderAt(r io.ReaderAt, n int64) (*Image, bool, error) {
	return &Image{Format: d.name}, true, nil
}
func (d innerContainer) DecodeReaderAt(r io.ReaderAt, n int64) (*Image, bool, error) {
	b := make([]byte, n)
	_, err := r.ReadAt(b, 0)
	if err != nil {
		return nil, false, err
	}
	if !d.MatchSignature(b) {
		return nil, false, nil
	}
	return &Image{Format: d.name}, true, nil
}
func TestReaderAtConfirmedContainerSpecialization(t *testing.T) {
	base := baseContainer{testContainer{"base"}}
	specific := innerContainer{testContainer{"specific"}}
	for _, order := range [][]Decoder{{base, specific}, {specific, base}} {
		for _, input := range []string{"CONT-special", "CONT-normal"} {
			r := bytes.NewReader([]byte(input))
			img, claimed, err := tryReaderAt(r, []byte("CONT"), order)
			want := "base"
			if input == "CONT-special" {
				want = "specific"
			}
			if !claimed || err != nil || img.Format != want {
				t.Fatalf("%v %q: %v, %v, %v", order, input, img, claimed, err)
			}
		}
	}
}
