package httpapi

import (
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/codegen"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/publish"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

func measuredExactCoverage(proj codegen.IRProject, res toolchain.VerifyResult) (*ExactCoverageEvidence, int) {
	return publish.MeasuredExactCoverage(proj, res)
}

func publishPreviewRoutes(proj codegen.IRProject, includeDefaultNextRoute bool) []string {
	return publish.PreviewRoutes(proj, includeDefaultNextRoute)
}

func buildCoverageVerifyStep(proj codegen.IRProject, res toolchain.VerifyResult) (toolchain.VerifyStep, float64, string) {
	_, covPct, covWarn, step, _ := publish.EvaluateCoverage(proj, res)
	return step, covPct, covWarn
}
