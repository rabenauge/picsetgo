package xisf

import (
	"bytes"
	"compress/zlib"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/klauspost/compress/zstd"
	"github.com/pierrec/lz4/v4"
	"github.com/rabenauge/picsetgo/internal/imagelimit"
	"github.com/rabenauge/picsetgo/internal/xisffile"
)

func pixels(im *xisffile.Image, b []byte) ([]byte, error) {
	var raw []byte
	var err error
	if im.Offset != 0 {
		if im.Length > len(b)-im.Offset {
			return nil, io.ErrUnexpectedEOF
		}
		raw = b[im.Offset : im.Offset+im.Length]
	} else {
		s := strings.Join(strings.Fields(im.Text), "")
		switch im.Data.Encoding {
		case "base64":
			raw, err = base64.StdEncoding.DecodeString(s)
		case "hex":
			raw, err = hex.DecodeString(s)
		default:
			return nil, errors.New("XISF: unknown text encoding")
		}
		if err != nil {
			return nil, err
		}
	}
	if im.Checksum != "" {
		alg, value, _ := strings.Cut(im.Checksum, ":")
		var sum string
		switch strings.ToLower(alg) {
		case "sha1", "sha-1":
			sum = fmt.Sprintf("%x", sha1.Sum(raw))
		case "sha256", "sha-256":
			sum = fmt.Sprintf("%x", sha256.Sum256(raw))
		case "sha512", "sha-512":
			sum = fmt.Sprintf("%x", sha512.Sum512(raw))
		default:
			return nil, fmt.Errorf("XISF: unsupported checksum %s", alg)
		}
		if !strings.EqualFold(value, sum) {
			return nil, errors.New("XISF: checksum mismatch")
		}
	}
	if im.Compression == "" {
		if len(raw) != im.Size {
			return nil, errBlock
		}
		if im.Offset != 0 {
			return bytes.Clone(raw), nil
		}
		return raw, nil
	}
	return decompress(im, raw)
}

var errBlock = errors.New("XISF: invalid compressed block size")

func decompress(im *xisffile.Image, raw []byte) ([]byte, error) {
	parts := strings.Split(im.Compression, ":")
	if len(parts) < 2 || len(parts) > 3 {
		return nil, errBlock
	}
	codec, shuffle := strings.CutSuffix(parts[0], "+sh")
	n, err := strconv.Atoi(parts[1])
	if err != nil || n != im.Size {
		return nil, errBlock
	}
	item := 1
	if shuffle {
		if len(parts) != 3 {
			return nil, errBlock
		}
		item, err = strconv.Atoi(parts[2])
		if err != nil || item < 1 || item > 16 || n%item != 0 {
			return nil, errBlock
		}
	}
	switch codec {
	case "zlib", "zstd", "lz4", "lz4hc":
	default:
		return nil, fmt.Errorf("XISF: unknown compression %q", codec)
	}
	var data []byte
	if im.Subblocks == "" {
		data, err = inflate(codec, raw, n)
		if err != nil {
			return nil, err
		}
	} else {
		for block := range strings.SplitSeq(im.Subblocks, ":") {
			a, b, _ := strings.Cut(block, ",")
			stored, e1 := strconv.Atoi(a)
			size, e2 := strconv.Atoi(b)
			if e1 != nil || e2 != nil || stored < 1 || stored > len(raw) || size < 1 || size > n-len(data) {
				return nil, errBlock
			}
			chunk := raw[:stored]
			if stored != size {
				chunk, err = inflate(codec, chunk, size)
				if err != nil {
					return nil, err
				}
			}
			data = append(data, chunk...)
			raw = raw[stored:]
		}
		if len(raw) != 0 || len(data) != n {
			return nil, errBlock
		}
	}
	if item == 1 {
		return data, nil
	}
	out := make([]byte, n)
	for c := range item {
		for i := range n / item {
			out[i*item+c] = data[c*(n/item)+i]
		}
	}
	return out, nil
}
func inflate(codec string, src []byte, size int) ([]byte, error) {
	var r io.Reader
	switch codec {
	case "zstd":
		z, err := zstd.NewReader(bytes.NewReader(src), zstd.WithDecoderConcurrency(1), zstd.WithDecoderMaxMemory(imagelimit.MaxBytes))
		if err != nil {
			return nil, err
		}
		defer z.Close()
		r = z
	case "zlib":
		z, err := zlib.NewReader(bytes.NewReader(src))
		if err != nil {
			return nil, err
		}
		defer z.Close()
		r = z
	case "lz4", "lz4hc":
		if len(src) < size/256 {
			return nil, errBlock
		}
		dst := make([]byte, size)
		n, err := lz4.UncompressBlock(src, dst)
		if err != nil || n != size {
			return nil, errBlock
		}
		return dst, nil
	default:
		return nil, errBlock
	}
	dst, err := io.ReadAll(io.LimitReader(r, int64(size)+1))
	if err != nil {
		return nil, err
	}
	if len(dst) != size {
		return nil, errBlock
	}
	return dst, nil
}
