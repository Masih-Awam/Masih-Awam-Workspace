//go:build !unix && !windows

package sandboxd

import (
	"math"
	"os"
)

// availableDiskBytes verifies path exists on non-Unix platforms where syscall.Statfs
// is unavailable and returns math.MaxUint64 so callers do not fail spuriously.
func availableDiskBytes(path string) (uint64, error) {
	if _, err := os.Stat(path); err != nil {
		return 0, err
	}
	return math.MaxUint64, nil
}
