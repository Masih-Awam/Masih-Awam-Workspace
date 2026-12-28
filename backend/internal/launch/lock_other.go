//go:build !unix && !windows

package launch

func WithStartLock(_ string, fn func() error) error { return fn() }
