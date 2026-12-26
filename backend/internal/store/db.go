// Package store is the GORM persistence layer. Nothing here is SQLite-specific except Open's SQLite branch.
package store

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
)

// Open connects to the configured database. sqlite is the default; postgres and mysql take a DSN as-is.
func Open(driver, dsn string) (*gorm.DB, error) {
	cfg := &gorm.Config{
		// A wrong login is a normal event, not an error, and SQL parameters (emails) must stay out of the logs.
		Logger: logger.New(log.New(os.Stderr, "", log.LstdFlags), logger.Config{
			SlowThreshold:             500 * time.Millisecond,
			LogLevel:                  logger.Warn,
			IgnoreRecordNotFoundError: true,
			ParameterizedQueries:      true,
		}),
		NowFunc: func() time.Time { return time.Now().UTC() },
	}
	switch driver {
	case "", "sqlite":
		return openSQLite(dsn, cfg)
	case "postgres":
		return gorm.Open(postgres.Open(dsn), cfg)
	case "mysql", "mariadb":
		return gorm.Open(mysql.Open(dsn), cfg)
	}
	return nil, fmt.Errorf("unsupported DB_DRIVER %q (use sqlite, postgres, mysql or mariadb)", driver)
}

// openSQLite opens a file database with the write-ahead log (the journal) turned on.
// WAL lets readers proceed while a write is in flight and survives a crash without a rollback journal.
// The pragmas run on every new connection because they are part of the DSN.
func openSQLite(path string, cfg *gorm.Config) (*gorm.DB, error) {
	inMemory := path == ":memory:" || strings.Contains(path, "mode=memory")
	if !inMemory {
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			return nil, fmt.Errorf("create database directory: %w", err)
		}
	}
	sep := "?"
	if strings.Contains(path, "?") {
		sep = "&"
	}
	dsn := path + sep + "_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)&_pragma=synchronous(NORMAL)"

	db, err := gorm.Open(sqlite.Open(dsn), cfg)
	if err != nil {
		return nil, err
	}
	sqlDB, err := db.DB()
	if err != nil {
		return nil, err
	}
	// One writer at a time is all a login server needs, and it avoids "database is locked".
	sqlDB.SetMaxOpenConns(1)

	if !inMemory {
		var mode string
		if err := sqlDB.QueryRow("PRAGMA journal_mode").Scan(&mode); err != nil {
			return nil, fmt.Errorf("read journal_mode: %w", err)
		}
		if !strings.EqualFold(mode, "wal") {
			return nil, fmt.Errorf("sqlite journal_mode is %q, expected wal", mode)
		}
	}
	return db, nil
}

// Close closes the underlying SQL connection pool cleanly.
func Close(db *gorm.DB) error {
	if db == nil {
		return nil
	}
	sqlDB, err := db.DB()
	if err != nil {
		return err
	}
	return sqlDB.Close()
}

// Migrate creates or updates every table.
func Migrate(db *gorm.DB) error {
	return db.AutoMigrate(
		&domain.User{},
		&domain.Client{},
		&domain.AuthCode{},
		&domain.Session{},
		&domain.RefreshToken{},
		&domain.SigningKey{},
		&domain.MCPToken{},
		&domain.Project{},
		&domain.MigrationJournal{},
		&domain.QueryHistory{},
		&domain.GitHubConnection{},
		&domain.GitHubProjectBinding{},
		&domain.GitHubOperationAudit{},
		&domain.GitHubStagedEntry{},
		&domain.GitHubLocalCommit{},
	)
}
