package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/config"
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

// runAdoptUnownedProjects explicitly assigns legacy projects without an owner to a named
// user ID. It is the documented recovery path after ownership checks become fail-closed.
func runAdoptUnownedProjects(args []string) error {
	fs := flag.NewFlagSet("adopt-unowned-projects", flag.ContinueOnError)
	owner := fs.String("owner", "", "owner user ID to assign to unowned legacy projects")
	projectsDir := fs.String("projects-dir", "", "projects directory (defaults to PROJECTS_DIR or XDG data projects)")
	var ids multiFlag
	fs.Var(&ids, "id", "optional project ID(s) to adopt (comma-separated or repeated)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	ownerID := strings.TrimSpace(*owner)
	if ownerID == "" {
		return fmt.Errorf("--owner <user-id> is required")
	}
	dir := strings.TrimSpace(*projectsDir)
	if dir == "" {
		dir = strings.TrimSpace(os.Getenv("PROJECTS_DIR"))
	}
	if dir == "" {
		dir = config.ResolveXDGPaths().ProjectsDir
	}
	projects, err := store.NewFileProjectStore(dir)
	if err != nil {
		return err
	}
	adopted, skipped, err := projects.AdoptUnownedProjects(context.Background(), ownerID, ids)
	if err != nil {
		return err
	}
	fmt.Printf("Adopted %d unowned project(s); skipped %d already-owned project(s).\n", len(adopted), len(skipped))
	for _, id := range adopted {
		fmt.Printf("adopted: %s\n", id)
	}
	return nil
}
