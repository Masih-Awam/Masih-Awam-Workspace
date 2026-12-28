// Package dependency defines the shared dependency-management operation and error contract
// used by the Go sandbox, the HTTP API and the remote sandbox client.
package dependency

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Kind identifies the dependency catalog family.
type Kind string

const (
	KindConnector Kind = "connector"
	KindToolchain Kind = "toolchain"
)

// Action is an explicit, reviewed dependency operation. Client-supplied URLs, versions or commands
// are never accepted; the server resolves all of them from the reviewed catalog.
type Action string

const (
	ActionInstall Action = "install"
	ActionUpdate  Action = "update"
	ActionRepair  Action = "repair"
)

// Status is the lifecycle state of one operation.
type Status string

const (
	StatusQueued      Status = "queued"
	StatusRunning     Status = "running"
	StatusSucceeded   Status = "succeeded"
	StatusFailed      Status = "failed"
	StatusBlocked     Status = "blocked"
	StatusInterrupted Status = "interrupted"
)

// Phase is a real stage reported by an installer. A builtin connector never reports download/extract.
type Phase string

const (
	PhasePreflight    Phase = "preflight"
	PhaseResolve      Phase = "resolve"
	PhaseSource       Phase = "source"
	PhaseDownload     Phase = "download"
	PhaseChecksum     Phase = "checksum"
	PhaseExtract      Phase = "extract"
	PhaseDependencies Phase = "dependency_install"
	PhaseHealth       Phase = "health_check"
	PhaseActivate     Phase = "activation"
	PhasePersist      Phase = "persist"
	PhaseRollback     Phase = "rollback"
	PhaseComplete     Phase = "complete"
)

// Stable structured error codes.
const (
	CodeUnsupportedPlatform     = "unsupported_platform"
	CodeMissingPrerequisite     = "missing_prerequisite"
	CodeTrustPinMissing         = "trust_pin_missing"
	CodeInvalidChecksumManifest = "invalid_checksum_manifest"
	CodeChecksumMismatch        = "checksum_mismatch"
	CodeDownloadFailed          = "download_failed"
	CodeEgressDenied            = "egress_denied"
	CodeExtractionFailed        = "extraction_failed"
	CodeExtractionUnsafe        = "extraction_unsafe"
	CodeDependencyInstallFailed = "dependency_install_failed"
	CodeHealthCheckFailed       = "health_check_failed"
	CodeStateReadFailed         = "state_read_failed"
	CodeStateWriteFailed        = "state_write_failed"
	CodeSandboxUnavailable      = "sandbox_unavailable"
	CodeInterrupted             = "interrupted"
	CodeInsufficientStorage     = "insufficient_storage"
	CodeNotInstalled            = "not_installed"
	CodeCorruptState            = "corrupt_state"
	CodeInvalidRequest          = "invalid_request"
	CodeUnknownTarget           = "unknown_target"
	CodeUnsupportedAction       = "unsupported_action"
	CodeOperationConflict       = "operation_conflict"
	CodeOperationNotFound       = "operation_not_found"
	CodeNotRetryable            = "not_retryable"
	CodeBusy                    = "busy"
	CodeFailed                  = "failed"
	CodeRollbackFailed          = "rollback_failed"
	CodeMutuallyExclusive       = "unsupported_action"
)

// Error is the typed, safe error carried across sandbox, HTTP and client boundaries.
type Error struct {
	Code        string `json:"code"`
	Phase       Phase  `json:"phase,omitempty"`
	Message     string `json:"message"`
	Remediation string `json:"remediation,omitempty"`
	Retryable   bool   `json:"retryable"`
	Target      string `json:"target,omitempty"`
	Cause       error  `json:"-"`
}

func (e *Error) Error() string {
	if e == nil {
		return ""
	}
	if strings.TrimSpace(e.Message) != "" {
		return e.Message
	}
	return strings.ReplaceAll(e.Code, "_", " ")
}

func (e *Error) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Cause
}

// New builds a typed dependency error with a safe message and remediation.
func New(code string, phase Phase, message, remediation string, retryable bool, cause error) *Error {
	return &Error{
		Code:        code,
		Phase:       phase,
		Message:     SanitizeText(message),
		Remediation: SanitizeText(remediation),
		Retryable:   retryable,
		Cause:       cause,
	}
}

// AsError extracts a typed dependency error from an error chain, preserving unknown errors.
func AsError(err error) *Error {
	if err == nil {
		return nil
	}
	var de *Error
	if errors.As(err, &de) {
		return de
	}
	return nil
}

// HTTPStatusForCode maps stable dependency codes to sensible HTTP statuses.
func HTTPStatusForCode(code string) int {
	switch code {
	case CodeInvalidRequest, CodeUnsupportedAction:
		return 400
	case CodeUnsupportedPlatform, CodeMissingPrerequisite, CodeTrustPinMissing, CodeInvalidChecksumManifest, CodeNotInstalled, CodeCorruptState:
		return 422
	case CodeOperationConflict, CodeNotRetryable:
		return 409
	case CodeOperationNotFound, CodeUnknownTarget:
		return 404
	case CodeBusy:
		return 429
	case CodeSandboxUnavailable:
		return 503
	case CodeEgressDenied:
		return 502
	default:
		return 502
	}
}

// BlockedCode reports whether a failure is a deterministic platform/catalog block rather than a transient failure.
func BlockedCode(code string) bool {
	switch code {
	case CodeUnsupportedPlatform, CodeMissingPrerequisite, CodeTrustPinMissing, CodeInvalidChecksumManifest:
		return true
	}
	return false
}

// Request is the typed operation input accepted by the API, CLI and MCP callers.
type Request struct {
	Kind     Kind     `json:"kind"`
	TargetID string   `json:"targetId"`
	Action   Action   `json:"action"`
	Profiles []string `json:"profiles,omitempty"`
}

// Event is one bounded, sanitized operation log line.
type Event struct {
	Sequence  int64     `json:"sequence"`
	Timestamp time.Time `json:"timestamp"`
	Phase     Phase     `json:"phase,omitempty"`
	Level     string    `json:"level"`
	Message   string    `json:"message"`
}

// ErrorInfo is the persisted safe error view of an operation.
type ErrorInfo struct {
	Code        string `json:"code"`
	Phase       Phase  `json:"phase,omitempty"`
	Message     string `json:"message"`
	Remediation string `json:"remediation,omitempty"`
	Retryable   bool   `json:"retryable"`
}

// Operation is the server-owned install/update/repair lifecycle record.
type Operation struct {
	ID                  string     `json:"id"`
	Kind                Kind       `json:"kind"`
	TargetID            string     `json:"targetId"`
	Action              Action     `json:"action"`
	RequestedVersion    string     `json:"requestedVersion,omitempty"`
	RequestedProfiles   []string   `json:"requestedProfiles,omitempty"`
	ResolvedVersion     string     `json:"resolvedVersion,omitempty"`
	ResolvedProfiles    []string   `json:"resolvedProfiles,omitempty"`
	OS                  string     `json:"os"`
	Arch                string     `json:"arch"`
	Status              Status     `json:"status"`
	Phase               Phase      `json:"phase,omitempty"`
	CreatedAt           time.Time  `json:"createdAt"`
	StartedAt           *time.Time `json:"startedAt,omitempty"`
	UpdatedAt           time.Time  `json:"updatedAt"`
	FinishedAt          *time.Time `json:"finishedAt,omitempty"`
	BytesDone           int64      `json:"bytesDone,omitempty"`
	BytesTotal          int64      `json:"bytesTotal,omitempty"`
	Error               *ErrorInfo `json:"error,omitempty"`
	Retryable           bool       `json:"retryable"`
	LatestSequence      int64      `json:"latestSequence"`
	ActorID             string     `json:"actorId,omitempty"`
	PreviousOperationID string     `json:"previousOperationId,omitempty"`
	Events              []Event    `json:"events,omitempty"`
	LogsTruncated       bool       `json:"logsTruncated,omitempty"`
}

// Summary returns the operation without its event log.
func (o Operation) Summary() Operation {
	o.Events = nil
	return o
}

// MarshalJSON avoids leaking a cause chain in persisted or HTTP payloads.
func (e *Error) MarshalJSON() ([]byte, error) {
	type alias Error
	return json.Marshal((*alias)(e))
}

// Result is returned by a successful operation runner.
type Result struct {
	Version  string
	Profiles []string
}

// Reporter receives real phase, log and byte-progress updates from installers.
type Reporter interface {
	Phase(phase Phase)
	Event(level, message string)
	Progress(done, total int64)
}

type actorKey struct{}

// WithActor binds the authenticated workspace actor to a request context.
func WithActor(ctx context.Context, actorID string) context.Context {
	if strings.TrimSpace(actorID) == "" {
		return ctx
	}
	return context.WithValue(ctx, actorKey{}, strings.TrimSpace(actorID))
}

// ActorFromContext returns the authenticated actor bound to the context, if any.
func ActorFromContext(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	actor, _ := ctx.Value(actorKey{}).(string)
	return actor
}

type reporterKey struct{}

// WithReporter attaches a reporter to a context.
func WithReporter(ctx context.Context, rep Reporter) context.Context {
	if rep == nil {
		return ctx
	}
	return context.WithValue(ctx, reporterKey{}, rep)
}

// ReporterFromContext returns the attached reporter, if any.
func ReporterFromContext(ctx context.Context) Reporter {
	if ctx == nil {
		return nil
	}
	rep, _ := ctx.Value(reporterKey{}).(Reporter)
	return rep
}

// ReportPhase records a real installer phase.
func ReportPhase(ctx context.Context, phase Phase) {
	if rep := ReporterFromContext(ctx); rep != nil {
		rep.Phase(phase)
	}
}

// ReportEvent records a sanitized log line.
func ReportEvent(ctx context.Context, level, message string) {
	if rep := ReporterFromContext(ctx); rep != nil {
		rep.Event(level, message)
	}
}

// ReportProgress records measured byte completion when the total is known.
func ReportProgress(ctx context.Context, done, total int64) {
	if rep := ReporterFromContext(ctx); rep != nil {
		rep.Progress(done, total)
	}
}

// ValidateRequest performs structural validation before catalog resolution.
func ValidateRequest(req Request) *Error {
	if req.Kind != KindConnector && req.Kind != KindToolchain {
		return New(CodeInvalidRequest, PhasePreflight, "Dependency kind must be connector or toolchain.", "Choose a database connector or a language toolchain from Workspace Settings.", false, nil)
	}
	if strings.TrimSpace(req.TargetID) == "" || len(req.TargetID) > 64 {
		return New(CodeInvalidRequest, PhasePreflight, "A catalog item id is required.", "Pick a catalog item from Workspace Settings.", false, nil)
	}
	switch req.Action {
	case ActionInstall, ActionUpdate, ActionRepair:
	default:
		return New(CodeInvalidRequest, PhasePreflight, "Unsupported dependency action.", "Use install, update or repair.", false, nil)
	}
	if len(req.Profiles) > 8 {
		return New(CodeInvalidRequest, PhasePreflight, "Too many dependency profiles requested.", "Select only the reviewed Node.js dependency profiles.", false, nil)
	}
	return nil
}

// FormatEvent renders one event for copy-to-clipboard output.
func FormatEvent(ev Event) string {
	return fmt.Sprintf("%s [%s] %s", ev.Timestamp.UTC().Format(time.RFC3339), ev.Level, ev.Message)
}
