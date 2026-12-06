// Package corecheck is the one place this module touches the core repository.
// Hashing and chain verification go through here so that they are performed by
// the core's own code, not by a copy of it.
package corecheck

import (
	"context"
	"errors"
)

// ErrNotImplemented means no verification took place. It says nothing about
// whether the data is good.
var ErrNotImplemented = errors.New("corecheck: verification is not implemented")

// VerifyDir checks every chain in a run store directory.
//
// Not implemented yet: it always returns ErrNotImplemented.
func VerifyDir(ctx context.Context, dir string) error {
	return ErrNotImplemented
}
