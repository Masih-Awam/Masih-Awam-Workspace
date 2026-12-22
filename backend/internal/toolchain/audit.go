package toolchain

// DependencyVulnSummary counts discovered vulnerabilities grouped by npm severity.
type DependencyVulnSummary struct {
	Info     int `json:"info"`
	Low      int `json:"low"`
	Moderate int `json:"moderate"`
	High     int `json:"high"`
	Critical int `json:"critical"`
	Total    int `json:"total"`
}

// DependencyVulnerability describes one advisory affecting a direct or transitive package.
type DependencyVulnerability struct {
	Package      string   `json:"package"`
	Severity     string   `json:"severity"`
	Title        string   `json:"title,omitempty"`
	URL          string   `json:"url,omitempty"`
	Range        string   `json:"range,omitempty"`
	IsDirect     bool     `json:"isDirect"`
	Via          []string `json:"via,omitempty"`
	FixAvailable string   `json:"fixAvailable,omitempty"`
}

// DependencyNode represents one library in the project's dependency graph (lib A -> lib B).
type DependencyNode struct {
	Name            string                    `json:"name"`
	Version         string                    `json:"version"`
	Direct          bool                      `json:"direct"`
	Dev             bool                      `json:"dev,omitempty"`
	Dependencies    []string                  `json:"dependencies,omitempty"`
	Dependents      []string                  `json:"dependents,omitempty"`
	Vulnerabilities []DependencyVulnerability `json:"vulnerabilities,omitempty"`
}

// DependencyAuditRequest asks the sandbox to build a dependency graph and audit a package.json.
type DependencyAuditRequest struct {
	Stack       string `json:"stack"`
	PackageJSON string `json:"packageJson"`
}

// DependencyAuditReport contains the project's resolved dependency graph and npm audit findings.
type DependencyAuditReport struct {
	OK              bool                      `json:"ok"`
	AuditedAt       string                    `json:"auditedAt"`
	TotalPackages   int                       `json:"totalPackages"`
	DirectCount     int                       `json:"directCount"`
	Summary         DependencyVulnSummary     `json:"summary"`
	Vulnerabilities []DependencyVulnerability `json:"vulnerabilities"`
	Graph           []DependencyNode          `json:"graph"`
	Overrides       map[string]string         `json:"overrides,omitempty"`
	Error           string                    `json:"error,omitempty"`
}
