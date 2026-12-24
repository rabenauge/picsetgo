package all

import (
	"context"
	"errors"
	"io"

	"github.com/rabenauge/picsetgo/internal/mpo"
)

func init() {
	identifyMPO = func(ctx context.Context, r io.ReaderAt, size int64) (string, error) {
		_, err := mpo.Directory(ctx, r, size)
		if errors.Is(err, mpo.ErrNotMPO) {
			return "jpeg", nil
		}
		if err != nil {
			return "", err
		}
		return "mpo", nil
	}
}
