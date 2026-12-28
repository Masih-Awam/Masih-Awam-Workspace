package sandboxd

import (
	"context"
	"errors"
	"fmt"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/dependency"
)

var (
	// ErrTrustPinMissing indicates no reviewed trust pin exists for the target platform/asset.
	ErrTrustPinMissing = errors.New("reviewed trust pin is missing")
	// ErrInvalidChecksumManifest indicates a malformed reviewed checksum manifest/pin.
	ErrInvalidChecksumManifest = errors.New("invalid checksum manifest")
	// ErrMissingPrerequisite indicates a required host compiler/tool/sysroot is unavailable.
	ErrMissingPrerequisite = errors.New("missing prerequisite")
	// ErrToolchainStateRead indicates persisted toolchain state could not be read.
	ErrToolchainStateRead = errors.New("toolchain state could not be read")
	// ErrToolchainStateWrite indicates persisted toolchain state could not be written.
	ErrToolchainStateWrite = errors.New("toolchain state could not be written")
	// ErrToolchainExtract indicates archive extraction failed safely.
	ErrToolchainExtract = errors.New("toolchain extraction failed")
)

func structuredError(phase dependency.Phase, target string, err error) *dependency.Error {
	if err == nil {
		return nil
	}
	if de := dependency.AsError(err); de != nil {
		copyDe := *de
		if copyDe.Phase == "" {
			copyDe.Phase = phase
		}
		if copyDe.Target == "" {
			copyDe.Target = target
		}
		return &copyDe
	}
	code, message, remediation, retryable := classifyDependencyCause(err)
	de := dependency.New(code, phase, message, remediation, retryable, err)
	de.Target = target
	return de
}

func classifyDependencyCause(err error) (code, message, remediation string, retryable bool) {
	switch {
	case errors.Is(err, ErrToolchainUnsupportedPlatform):
		return dependency.CodeUnsupportedPlatform, "This dependency is not supported on the current backend platform.", "Use a supported Linux or Intel macOS AMD64 host, or a configured remote sandbox.", false
	case errors.Is(err, ErrMissingPrerequisite):
		return dependency.CodeMissingPrerequisite, sanitizeErr(err), "Install the required prerequisite documented in Workspace Settings, then retry.", false
	case errors.Is(err, ErrTrustPinMissing):
		return dependency.CodeTrustPinMissing, sanitizeErr(err), "Update the Workspace to a reviewed manifest that pins this artifact.", false
	case errors.Is(err, ErrInvalidChecksumManifest), errors.Is(err, ErrToolchainLockfileMismatch):
		return dependency.CodeInvalidChecksumManifest, sanitizeErr(err), "Reinstall or update the Workspace from a reviewed release.", false
	case errors.Is(err, ErrToolchainChecksum):
		return dependency.CodeChecksumMismatch, sanitizeErr(err), "Retry the operation. If it fails again, verify the upstream artifact and Workspace manifest.", true
	case errors.Is(err, ErrToolchainEgress):
		return dependency.CodeEgressDenied, sanitizeErr(err), "Check sandbox HTTPS egress, DNS and proxy settings, then retry.", true
	case errors.Is(err, ErrToolchainExtractUnsafe):
		return dependency.CodeExtractionUnsafe, sanitizeErr(err), "The downloaded archive was rejected by the extraction safety policy.", false
	case errors.Is(err, ErrToolchainExtract):
		return dependency.CodeExtractionFailed, sanitizeErr(err), "Retry the operation; if it persists, clear staging and reinstall.", true
	case errors.Is(err, ErrToolchainDownloadTooLarge):
		return dependency.CodeDownloadFailed, sanitizeErr(err), "The artifact exceeded the reviewed size bound.", false
	case errors.Is(err, ErrToolchainDownload):
		return dependency.CodeDownloadFailed, sanitizeErr(err), "Check network access to the approved source and retry.", true
	case errors.Is(err, ErrToolchainVerify):
		return dependency.CodeHealthCheckFailed, sanitizeErr(err), "Review the operation log and Repair the toolchain.", true
	case errors.Is(err, ErrInsufficientDiskSpace):
		return dependency.CodeInsufficientStorage, sanitizeErr(err), "Free disk space in the Workspace state directory, then retry.", true
	case errors.Is(err, ErrToolchainIsolationRequired):
		return dependency.CodeSandboxUnavailable, sanitizeErr(err), "Enable a strict OS sandbox driver (bwrap/Landlock on Linux or sandbox-exec on macOS), then retry.", false
	case errors.Is(err, ErrToolchainStateRead), errors.Is(err, ErrToolchainStateWrite):
		return dependency.CodeStateWriteFailed, sanitizeErr(err), "Fix permissions and free space in the Workspace state directory, then retry.", true
	case errors.Is(err, context.DeadlineExceeded):
		return dependency.CodeDownloadFailed, "The dependency operation timed out.", "Retry the operation.", true
	default:
		return dependency.CodeFailed, sanitizeErr(err), "Review the operation log and retry.", true
	}
}

func sanitizeErr(err error) string {
	if err == nil {
		return ""
	}
	return dependency.SanitizeText(err.Error())
}

func depErr(code string, phase dependency.Phase, message, remediation string, retryable bool, cause error) error {
	return dependency.New(code, phase, message, remediation, retryable, cause)
}

func wrapSentinel(sentinel error, de *dependency.Error) error {
	if sentinel == nil {
		return de
	}
	return fmt.Errorf("%w: %w", sentinel, de)
}

// mapLocalErrorClassified preserves existing sentinel compatibility while carrying typed details.
func mapLocalErrorClassified(err error) error {
	if err == nil {
		return nil
	}
	if dependency.AsError(err) != nil {
		return err
	}
	mapped := mapLocalError(err)
	if mapped == nil {
		return nil
	}
	de := structuredError(dependency.PhasePreflight, "", err)
	if mapped == err {
		if de.Code == dependency.CodeFailed {
			return mapped
		}
		return fmt.Errorf("%w: %w", mapped, de)
	}
	return fmt.Errorf("%w: %w", mapped, de)
}

func httpStatusForDependency(de *dependency.Error) int {
	if de == nil {
		return 502
	}
	return dependency.HTTPStatusForCode(de.Code)
}
