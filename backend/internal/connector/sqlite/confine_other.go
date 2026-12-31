//go:build !linux

package sqlite

// ConfineProcess is a no-op outside Linux; the engine-level SQL file-access
// policy remains enforced in all connector processes.
func ConfineProcess(_ string) error { return nil }
