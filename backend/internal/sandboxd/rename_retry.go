package sandboxd

import (
	"fmt"
	"os"
	"time"
)

// renameWithRetry retries a rename only when the platform classifier reports a
// transient sharing/access conflict (for example, a Windows loader or scanner
// still releasing a handle inside the staged directory).
func renameWithRetry(oldpath, newpath string, renameFn func(string, string) error, retryable func(error) bool, attempts int, delay time.Duration) error {
	if renameFn == nil {
		renameFn = os.Rename
	}
	if attempts < 1 {
		attempts = 1
	}
	var err error
	for i := 0; i < attempts; i++ {
		err = renameFn(oldpath, newpath)
		if err == nil {
			return nil
		}
		if !retryable(err) {
			return err
		}
		if i == attempts-1 {
			return fmt.Errorf("rename remained blocked after %d attempts: %w", attempts, err)
		}
		time.Sleep(delay * time.Duration(i+1))
	}
	return err
}
