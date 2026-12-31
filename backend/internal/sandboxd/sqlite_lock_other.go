//go:build !unix && !windows

package sandboxd

func withSQLiteMigrationLock(_ *Connections, fn func() error) error { return fn() }
