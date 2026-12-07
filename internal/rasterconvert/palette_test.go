package rasterconvert

import (
	"context"
	"errors"
	"slices"
	"testing"
)

// This context cancels after work has started, without wall-clock scheduling or
// background goroutines. A sort that only polls at entry/exit cannot satisfy it.
type sortCancelContext struct {
	context.Context
	checks int
}

func (c *sortCancelContext) Err() error {
	c.checks++
	if c.checks >= 4 {
		return context.Canceled
	}
	return nil
}

func TestMedianColorSortCancellationAndOrdering(t *testing.T) {
	keys := make([]uint32, 32769)
	for i := range keys {
		keys[i] = uint32(i) * 0x9e3779 & 0xffffff
	}
	for channel := 0; channel < 3; channel++ {
		actual, want := slices.Clone(keys), slices.Clone(keys)
		shift := uint(16 - channel*8)
		slices.SortFunc(want, func(a, b uint32) int {
			if first, second := int(a>>shift&255), int(b>>shift&255); first != second {
				return first - second
			}
			return int(a) - int(b)
		})
		if e := sortColors(context.Background(), actual, channel); e != nil || !slices.Equal(actual, want) {
			t.Errorf("channel %d: sort order differs from original comparator: %v", channel, e)
		}
		ctx := &sortCancelContext{Context: context.Background()}
		if e := sortColors(ctx, slices.Clone(keys), channel); !errors.Is(e, context.Canceled) {
			t.Errorf("channel %d: cancellation inside ongoing sort ignored: %v", channel, e)
		}
	}
}
