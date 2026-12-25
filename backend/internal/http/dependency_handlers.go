package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/gofiber/fiber/v2"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sandbox"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/studio"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

func (s *server) auditProjectDependencies(ctx context.Context, projectID string) (toolchain.DependencyAuditReport, error) {
	p, err := s.opt.Projects.ProjectByID(ctx, projectID)
	if err != nil {
		return toolchain.DependencyAuditReport{}, err
	}
	parsedIR, err := codegen.ParseProjectJSON(p.ID, p.Data)
	if err != nil {
		return toolchain.DependencyAuditReport{}, err
	}
	var files []toolchain.File
	if strings.EqualFold(parsedIR.Kind, "fullstack") && parsedIR.StackID == "nextjs" {
		files, err = codegen.GenerateNextJS(parsedIR)
	} else if strings.EqualFold(parsedIR.Kind, "frontend") && parsedIR.StackID == "react" {
		files, err = codegen.GenerateReact(parsedIR)
	} else {
		files, err = codegen.GenerateNodeJS(parsedIR)
	}
	if err != nil {
		return toolchain.DependencyAuditReport{}, err
	}
	var pkgJSON string
	for _, f := range files {
		if f.Path == "package.json" {
			pkgJSON = f.Content
			break
		}
	}
	if pkgJSON == "" {
		return toolchain.DependencyAuditReport{OK: true}, nil
	}
	if s.opt.Sandbox == nil {
		return toolchain.DependencyAuditReport{}, sandbox.ErrNotConfigured
	}
	return s.opt.Sandbox.AuditToolchain(ctx, "nodejs", pkgJSON)
}

func (s *server) getProjectDependencies(c *fiber.Ctx) error {
	projectID := c.Params("project")
	rep, err := s.auditProjectDependencies(c.UserContext(), projectID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return writeProblem(c, http.StatusNotFound, "Not Found", err.Error())
		}
		if errors.Is(err, sandbox.ErrNotConfigured) {
			return writeProblem(c, http.StatusServiceUnavailable, "Sandbox Unavailable", err.Error())
		}
		if errors.Is(err, sandbox.ErrToolchainNotInstalled) {
			return writeProblem(c, http.StatusPreconditionFailed, "Toolchain Not Installed", err.Error())
		}
		return writeProblem(c, http.StatusInternalServerError, "Dependency Audit Failed", err.Error())
	}
	return c.JSON(rep)
}

func (s *server) updateProjectDependencyOverrides(c *fiber.Ctx) error {
	projectID := c.Params("project")
	var body struct {
		Overrides map[string]string `json:"overrides"`
	}
	if err := json.Unmarshal(c.Body(), &body); err != nil {
		return writeProblem(c, http.StatusBadRequest, "Invalid JSON", err.Error())
	}
	if body.Overrides == nil {
		body.Overrides = map[string]string{}
	}
	var nextVer int64
	if atomic, ok := s.opt.Projects.(AtomicProjectStore); ok {
		_, ver, err := atomic.MutateProject(c.UserContext(), projectID, nil, func(current domain.Project) (domain.Project, error) {
			doc, err := studio.ParseDocument(current.Data)
			if err != nil {
				return domain.Project{}, err
			}
			if err := studio.UpdateProjectSettings(doc, studio.UpdateSettingsInput{DependencyOverrides: body.Overrides}); err != nil {
				return domain.Project{}, err
			}
			raw, err := json.Marshal(doc)
			if err != nil {
				return domain.Project{}, err
			}
			current.Data = string(raw)
			return current, nil
		})
		if err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				return writeProblem(c, http.StatusNotFound, "Not Found", err.Error())
			}
			if errors.Is(err, studio.ErrInvalidDocument) || errors.Is(err, domain.ErrInvalidProject) {
				return writeProblem(c, http.StatusBadRequest, "Invalid Overrides", err.Error())
			}
			return projectError(c, err)
		}
		nextVer = ver
	} else {
		p, err := s.opt.Projects.ProjectByID(c.UserContext(), projectID)
		if err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				return writeProblem(c, http.StatusNotFound, "Not Found", err.Error())
			}
			return writeProblem(c, http.StatusInternalServerError, "Load Project Failed", err.Error())
		}
		doc, err := studio.ParseDocument(p.Data)
		if err != nil {
			return writeProblem(c, http.StatusBadRequest, "Invalid Document", err.Error())
		}
		if err := studio.UpdateProjectSettings(doc, studio.UpdateSettingsInput{DependencyOverrides: body.Overrides}); err != nil {
			return writeProblem(c, http.StatusBadRequest, "Invalid Overrides", err.Error())
		}
		raw, err := json.Marshal(doc)
		if err != nil {
			return writeProblem(c, http.StatusInternalServerError, "Marshal Failed", err.Error())
		}
		p.Data = string(raw)
		if err := s.opt.Projects.SaveProject(c.UserContext(), p); err != nil {
			return writeProblem(c, http.StatusInternalServerError, "Save Failed", err.Error())
		}
	}
	if nextVer > 0 && s.events != nil {
		s.events.Publish(studio.ProjectEvent{Type: "project.updated", ProjectID: projectID, Version: nextVer, Source: "http"})
	}
	rep, err := s.auditProjectDependencies(c.UserContext(), projectID)
	if err != nil {
		return c.JSON(fiber.Map{"ok": true, "overrides": body.Overrides, "error": err.Error()})
	}
	return c.JSON(rep)
}
