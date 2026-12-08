package toolchain

import "time"

// RuntimeStatus describes the live state of a generated backend server running in the sandbox.
type RuntimeStatus struct {
	ProjectID string     `json:"projectId"`
	Stack     string     `json:"stack"`
	Running   bool       `json:"running"`
	Port      int        `json:"port"`
	ProxyURL  string     `json:"proxyUrl,omitempty"`
	StartedAt *time.Time `json:"startedAt,omitempty"`
	Error     string     `json:"error,omitempty"`
	Logs      []string   `json:"logs,omitempty"`
}

// RuntimeStartRequest carries the published backend files and the backend project's own env vars.
type RuntimeStartRequest struct {
	Stack     string            `json:"stack"`
	Files     []File            `json:"files"`
	Env       map[string]string `json:"env,omitempty"`
	// PublicEnv is non-omitempty so an explicitly empty map {} is preserved vs omitted nil.
	PublicEnv map[string]string `json:"publicEnv"`
}
