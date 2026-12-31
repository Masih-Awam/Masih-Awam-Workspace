package domain

import (
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"
)

var (
	ErrConflict         = errors.New("already exists")
	ErrInvalidProject   = errors.New("invalid project")
	ErrUnsupportedStack = errors.New("unsupported stack")
)

const (
	AuthoringModeLowCode  = "lowcode"
	AuthoringModeHighCode = "highcode"
)

var projectIDPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,62}$`)

var validProjectKinds = []string{"frontend", "backend", "fullstack", "database", "design"}

var validHighCodeKinds = []string{"general", "frontend", "backend", "fullstack", "database"}

var validHighCodeStacks = []string{
	"blank", "go", "rust", "nodejs", "react", "nextjs", "sqlite", "postgres", "mysql", "mariadb",
	"go_stdlib_api", "node_stdlib_api", "web_static_preview", "fullstack_offline",
	"go_fiber", "rust_axum", "node_express", "node_nestjs", "react_vite", "fullstack_react_api",
	"cli", "library", "worker", "sql", "media",
}

var nodeJSFrameworks = []string{"", "express", "fastify", "nestjs", "hapi"}

// Project is a persisted workspace project. Data holds the full JSON document edited by the Studio.
type Project struct {
	ID            string `gorm:"primaryKey;size:64"`
	Name          string `gorm:"size:200;not null"`
	Kind          string `gorm:"size:32;not null"`
	StackID       string `gorm:"size:64;not null"`
	AuthoringMode string `gorm:"size:16;default:lowcode"`
	OwnerID       string `gorm:"size:128;index"`
	Data          string `gorm:"type:text;not null"`
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

// NormalizeAuthoringMode returns "highcode" when mode is "highcode", and defaults to "lowcode" otherwise.
func NormalizeAuthoringMode(mode string) string {
	if mode == AuthoringModeHighCode {
		return AuthoringModeHighCode
	}
	return AuthoringModeLowCode
}

// ValidAuthoringMode reports whether mode is empty (legacy lowcode), "lowcode", or "highcode".
func ValidAuthoringMode(mode string) bool {
	return mode == "" || mode == AuthoringModeLowCode || mode == AuthoringModeHighCode
}

// ValidHighCodeKind reports whether kind is valid for a High-Code project.
func ValidHighCodeKind(kind string) bool {
	return slices.Contains(validHighCodeKinds, kind)
}

// ValidateHighCodeStack validates the kind/stack pairing for a newly created High-Code project.
func ValidateHighCodeStack(kind, stackID string) error {
	if !ValidHighCodeKind(kind) {
		return ErrInvalidProject
	}
	if !slices.Contains(validHighCodeStacks, stackID) {
		return ErrUnsupportedStack
	}
	return nil
}

// ValidProjectID reports whether id matches the sandbox-compatible project identifier format.
func ValidProjectID(id string) bool {
	return projectIDPattern.MatchString(id)
}

// ValidProjectKind reports whether kind is one of the known project types.
func ValidProjectKind(kind string) bool {
	return slices.Contains(validProjectKinds, kind)
}

// ValidateAvailableStack checks whether a newly created project uses an active kind, stack, and framework.
func ValidateAvailableStack(kind, stackID, frameworkID string) error {
	switch kind {
	case "frontend":
		if stackID == "react" {
			return nil
		}
	case "backend":
		if stackID == "nodejs" && slices.Contains(nodeJSFrameworks, frameworkID) {
			return nil
		}
	case "fullstack":
		if stackID == "nextjs" {
			return nil
		}
	case "database":
		if stackID == "sqlite" || stackID == "postgres" || stackID == "mysql" || stackID == "mariadb" {
			return nil
		}
	}
	return ErrUnsupportedStack
}

// CanAccessProject is the single ownership predicate shared by HTTP, MCP, and
// service layers. Legacy projects without an authoritative owner are fail-closed
// and require explicit adoption instead of becoming globally accessible.
func CanAccessProject(ownerID, userID string) bool {
	ownerID = strings.TrimSpace(ownerID)
	userID = strings.TrimSpace(userID)
	return ownerID != "" && userID != "" && ownerID == userID
}
