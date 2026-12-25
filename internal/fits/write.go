package fits

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
)

// TextCard escapes FITS strings. Commentary cards have no value indicator.
func TextCard(key, value string) (string, error) {
	if len(value) > 72 || strings.TrimSpace(value) != value {
		return "", errors.New("FITS: invalid spacing or excessive card length")
	}
	for i := range len(value) {
		if value[i] < 32 || value[i] > 126 {
			return "", errors.New("FITS: expected printable ASCII")
		}
	}
	var s string
	if key == "COMMENT" || key == "HISTORY" {
		s = fmt.Sprintf("%-8s%s", key, value)
	} else {
		s = fmt.Sprintf("%-8s= '%-8s'", key, strings.ReplaceAll(value, "'", "''"))
	}
	if len(s) > 80 {
		return "", errors.New("FITS: string exceeds one card")
	}
	return fmt.Sprintf("%-80s", s), nil
}

func FinishHeader(cards []byte) ([]byte, error) {
	if len(cards)%80 != 0 || len(cards)+80 > maxHeaders/Block*Block {
		return nil, errors.New("FITS: invalid header size")
	}
	cards = append(cards, fmt.Sprintf("%-80s", "END")...)
	return append(cards, bytes.Repeat([]byte{' '}, (Block-len(cards)%Block)%Block)...), nil
}
