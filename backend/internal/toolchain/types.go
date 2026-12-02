// Package toolchain defines the shared request/response types for on-demand language toolchains in the sandbox.
package toolchain

// Item describes one bundled language toolchain and whether it has been installed in the sandbox.
type Item struct {
	Stack     string   `json:"stack"`
	Name      string   `json:"name"`
	Bundled   string   `json:"bundled"`
	Installed string   `json:"installed,omitempty"`
	Tools     []string `json:"tools"`
}

// File represents one generated source or config file to verify/format or return.
type File struct {
	Path    string `json:"path"`
	Content string `json:"content"`
}

// VerifyRequest asks the sandbox to format, lint, typecheck, and unit-test a generated project bundle.
type VerifyRequest struct {
	Stack string `json:"stack"`
	Files []File `json:"files"`
}

// VerifyStep records the outcome of one pipeline stage (format/lint, typecheck, unit tests).
type VerifyStep struct {
	Name       string `json:"name"`
	OK         bool   `json:"ok"`
	DurationMs int64  `json:"durationMs"`
	Output     string `json:"output,omitempty"`
}

// VerifyResult is returned by the sandbox after verifying a generated project bundle.
type VerifyResult struct {
	OK      bool         `json:"ok"`
	Steps   []VerifyStep `json:"steps"`
	Files   []File       `json:"files"`
	Message string       `json:"message,omitempty"`
}

// TestRunRequest asks the sandbox to execute Vitest on generated source files with an optional -t filter.
type TestRunRequest struct {
	Stack     string `json:"stack"`
	Files     []File `json:"files"`
	NameRegex string `json:"nameRegex,omitempty"`
}

// TestCaseOutcome represents one parsed Vitest assertionResult mapped back to its Studio suite/case IDs.
type TestCaseOutcome struct {
	SuiteID         string   `json:"suiteId,omitempty"`
	CaseID          string   `json:"caseId,omitempty"`
	Title           string   `json:"title"`
	FullName        string   `json:"fullName"`
	Status          string   `json:"status"`
	DurationMs      float64  `json:"durationMs"`
	FailureMessages []string `json:"failureMessages,omitempty"`
}

// TestRunResult is returned by the sandbox after executing generated Vitest unit tests.
type TestRunResult struct {
	OK         bool              `json:"ok"`
	Total      int               `json:"total"`
	Passed     int               `json:"passed"`
	Failed     int               `json:"failed"`
	DurationMs int64             `json:"durationMs"`
	Cases      []TestCaseOutcome `json:"cases"`
	Output     string            `json:"output,omitempty"`
}
