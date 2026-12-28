package launch

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/buildinfo"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/config"
)

const (
	// IdentityPath is served on the loopback listener for the challenge-response
	// proof used to authenticate a recorded runtime instance.
	IdentityPath = "/api/v1/runtime/identity"
	// RuntimeShutdownPath asks an authenticated runtime to shut down gracefully.
	RuntimeShutdownPath = "/api/v1/runtime/shutdown"
	// IdentityChallengeHeader carries a fresh client challenge. The metadata
	// token is never transmitted over HTTP.
	IdentityChallengeHeader = "X-Mawam-Runtime-Challenge"
	// ShutdownProofHeader carries the HMAC proof for the shutdown request.
	ShutdownProofHeader      = "X-Mawam-Runtime-Proof"
	runtimeChallengeLen      = 64
	maxInstanceMetadataBytes = 64 << 10
)

// Instance is the local ownership and identity metadata written by a running
// Workspace runtime with mode 0600 in the shared state directory.
type Instance struct {
	InstanceID string    `json:"instanceId"`
	Token      string    `json:"token"`
	PID        int       `json:"pid"`
	ProcessID  string    `json:"processId"`
	Owner      string    `json:"owner"`
	ProfileID  string    `json:"profileId"`
	Version    string    `json:"version"`
	Revision   string    `json:"revision"`
	Issuer     string    `json:"issuer"`
	BindHost   string    `json:"bindHost"`
	Port       string    `json:"port"`
	StartedAt  time.Time `json:"startedAt"`
}

// IdentityPayload is the response body of IdentityPath. Proof is an HMAC over
// the identity fields using the mode-0600 metadata secret and the caller's
// fresh challenge; the secret itself is never sent to the listener.
type IdentityPayload struct {
	InstanceID string    `json:"instanceId"`
	PID        int       `json:"pid"`
	ProcessID  string    `json:"processId"`
	Owner      string    `json:"owner"`
	ProfileID  string    `json:"profileId"`
	Version    string    `json:"version"`
	Revision   string    `json:"revision"`
	Issuer     string    `json:"issuer"`
	BindHost   string    `json:"bindHost"`
	Port       string    `json:"port"`
	StartedAt  time.Time `json:"startedAt"`
	Proof      string    `json:"proof,omitempty"`
}

// Identity returns the public proof fields for inst.
func (inst Instance) Identity() IdentityPayload {
	return IdentityPayload{
		InstanceID: inst.InstanceID,
		PID:        inst.PID,
		ProcessID:  inst.ProcessID,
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

// ValidRuntimeChallenge reports whether s is a well-formed high-entropy challenge.
func ValidRuntimeChallenge(s string) bool {
	if len(s) != runtimeChallengeLen {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}

func identityProofFields(id IdentityPayload) []string {
	return []string{
		id.InstanceID,
		strconv.Itoa(id.PID),
		id.ProcessID,
		id.Owner,
		id.ProfileID,
		id.Version,
		id.Revision,
		id.Issuer,
		id.BindHost,
		id.Port,
		id.StartedAt.UTC().Format(time.RFC3339Nano),
	}
}

func proofMAC(token, purpose, challenge string, fields []string) string {
	mac := hmac.New(sha256.New, []byte(token))
	_, _ = mac.Write([]byte(purpose))
	_, _ = mac.Write([]byte{'\n'})
	_, _ = mac.Write([]byte(challenge))
	for _, field := range fields {
		_, _ = mac.Write([]byte{'\n'})
		_, _ = mac.Write([]byte(field))
	}
	return hex.EncodeToString(mac.Sum(nil))
}

// RuntimeIdentityProof computes the server-side challenge-response proof.
func RuntimeIdentityProof(token, challenge string, id IdentityPayload) string {
	return proofMAC(token, "mawam-runtime-identity-v1", challenge, identityProofFields(id))
}

// RuntimeShutdownProof computes the client proof for an authenticated graceful stop.
func RuntimeShutdownProof(token, challenge, instanceID string) string {
	return proofMAC(token, "mawam-runtime-shutdown-v1", challenge, []string{instanceID})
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
	processID, err := ProcessIdentity(os.Getpid())
	if err != nil || processID == "" {
		if err == nil {
			err = errors.New("process identity unavailable")
		}
		return Instance{}, fmt.Errorf("resolve current process identity: %w", err)
	}
	if strings.TrimSpace(owner) == "" {
		owner = "cli"
	}
	return Instance{
		InstanceID: id,
		Token:      token,
		PID:        os.Getpid(),
		ProcessID:  processID,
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
	if err := secureInstanceFile(tmp); err != nil {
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
	raw, err := readSecureInstanceFile(path)
	if err != nil {
		return Instance{}, err
	}
	var inst Instance
	if err := json.Unmarshal(raw, &inst); err != nil {
		return Instance{}, fmt.Errorf("instance metadata is invalid: %w", err)
	}
	if inst.InstanceID == "" || inst.Token == "" || inst.PID <= 0 || inst.ProcessID == "" || inst.ProfileID == "" || inst.Version == "" || inst.Port == "" || inst.BindHost == "" {
		return Instance{}, fmt.Errorf("instance metadata is incomplete")
	}
	if len(inst.Token) < 32 {
		return Instance{}, fmt.Errorf("instance metadata token is incomplete")
	}
	if inst.StartedAt.IsZero() {
		return Instance{}, fmt.Errorf("instance metadata start time is missing")
	}
	if _, err := url.ParseRequestURI(inst.Issuer); err != nil {
		return Instance{}, fmt.Errorf("instance metadata issuer is invalid: %w", err)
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

// VerifyOptions controls local runtime authentication checks.
type VerifyOptions struct {
	RequireCompatible bool
	RequireLoopback   bool
}

// IsLoopbackHost reports whether host is an explicit loopback bind hostname/IP.
func IsLoopbackHost(host string) bool {
	switch strings.ToLower(strings.TrimSpace(host)) {
	case "localhost", "127.0.0.1", "::1":
		return true
	default:
		return false
	}
}

// ValidateLoopbackInstance requires a loopback-bound listener whose issuer
// origin uses the same port. The desktop shell must never attach to a LAN/wildcard listener.
func ValidateLoopbackInstance(inst Instance) error {
	if !IsLoopbackHost(inst.BindHost) {
		return &IdentityError{Kind: "invalid", Detail: fmt.Sprintf("runtime bind host %q is not a loopback-only address", inst.BindHost)}
	}
	if !IsLoopbackURL(inst.Issuer) {
		return &IdentityError{Kind: "invalid", Detail: fmt.Sprintf("runtime issuer %q is not a loopback origin", inst.Issuer)}
	}
	u, err := url.Parse(inst.Issuer)
	if err != nil || u.Host == "" {
		return &IdentityError{Kind: "invalid", Detail: "runtime issuer is invalid"}
	}
	port := u.Port()
	if port == "" {
		if strings.EqualFold(u.Scheme, "https") {
			port = "443"
		} else {
			port = "80"
		}
	}
	if port != inst.Port {
		return &IdentityError{Kind: "invalid", Detail: fmt.Sprintf("runtime issuer port %s does not match listener port %s", port, inst.Port)}
	}
	return nil
}

// ValidateDesktopConfig rejects desktop configurations that would listen or
// advertise anything other than the matching loopback origin.
func ValidateDesktopConfig(cfg *config.Config) error {
	if cfg == nil {
		return errors.New("desktop configuration is missing")
	}
	if !IsLoopbackHost(cfg.BindHost) {
		return fmt.Errorf("the desktop app requires a loopback-only bind address (127.0.0.1, ::1, or localhost); configured bind host is %q", cfg.BindHost)
	}
	if !IsLoopbackURL(cfg.Issuer) {
		return fmt.Errorf("the desktop app requires a loopback Workspace origin (http://localhost:<port>); configured issuer is %q", cfg.Issuer)
	}
	u, err := url.Parse(cfg.Issuer)
	if err != nil {
		return fmt.Errorf("invalid desktop issuer: %w", err)
	}
	port := u.Port()
	if port == "" {
		if strings.EqualFold(u.Scheme, "https") {
			port = "443"
		} else {
			port = "80"
		}
	}
	if port != cfg.Port {
		return fmt.Errorf("desktop issuer port %s must match the configured listener port %s", port, cfg.Port)
	}
	return nil
}

func verifiedDialAddress(inst Instance, requireLoopback bool) (string, error) {
	host := strings.TrimSpace(inst.BindHost)
	if requireLoopback {
		if !IsLoopbackHost(host) {
			return "", &IdentityError{Kind: "invalid", Detail: fmt.Sprintf("runtime bind host %q is not a loopback-only address", host)}
		}
	}
	port, err := strconv.Atoi(inst.Port)
	if err != nil || port <= 0 || port > 65535 {
		return "", &IdentityError{Kind: "invalid", Detail: "runtime metadata port is invalid"}
	}
	if host == "localhost" || host == "" {
		host = "127.0.0.1"
	}
	if ip := net.ParseIP(host); ip == nil {
		return "", &IdentityError{Kind: "invalid", Detail: "runtime metadata bind host is not an IP literal"}
	} else if requireLoopback && !ip.IsLoopback() {
		host = config.ResolveHealthcheckHost(host)
		if mapped := net.ParseIP(host); mapped == nil || !mapped.IsLoopback() {
			return "", &IdentityError{Kind: "invalid", Detail: "runtime listener is not loopback"}
		}
	}
	return net.JoinHostPort(host, strconv.Itoa(port)), nil
}

func runtimeHTTPClient(address string) *http.Client {
	dialer := &net.Dialer{Timeout: 1500 * time.Millisecond}
	transport := &http.Transport{
		Proxy: nil, // never use environment HTTP proxies for local runtime checks
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			// Dial the already-validated literal address; never re-resolve DNS.
			if !strings.HasPrefix(network, "tcp") {
				network = "tcp"
			}
			return dialer.DialContext(ctx, network, address)
		},
		DisableKeepAlives:      true,
		ForceAttemptHTTP2:      false,
		MaxResponseHeaderBytes: 64 << 10,
	}
	return &http.Client{
		Timeout:   2 * time.Second,
		Transport: transport,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

func runtimeBaseURL(address string) string {
	return "http://" + address
}

// VerifyRuntime proves that the listener recorded in inst is alive, is
// owned by this user/profile, matches the compiled version/revision, and can
// answer a fresh HMAC challenge using the 0600 metadata secret. The secret is
// never transmitted to the candidate listener and redirects/proxies are disabled.
func VerifyRuntime(inst Instance, requireCompatible bool) error {
	return VerifyRuntimeWithOptions(inst, VerifyOptions{RequireCompatible: requireCompatible})
}

// VerifyRuntimeWithOptions is VerifyRuntime with explicit loopback enforcement.
func VerifyRuntimeWithOptions(inst Instance, opts VerifyOptions) error {
	if opts.RequireLoopback {
		if err := ValidateLoopbackInstance(inst); err != nil {
			return err
		}
	}
	if !ProcessAlive(inst.PID) {
		return &IdentityError{Kind: "invalid", Detail: fmt.Sprintf("runtime pid %d is not running", inst.PID)}
	}
	if inst.ProcessID == "" {
		return &IdentityError{Kind: "invalid", Detail: "runtime metadata is missing process identity"}
	}
	actualProcessID, identityErr := ProcessIdentity(inst.PID)
	if identityErr != nil || actualProcessID != inst.ProcessID {
		return &IdentityError{Kind: "invalid", Detail: fmt.Sprintf("runtime pid %d does not match the recorded process identity (possible PID reuse)", inst.PID), Err: identityErr}
	}
	address, err := verifiedDialAddress(inst, opts.RequireLoopback)
	if err != nil {
		return err
	}
	challenge, err := RandomHex(32)
	if err != nil {
		return &IdentityError{Kind: "unavailable", Detail: "cannot create runtime identity challenge", Err: err}
	}
	client := runtimeHTTPClient(address)
	req, err := http.NewRequest(http.MethodGet, runtimeBaseURL(address)+IdentityPath, nil)
	if err != nil {
		return &IdentityError{Kind: "unavailable", Detail: "cannot build runtime identity request", Err: err}
	}
	req.Header.Set(IdentityChallengeHeader, challenge)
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
	if !hmac.Equal([]byte(id.Proof), []byte(RuntimeIdentityProof(inst.Token, challenge, id))) {
		return &IdentityError{Kind: "unverified", Detail: "runtime identity challenge proof is invalid"}
	}
	if subtle.ConstantTimeCompare([]byte(id.InstanceID), []byte(inst.InstanceID)) != 1 ||
		subtle.ConstantTimeCompare([]byte(id.ProfileID), []byte(inst.ProfileID)) != 1 ||
		subtle.ConstantTimeCompare([]byte(id.ProcessID), []byte(inst.ProcessID)) != 1 ||
		subtle.ConstantTimeCompare([]byte(id.Owner), []byte(inst.Owner)) != 1 ||
		id.PID != inst.PID || id.Port != inst.Port || id.BindHost != inst.BindHost ||
		id.Issuer != inst.Issuer || !id.StartedAt.Equal(inst.StartedAt) {
		return &IdentityError{Kind: "unverified", Detail: "runtime identity does not match local ownership metadata"}
	}
	if opts.RequireCompatible {
		if id.Version != buildinfo.DisplayVersion() || id.Revision != buildinfo.Revision {
			return &IdentityError{
				Kind:   "incompatible",
				Detail: fmt.Sprintf("running Workspace %s (commit %s) is incompatible with this build %s (commit %s); run `mawam stop` and launch again", id.Version, id.Revision, buildinfo.DisplayVersion(), buildinfo.Revision),
			}
		}
	}
	return nil
}

// RequestAuthenticatedShutdown asks an already challenge-verified runtime to
// shut down gracefully through its loopback control endpoint.
func RequestAuthenticatedShutdown(inst Instance, requireLoopback bool) error {
	if err := VerifyRuntimeWithOptions(inst, VerifyOptions{RequireLoopback: requireLoopback}); err != nil {
		return err
	}
	address, err := verifiedDialAddress(inst, requireLoopback)
	if err != nil {
		return err
	}
	challenge, err := RandomHex(32)
	if err != nil {
		return err
	}
	req, err := http.NewRequest(http.MethodPost, runtimeBaseURL(address)+RuntimeShutdownPath, nil)
	if err != nil {
		return err
	}
	req.Header.Set(IdentityChallengeHeader, challenge)
	req.Header.Set(ShutdownProofHeader, RuntimeShutdownProof(inst.Token, challenge, inst.InstanceID))
	resp, err := runtimeHTTPClient(address).Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusAccepted {
		return fmt.Errorf("runtime shutdown endpoint returned HTTP %d", resp.StatusCode)
	}
	return nil
}

// VerifyExisting reads the instance file and validates it against the profile.
func VerifyExisting(paths config.XDGPaths, profileID string, requireCompatible bool) (Instance, error) {
	return VerifyExistingWithOptions(paths, profileID, VerifyOptions{RequireCompatible: requireCompatible})
}

// VerifyExistingWithOptions reads and verifies the instance file against the profile.
func VerifyExistingWithOptions(paths config.XDGPaths, profileID string, opts VerifyOptions) (Instance, error) {
	inst, err := ReadInstance(paths.InstanceFile)
	if err != nil {
		return Instance{}, err
	}
	if inst.ProfileID != profileID {
		return inst, &IdentityError{Kind: "unverified", Detail: "runtime metadata belongs to a different Workspace profile"}
	}
	if err := VerifyRuntimeWithOptions(inst, opts); err != nil {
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
func WaitForVerifiedRuntime(ctx context.Context, paths config.XDGPaths, profileID, expectedOwner string, expectedPID int, timeout time.Duration, requireLoopback bool) (Instance, error) {
	deadline := time.Now().Add(timeout)
	var lastErr error
	for {
		inst, err := VerifyExistingWithOptions(paths, profileID, VerifyOptions{RequireCompatible: true, RequireLoopback: requireLoopback})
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
