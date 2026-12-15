package gif

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"

	"github.com/rabenauge/picsetgo/metadata/internal/animation"
)

const (
	maxComments     = 16 << 10
	maxCommentBytes = 16 << 20
)

type commentBlock struct {
	start, end int // Includes the extension introducer through its terminator.
	data       []byte
}

type frame struct{ start, control int }

type document struct {
	frames                  []frame
	loop                    int
	ambiguousLoop           bool
	transparent, interlaced bool
	width, height           int
	version                 string
	end                     int
	headerEnd               int // First block after the optional global color table.
	comments                []commentBlock
}

func parse(ctx context.Context, data []byte) (*document, error) {
	return scan(ctx, data, nil)
}

func scan(ctx context.Context, data []byte, extension func(start, end int) error) (*document, error) {
	if len(data) < 13 || (string(data[:6]) != "GIF87a" && string(data[:6]) != "GIF89a") {
		return nil, errors.New("gif: invalid header")
	}
	doc := document{version: string(data[:6]), width: uint16At(data[6:]), height: uint16At(data[8:])}
	if doc.width == 0 || doc.height == 0 {
		return nil, errors.New("gif: empty logical screen")
	}
	pos, err := skipColorTable(data, 13, data[10])
	if err != nil {
		return nil, err
	}
	doc.headerEnd = pos
	commentBytes := 0
	control := 0
	for pos < len(data) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		start := pos
		pos++
		switch data[start] {
		case 0x3b:
			doc.end = pos
			return &doc, nil
		case 0x2c:
			pos, err = skipImage(ctx, data, pos, doc.width, doc.height)
			if err == nil {
				if len(doc.frames) >= animation.MaxFrames {
					return nil, errors.New("gif: too many frames")
				}
				doc.frames = append(doc.frames, frame{start, control})
				control = 0
				doc.interlaced = doc.interlaced || data[start+9]&0x40 != 0
			}
		case 0x21:
			if pos == len(data) {
				return nil, errors.New("gif: missing extension label")
			}
			label := data[pos]
			pos++
			switch label {
			case 0xfe:
				if len(doc.comments) >= maxComments {
					return nil, errors.New("gif: too many comments")
				}
				var size int
				pos, size, err = subBlocks(ctx, data, pos, maxCommentBytes-commentBytes)
				if err == nil {
					payload, err := joinComment(ctx, data[start+2:pos], size)
					if err != nil {
						return nil, err
					}
					doc.comments = append(doc.comments, commentBlock{start, pos, payload})
					commentBytes += size
				}
			case 0xf9:
				if len(data)-pos < 6 || data[pos] != 4 || data[pos+5] != 0 {
					return nil, errors.New("gif: invalid graphic control extension")
				}
				control = start
				doc.transparent = doc.transparent || data[pos+1]&1 != 0
				pos += 6
			default:
				// Plain text and application extensions have a fixed-size
				// header before the variable-length data sub-blocks.
				if label == 0x01 || label == 0xff {
					headerSize := 12
					if label == 0xff {
						headerSize = 11
						// Some Adobe encoders use ten bytes, also accepted by image/gif.
						if pos < len(data) && data[pos] == 10 {
							headerSize = 10
						}
					}
					if len(data)-pos < 1+headerSize || int(data[pos]) != headerSize {
						return nil, fmt.Errorf("gif: invalid extension %#x header", label)
					}
					pos += 1 + headerSize
				}
				pos, _, err = subBlocks(ctx, data, pos, len(data))
				if label == 1 {
					control = 0
				} // Plain text consumes its graphic control.
				if err == nil && label == 0xff && data[start+2] == 11 {
					name := string(data[start+3 : start+14])
					if name == "NETSCAPE2.0" || name == "ANIMEXTS1.0" {
						if pos-start != 19 || data[start+14] != 3 || data[start+15] != 1 || doc.loop != 0 {
							doc.ambiguousLoop = true
						} else {
							doc.loop = start
						}
					}
				}
			}
			if err == nil && extension != nil {
				err = extension(start, pos)
			}
		default:
			return nil, fmt.Errorf("gif: unknown block %#x at offset %d", data[start], start)
		}
		if err != nil {
			return nil, err
		}
	}
	return nil, errors.New("gif: missing trailer")
}

func uint16At(data []byte) int { return int(binary.LittleEndian.Uint16(data)) }

func skipColorTable(data []byte, pos int, flags byte) (int, error) {
	if flags&0x80 != 0 {
		size := 3 << (1 + (flags & 7))
		if len(data)-pos < size {
			return 0, errors.New("gif: truncated color table")
		}
		pos += size
	}
	return pos, nil
}

func skipImage(ctx context.Context, data []byte, pos, width, height int) (int, error) {
	if len(data)-pos < 9 {
		return 0, errors.New("gif: truncated image descriptor")
	}
	desc := data[pos : pos+9]
	left, top := uint16At(desc), uint16At(desc[2:])
	w, h := uint16At(desc[4:]), uint16At(desc[6:])
	if w == 0 || h == 0 || left+w > width || top+h > height {
		return 0, errors.New("gif: invalid image bounds")
	}
	pos, err := skipColorTable(data, pos+9, desc[8])
	if err != nil {
		return 0, err
	}
	if pos == len(data) || data[pos] < 2 || data[pos] > 8 {
		return 0, errors.New("gif: invalid image code size")
	}
	end, size, err := subBlocks(ctx, data, pos+1, len(data))
	if err == nil && size == 0 {
		return 0, errors.New("gif: empty image data")
	}
	return end, err
}

// subBlocks returns the offset after the zero terminator and the sum of the
// payload sizes. Unrelated extensions and image data need no allocations.
func subBlocks(ctx context.Context, data []byte, pos, budget int) (int, int, error) {
	size := 0
	for pos < len(data) {
		if err := ctx.Err(); err != nil {
			return 0, 0, err
		}
		n := int(data[pos])
		pos++
		if n == 0 {
			return pos, size, nil
		}
		if len(data)-pos < n {
			return 0, 0, errors.New("gif: truncated sub-block")
		}
		if n > budget-size {
			return 0, 0, errors.New("gif: comments exceed metadata byte limit")
		}
		pos += n
		size += n
	}
	return 0, 0, errors.New("gif: missing sub-block terminator")
}

// raw has already been checked by subBlocks. A one-block comment can borrow
// the original bytes. Multiple sub-blocks share a single, exact allocation.
func joinComment(ctx context.Context, raw []byte, size int) ([]byte, error) {
	if size == int(raw[0]) {
		return raw[1 : 1+size : 1+size], nil
	}
	payload := make([]byte, 0, size)
	for raw[0] != 0 {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		end := 1 + int(raw[0])
		payload = append(payload, raw[1:end]...)
		raw = raw[end:]
	}
	return payload, nil
}
