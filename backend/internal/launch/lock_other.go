//go:build !unix && !windows

package launch

// AcquireStartLock runs without an OS lock on platforms with no supported lock primitive.
func AcquireStartLock(_ string) (func(), error) { return func() {}, nil }

func WithStartLock(_ string, fn func() error) error { return fn() }

// TryAcquireDesktopLock is a no-op on platforms without an OS file lock.
func TryAcquireDesktopLock(_ string) (func(), bool, error) { return func() {}, true, nil }

// TryAcquireStartLock is a no-op fallback where no OS lock primitive is supported.
func TryAcquireStartLock(_ string) (func(), bool, error) { return func() {}, true, nil }
