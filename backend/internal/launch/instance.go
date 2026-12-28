package launch

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/buildinfo"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/config"
)

const (
	// IdentityTokenHeader authenticates the local challenge/response call used
	// to prove a listener is the runtime recorded in the instance metadata.
	IdentityTokenHeader = "X-Mawam-Runtime-Token"
	// IdentityPath is served on the loopback listener with the token header.
	IdentityPath = "/api/v1/runtime/identity"
)

// Instance is the local ownership and identity metadata written by a running
// Workspace runtime with mode 0600 in the shared state directory.
type Instance struct {
	InstanceID string    `json:"instanceId"`
	Token      string    `json:"token"`
	PID        int       `json:"pid"`
	Owner      string    `json:"owner"`
	ProfileID  string    `json:"profileId"`
	Version    string    `json:"version"`
	Revision   string    `json:"revision"`
	Issuer     string    `json:"issuer"`
	BindHost   string    `json:"bindHost"`
	Port       string    `json:"port"`
	StartedAt  time.Time `json:"startedAt"`
}

// IdentityPayload is the response body of IdentityPath.
type IdentityPayload struct {
	InstanceID string    `json:"instanceId"`
	PID        int       `json:"pid"`
	Owner      string    `json:"owner"`
	ProfileID  string    `json:"profileId"`
	Version    string    `json:"version"`
	Revision   string    `json:"revision"`
	Issuer     string    `json:"issuer"`
	BindHost   string    `json:"bindHost"`
	Port       string    `json:"port"`
	StartedAt  time.Time `json:"startedAt"`
}

// Identity returns the public proof fields for inst.
func (inst Instance) Identity() IdentityPayload {
	return IdentityPayload{
		InstanceID: inst.InstanceID,
		PID:        inst.PID,
		Owner:      inst.Owner,
		ProfileID:  inst.ProfileID,
		Version:    inst.Version,
		Revision:   inst.Revision,
		Issuer:     inst.Issuer,
		BindHost:   inst.BindHost,
		Port:       inst.Port,
		StartedAt:  inst.StartedAt,
	}
}

// RandomHex returns nBytes of cryptographically random lowercase hex.
func RandomHex(nBytes int) (string, error) {
	buf := make([]byte, nBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

// NewInstance builds fresh ownership metadata for the current process.
func NewInstance(profileID, owner, issuer, bindHost, port string) (Instance, error) {
	id, err := RandomHex(16)
	if err != nil {
		return Instance{}, err
	}
	token, err := RandomHex(32)
	if err != nil {
		return Instance{}, err
	}
	if strings.TrimSpace(owner) == "" {
		owner = "cli"
	}
	return Instance{
		InstanceID: id,
		Token:      token,
		PID:        os.Getpid(),
		Owner:      owner,
		ProfileID:  profileID,
		Version:    buildinfo.DisplayVersion(),
		Revision:   buildinfo.Revision,
		Issuer:     strings.TrimRight(issuer, "/"),
		BindHost:   bindHost,
		Port:       port,
		StartedAt:  time.Now().UTC(),
	}, nil
}

// WriteInstance atomically stores inst at path with owner-only permissions.
func WriteInstance(path string, inst Instance) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(inst, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp-" + inst.InstanceID
	if err := os.WriteFile(tmp, append(raw, '\n'), 0o600); err != nil {
		return err
	}
	if err := os.Chmod(tmp, 0o600); err != nil && runtime.GOOS != "windows" {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// ReadInstance loads and validates local file ownership of the metadata.
func ReadInstance(path string) (Instance, error) {
	info, err := os.Stat(path)
	if err != nil {
		return Instance{}, err
	}
	if info.IsDir() {
		return Instance{}, fmt.Errorf("instance metadata path is a directory")
	}
	if runtime.GOOS != "windows" && info.Mode().Perm()&0o077 != 0 {
		return Instance{}, fmt.Errorf("instance metadata permissions are too open (%o)", info.Mode().Perm())
	}
	if uid, ok := fileUID(info); ok && uid != uint32(os.Getuid()) {
		return Instance{}, fmt.Errorf("instance metadata is owned by another user")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return Instance{}, err
	}
	var inst Instance
	if err := json.Unmarshal(raw, &inst); err != nil {
		return Instance{}, fmt.Errorf("instance metadata is invalid: %w", err)
	}
	if inst.InstanceID == "" || inst.Token == "" || inst.PID <= 0 || inst.ProfileID == "" || inst.Version == "" || inst.Port == "" {
		return Instance{}, fmt.Errorf("instance metadata is incomplete")
	}
	if len(inst.Token) < 32 {
		return Instance{}, fmt.Errorf("instance metadata token is incomplete")
	}
	return inst, nil
}

// RemoveInstanceIfOwned deletes path only if it still records instanceID.
func RemoveInstanceIfOwned(path, instanceID string) {
	if path == "" || instanceID == "" {
		return
	}
	cur, err := ReadInstance(path)
	if err != nil || cur.InstanceID != instanceID {
		return
	}
	_ = os.Remove(path)
}

// IdentityError classifies a failed local runtime verification.
type IdentityError struct {
	Kind   string // "invalid", "unverified", "incompatible", "unavailable"
	Detail string
	Err    error
}

func (e *IdentityError) Error() string {
	if e.Err != nil && e.Detail != "" {
		return e.Detail + ": " + e.Err.Error()
	}
	if e.Err != nil {
		return e.Err.Error()
	}
	return e.Detail
}

func (e *IdentityError) Unwrap() error { return e.Err }

// VerifyRuntime proves that the listener recorded in inst is alive, is owned
// by this user/profile, matches the compiled version/revision, and can present
// the 0600 metadata token on the token-authenticated identity endpoint.
func VerifyRuntime(inst Instance, requireCompatible bool) error {
	if !ProcessAlive(inst.PID) {
		return &IdentityError{Kind: "invalid", Detail: fmt.Sprintf("runtime pid %d is not running", inst.PID)}
	}
	host := config.ResolveHealthcheckHost(inst.BindHost)
	client := &http.Client{Timeout: 2 * time.Second}
	req, err := http.NewRequest(http.MethodGet, "http://"+net.JoinHostPort(host, inst.Port)+IdentityPath, nil)
	if err != nil {
		return &IdentityError{Kind: "unavailable", Detail: "cannot build runtime identity request", Err: err}
	}
	req.Header.Set(IdentityTokenHeader, inst.Token)
	resp, err := client.Do(req)
	if err != nil {
		return &IdentityError{Kind: "unavailable", Detail: "runtime identity endpoint is unreachable", Err: err}
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return &IdentityError{Kind: "unverified", Detail: fmt.Sprintf("runtime identity endpoint returned HTTP %d", resp.StatusCode)}
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil {
		return &IdentityError{Kind: "unavailable", Detail: "cannot read runtime identity response", Err: err}
	}
	var id IdentityPayload
	if err := json.Unmarshal(raw, &id); err != nil {
		return &IdentityError{Kind: "unverified", Detail: "runtime identity response is invalid", Err: err}
	}
	if subtle.ConstantTimeCompare([]byte(id.InstanceID), []byte(inst.InstanceID)) != 1 ||
		subtle.ConstantTimeCompare([]byte(id.ProfileID), []byte(inst.ProfileID)) != 1 ||
		id.PID != inst.PID || id.Port != inst.Port || id.Issuer != inst.Issuer {
		return &IdentityError{Kind: "unverified", Detail: "runtime identity does not match local ownership metadata"}
	}
	if requireCompatible {
		if id.Version != buildinfo.DisplayVersion() || id.Revision != buildinfo.Revision {
			return &IdentityError{
				Kind:   "incompatible",
				Detail: fmt.Sprintf("running Workspace %s (commit %s) is incompatible with this build %s (commit %s); run `mawam stop` and launch again", id.Version, id.Revision, buildinfo.DisplayVersion(), buildinfo.Revision),
			}
		}
	}
	return nil
}

// VerifyExisting reads the instance file and validates it against the profile.
func VerifyExisting(paths config.XDGPaths, profileID string, requireCompatible bool) (Instance, error) {
	inst, err := ReadInstance(paths.InstanceFile)
	if err != nil {
		return Instance{}, err
	}
	if inst.ProfileID != profileID {
		return inst, &IdentityError{Kind: "unverified", Detail: "runtime metadata belongs to a different Workspace profile"}
	}
	if err := VerifyRuntime(inst, requireCompatible); err != nil {
		return inst, err
	}
	return inst, nil
}

// ProbeListener reports whether something is accepting TCP connections on the
// local runtime address, used to distinguish stale metadata from a foreign
// process occupying the configured port.
func ProbeListener(bindHost, port string) bool {
	host := config.ResolveHealthcheckHost(bindHost)
	conn, err := net.DialTimeout("tcp", net.JoinHostPort(host, port), 350*time.Millisecond)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

// WaitForVerifiedRuntime waits until path records a verified compatible
// runtime with the expected owner/PID.
func WaitForVerifiedRuntime(ctx context.Context, paths config.XDGPaths, profileID, expectedOwner string, expectedPID int, timeout time.Duration) (Instance, error) {
	deadline := time.Now().Add(timeout)
	var lastErr error
	for {
		inst, err := VerifyExisting(paths, profileID, true)
		if err == nil {
			if expectedOwner == "" || inst.Owner == expectedOwner {
				if expectedPID == 0 || inst.PID == expectedPID {
					return inst, nil
				}
				err = &IdentityError{Kind: "unverified", Detail: "runtime pid does not match started process"}
			} else {
				err = &IdentityError{Kind: "unverified", Detail: "runtime owner does not match launcher"}
			}
		}
		lastErr = err
		if time.Now().After(deadline) {
			if lastErr == nil {
				lastErr = errors.New("timed out waiting for runtime")
			}
			return Instance{}, lastErr
		}
		select {
		case <-ctx.Done():
			return Instance{}, ctx.Err()
		case <-time.After(150 * time.Millisecond):
		}
	}
}
