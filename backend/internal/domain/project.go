package domain

import (
	"errors"
	"regexp"
	"slices"
	"time"
)

var (
	ErrConflict         = errors.New("already exists")
	ErrInvalidProject   = errors.New("invalid project")
	ErrUnsupportedStack = errors.New("unsupported stack")
)

var projectIDPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,62}$`)

var validProjectKinds = []string{"frontend", "backend", "fullstack", "database", "design", "uiux"}

var nodeJSFrameworks = []string{"", "express", "fastify", "nestjs", "hapi"}

// Project is a persisted workspace project. Data holds the full JSON document edited by the Studio.
type Project struct {
	ID        string `gorm:"primaryKey;size:64"`
	Name      string `gorm:"size:200;not null"`
	Kind      string `gorm:"size:32;not null"`
	StackID   string `gorm:"size:64;not null"`
	Data      string `gorm:"type:text;not null"`
	CreatedAt time.Time
	UpdatedAt time.Time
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
	case "database":
		if stackID == "sqlite" || stackID == "postgres" || stackID == "mysql" || stackID == "mariadb" {
			return nil
		}
	case "uiux":
		if stackID == "html" {
			return nil
		}
	}
	return ErrUnsupportedStack
}
