package picsetgo

import (
	"bufio"
	"errors"
	"io"

	"github.com/rabenauge/picsetgo/internal/imagelimit"
)

// A streaming decoder recognizes its unambiguous signature from four bytes
// and handles the input byte limit itself.
type streamingDecoder interface {
	Decoder
	SignatureMatcher
	DecodeReader(io.Reader) (*Image, error)
}

// A ReaderAt decoder uses a prefix to identify a candidate, then confirms the
// format during decoding. An unclaimed input falls back to registry detection.
type readerAtDecoder interface {
	Decoder
	MatchReaderAtPrefix([]byte) bool
	DecodeReaderAt(io.ReaderAt, int64) (*Image, bool, error)
}

// DecodeReader reads and decodes a graphics stream using the same registry and
// detection rules as Decode. It returns ErrInputTooLarge for streams exceeding
// 512 MiB and leaves closing the reader to the caller.
func DecodeReader(r io.Reader) (*Image, error) {
	if r == nil {
		return nil, errors.New("picsetgo: nil reader")
	}
	registered := registeredDecoders()
	prefix, r, err := peekSignature(r)
	if err != nil {
		return nil, err
	}
	if len(prefix) == 4 {
		if d := findStreamingDecoder(prefix, registered); d != nil {
			img, err := d.DecodeReader(r)
			return readerDecodeResult(d, img, err)
		}
		if img, claimed, err := tryReaderAt(r, prefix, registered); claimed || err != nil {
			return img, err
		}
	}
	data, err := imagelimit.ReadInput(r)
	if err != nil {
		return nil, err
	}
	return decodeBytes(data, registered)
}

func readerDecodeResult(d Decoder, img *Image, err error) (*Image, error) {
	if err != nil && !errors.Is(err, ErrInputTooLarge) {
		return nil, &DecodeError{Format: d.Format(), Err: err}
	}
	return img, err
}

func tryReaderAt(r io.Reader, prefix []byte, registered []Decoder) (*Image, bool, error) {
	var input *io.SectionReader
	for i, d := range registered {
		decoder, ok := d.(readerAtDecoder)
		if !ok || !decoder.MatchReaderAtPrefix(prefix) {
			continue
		}
		if signatureDecoder(prefix, registered[:i]) != nil {
			break
		}
		children := specializations(d, registered[i+1:])
		if input == nil {
			var err error
			if _, specialized := d.(interface{ SpecializesFormat() string }); specialized || len(children) > 0 {
				input, err = imagelimit.SeekableSection(r)
			} else {
				input, err = imagelimit.InputSection(r)
			}
			if err != nil || input == nil {
				return nil, false, err
			}
		}
		for _, candidate := range children {
			child, ok := candidate.(readerAtDecoder)
			if !ok || !child.MatchReaderAtPrefix(prefix) {
				continue
			}
			img, claimed, err := child.DecodeReaderAt(input, input.Size())
			if claimed || err != nil {
				img, err = readerDecodeResult(child, img, err)
				return img, true, err
			}
		}
		img, claimed, err := decoder.DecodeReaderAt(input, input.Size())
		if claimed {
			img, err = readerDecodeResult(d, img, err)
			return img, true, err
		}
	}
	return nil, false, nil
}

func findStreamingDecoder(prefix []byte, registered []Decoder) streamingDecoder {
	for _, d := range registered {
		if stream, ok := d.(streamingDecoder); ok && stream.MatchSignature(prefix) {
			selected, _ := signatureDecoder(prefix, registered).(streamingDecoder)
			return selected
		}
	}
	return nil
}

func peekSignature(r io.Reader) ([]byte, io.Reader, error) {
	if source, ok := r.(interface {
		io.ReaderAt
		io.Seeker
	}); ok {
		if offset, err := source.Seek(0, io.SeekCurrent); err == nil {
			var prefix [4]byte
			n, err := source.ReadAt(prefix[:], offset)
			if err == nil || err == io.EOF {
				return prefix[:n], r, nil
			}
		}
	} else if source, ok := r.(io.ReadSeeker); ok {
		// Preserve seeking for streaming decoders that can skip large sections.
		if offset, err := source.Seek(0, io.SeekCurrent); err == nil {
			var prefix [4]byte
			n, readErr := io.ReadFull(source, prefix[:])
			if _, err := source.Seek(offset, io.SeekStart); err != nil {
				return nil, nil, err
			}
			if readErr != nil && readErr != io.EOF && readErr != io.ErrUnexpectedEOF {
				return nil, nil, readErr
			}
			return prefix[:n], r, nil
		}
	}
	buffered := bufio.NewReaderSize(r, 16)
	prefix, err := buffered.Peek(4)
	if err == io.EOF {
		err = nil
	}
	return prefix, buffered, err
}
