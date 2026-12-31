package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/config"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/launch"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sandboxd"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/store"
)

// runAdoptLegacySQLite is the explicit offline operator path for assigning a
// legacy flat SQLite database that was absent or ambiguous in the frozen
// pre-upgrade ownership inventory. It never runs while the Workspace server is
// active and never changes the project's saved database connection.
func runAdoptLegacySQLite(args []string) error {
	fs := flag.NewFlagSet("adopt-legacy-sqlite", flag.ContinueOnError)
	project := fs.String("project", "", "existing project ID that will own the legacy SQLite database")
	database := fs.String("database", "", "legacy SQLite relative database path (for example app.db)")
	reason := fs.String("reason", "", "operator audit reason for the adoption")
	operator := fs.String("operator", "", "operator identity recorded in the ownership inventory")
	force := fs.Bool("force", false, "explicitly replace an existing unique/adopted owner of this legacy database")
	if err := fs.Parse(args); err != nil {
		return err
	}
	projectID := strings.TrimSpace(*project)
	dbPath := strings.TrimSpace(*database)
	if projectID == "" || dbPath == "" {
		return errors.New("specify both --project <project-id> and --database <relative-db-path>")
	}
	paths, err := launch.ApplyConfigDefaults(launch.ServeFlags{})
	if err != nil {
		return err
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	releaseLock, acquired, lockErr := launch.TryAcquireStartLock(paths.LockFile)
	if lockErr != nil {
		return fmt.Errorf("acquire workspace lifecycle lock: %w", lockErr)
	}
	if !acquired {
		return errors.New("workspace is running or another adoption process holds the lifecycle lock; stop Workspace and retry")
	}
	defer releaseLock()

	projects, err := store.NewFileProjectStore(cfg.ProjectsDir)
	if err != nil {
		return err
	}
	list, err := projects.ListProjects(context.Background())
	if err != nil {
		return fmt.Errorf("verify project %q: %w", projectID, err)
	}
	found := false
	for _, item := range list {
		if item.ID == projectID {
			found = true
			break
		}
	}
	if !found {
		return fmt.Errorf("project %q does not exist; create the project before adopting its legacy SQLite database", projectID)
	}
	adoptedBy := strings.TrimSpace(*operator)
	if adoptedBy == "" {
		adoptedBy = strings.TrimSpace(os.Getenv("USER"))
	}
	if adoptedBy == "" {
		adoptedBy = strings.TrimSpace(os.Getenv("USERNAME"))
	}
	if adoptedBy == "" {
		adoptedBy = "offline-operator"
	}
	stateDir := envOr("SANDBOX_STATE_DIR", paths.SandboxStateDir)
	dbDir := envOr("PROJECT_DB_DIR", paths.ProjectDBDir)
	if err := sandboxd.AdoptLegacySQLite(stateDir, dbDir, projectID, dbPath, *force, adoptedBy, *reason); err != nil {
		return err
	}
	fmt.Printf("Adopted legacy SQLite database %q for project %s (operator %s).\n", dbPath, projectID, adoptedBy)
	return nil
}
