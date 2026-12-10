//go:build !linux

package main

import "errors"

func superviseAll() error {
	return errors.New("SANDBOX_ROLE=all is only supported on Linux")
}
