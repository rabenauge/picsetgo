package main

import (
	"errors"
	"strconv"

	"github.com/rabenauge/picsetgo/formats/tim"
)

func init() {
	timEncodeOptions = func(value string) (any, error) {
		depth, err := strconv.Atoi(value)
		if err != nil || (depth != 4 && depth != 8 && depth != 16 && depth != 24) {
			return nil, errors.New("TIM bit depth must be 4, 8, 16 or 24")
		}
		return &tim.EncodeOptions{BitDepth: depth}, nil
	}
}
