package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/config"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/launch"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/store"
)

type multiFlag []string

func (m *multiFlag) String() string { return strings.Join(*m, ",") }
func (m *multiFlag) Set(v string) error {
	for _, part := range strings.Split(v, ",") {
		if part = strings.TrimSpace(part); part != "" {
			*m = append(*m, part)
		}
	}
	return nil
}

// runAdoptUnownedProjects explicitly assigns legacy projects without an owner
// to a verified existing user. It is the documented offline recovery path after
// ownership checks become fail-closed.
func runAdoptUnownedProjects(args []string) error {
	fs := flag.NewFlagSet("adopt-unowned-projects", flag.ContinueOnError)
	ownerEmail := fs.String("owner-email", "", "existing user email to assign as project owner")
	ownerID := fs.String("owner-id", "", "existing user ID to assign as project owner")
	projectsDir := fs.String("projects-dir", "", "projects directory (defaults to effective PROJECTS_DIR/XDG path)")
	all := fs.Bool("all", false, "explicitly confirm bulk adoption of all currently unowned projects")
	var ids multiFlag
	fs.Var(&ids, "id", "project ID(s) to adopt (comma-separated or repeated)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	email := strings.ToLower(strings.TrimSpace(*ownerEmail))
	id := strings.TrimSpace(*ownerID)
	if (email == "") == (id == "") {
		return fmt.Errorf("specify exactly one of --owner-email <email> or --owner-id <user-id>")
	}
	if len(ids) == 0 && !*all {
		return fmt.Errorf("select explicit project IDs with --id <id> or confirm bulk adoption with --all")
	}
	// Resolve the same effective XDG/MAWAM_HOME defaults used by serve/desktop.
	paths, err := launch.ApplyConfigDefaults(launch.ServeFlags{})
	if err != nil {
		return err
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	if strings.EqualFold(cfg.DBDriver, "sqlite") {
		if _, statErr := os.Stat(cfg.DBDSN); statErr != nil {
			return fmt.Errorf("application database %q is not accessible: %w", cfg.DBDSN, statErr)
		}
	}
	// Offline exclusion: the serving daemon holds the profile lifecycle lock for
	// its whole lifetime, and concurrent adoption processes take the same lock here.
	// Refuse rather than racing a live server's project reads/mutations.
	releaseLock, acquired, lockErr := launch.TryAcquireStartLock(paths.LockFile)
	if lockErr != nil {
		return fmt.Errorf("acquire workspace lifecycle lock: %w", lockErr)
	}
	if !acquired {
		return fmt.Errorf("workspace is running or another adoption process holds the lifecycle lock; stop Workspace and retry")
	}
	defer releaseLock()

	db, err := store.Open(cfg.DBDriver, cfg.DBDSN)
	if err != nil {
		return fmt.Errorf("open application database: %w", err)
	}
	if sqlDB, err := db.DB(); err == nil {
		defer func() { _ = sqlDB.Close() }()
	}
	repo := store.NewRepo(db)
	var userEmailResult string
	var resolvedOwnerID string
	if email != "" {
		user, lookupErr := repo.UserByEmail(context.Background(), email)
		if lookupErr != nil {
			return fmt.Errorf("verify owner email %q: %w", email, lookupErr)
		}
		resolvedOwnerID = user.ID
		userEmailResult = user.Email
	} else {
		user, lookupErr := repo.UserByID(context.Background(), id)
		if lookupErr != nil {
			return fmt.Errorf("verify owner ID %q: %w", id, lookupErr)
		}
		resolvedOwnerID = user.ID
		userEmailResult = user.Email
	}
	dir := strings.TrimSpace(*projectsDir)
	if dir == "" {
		dir = cfg.ProjectsDir
	}
	projects, err := store.NewFileProjectStore(dir)
	if err != nil {
		return err
	}
	adopted, skipped, err := projects.AdoptUnownedProjects(context.Background(), resolvedOwnerID, ids, *all)
	if err != nil {
		return err
	}
	fmt.Printf("Adopted %d unowned project(s) for %s (%s); skipped %d already-owned project(s).\n", len(adopted), userEmailResult, resolvedOwnerID, len(skipped))
	for _, adoptedID := range adopted {
		fmt.Printf("adopted: %s\n", adoptedID)
	}
	return nil
}
