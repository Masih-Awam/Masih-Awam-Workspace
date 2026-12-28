package httpapi

import (
	"context"
	"strings"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/sandbox"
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
		return toolchain.DependencyAuditReport{
			OK:    false,
			Error: "No package.json was generated for this Low-Code project; dependencies were not audited.",
		}, nil
	}
	if s.opt.Sandbox == nil {
		return toolchain.DependencyAuditReport{}, sandbox.ErrNotConfigured
	}
	return s.opt.Sandbox.AuditToolchain(ctx, "nodejs", pkgJSON)
}
