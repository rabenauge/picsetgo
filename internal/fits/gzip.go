package fits

import (
	"bytes"
	"compress/gzip"
	"io"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

func IsGzip(b []byte) bool { return bytes.HasPrefix(b, []byte{31, 139, 8}) }

// MatchGzip checks the inner signature so unrelated gzip streams are ignored.
func MatchGzip(r io.Reader) bool {
	z, err := gzip.NewReader(io.LimitReader(r, 128<<10))
	if err != nil {
		return false
	}
	defer z.Close()
	var b [len(Magic)]byte
	_, err = io.ReadFull(z, b[:])
	return err == nil && string(b[:]) == Magic
}

func Expand(r io.Reader) ([]byte, error) {
	z, err := gzip.NewReader(r)
	if err != nil {
		return nil, err
	}
	defer z.Close()
	return imagelimit.ReadInput(z)
}

// SelectHeader reads only as far as the requested header, even for .fits.gz.
func SelectHeader(r io.Reader, index int) (Header, error) {
	if r == nil {
		return Header{}, io.ErrUnexpectedEOF
	}
	var sig [3]byte
	if _, err := io.ReadFull(r, sig[:]); err != nil {
		return Header{}, err
	}
	if seeker, ok := r.(io.Seeker); ok {
		if _, err := seeker.Seek(-3, io.SeekCurrent); err != nil {
			return Header{}, err
		}
	} else {
		r = io.MultiReader(bytes.NewReader(sig[:]), r)
	}
	if !IsGzip(sig[:]) {
		return Select(r, index)
	}
	z, err := gzip.NewReader(r)
	if err != nil {
		return Header{}, err
	}
	defer z.Close()
	return Select(z, index)
}
