package core

import (
	"errors"
	"fmt"

	"github.com/dgavrilov/intact"
)

var sentinels = [...]error{
	intact.ErrNotFound, intact.ErrInvalidPath, intact.ErrTypeMismatch, intact.ErrOutOfRange,
	intact.ErrAlreadyExists, intact.ErrUnsupported, intact.ErrEncoding, intact.ErrSyntax,
	intact.ErrTransaction,
}

// classify guarantees that a backend error matches a documented sentinel.
func classify(op string, err error) error {
	for _, sentinel := range sentinels {
		if errors.Is(err, sentinel) {
			return fmt.Errorf("%s: %w", op, err)
		}
	}
	return fmt.Errorf("%s: %w: %w", op, intact.ErrUnsupported, err)
}
