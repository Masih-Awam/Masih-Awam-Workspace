package sandboxd

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type stackRevisionMeta struct {
	Version         string   `json:"version"`
	Profiles        []string `json:"profiles,omitempty"`
	Revision        string   `json:"revision"`
	Verified        bool     `json:"verified,omitempty"`
	ProbeVersion    string   `json:"probeVersion,omitempty"`
	HealthCheckedAt string   `json:"healthCheckedAt,omitempty"`
}

func writeRevisionMeta(dir, version string, profiles []string, revision string, verified bool, probeVersion, checkedAt string) error {
	if revision == "" {
		revision = "rev-" + randHex(6)
	}
	raw, err := json.MarshalIndent(stackRevisionMeta{
		Version: version, Profiles: profiles, Revision: revision,
		Verified: verified, ProbeVersion: probeVersion, HealthCheckedAt: checkedAt,
	}, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, ".revision.json"), raw, 0o644)
}

func readRevisionMeta(dir string) (stackRevisionMeta, bool) {
	var meta stackRevisionMeta
	raw, err := os.ReadFile(filepath.Join(dir, ".revision.json"))
	if err != nil || json.Unmarshal(raw, &meta) != nil || meta.Version == "" {
		return meta, false
	}
	return meta, true
}

// activateStackDir atomically swaps a staged directory into toolchains/<stack>, preserving the
// previous healthy directory in .backup-<stack>-<id> until the caller commits state metadata.
func (s *ToolchainStore) activateStackDir(stack, stagingDir, revision string) (func() error, func(), error) {
	toolchainsRoot := filepath.Join(s.dir, "toolchains")
	target := s.stackDir(stack)
	backup := filepath.Join(toolchainsRoot, ".backup-"+stack+"-"+randHex(6))
	hadExisting := false
	if _, err := os.Lstat(target); err == nil {
		if err := os.Rename(target, backup); err != nil {
			return nil, nil, fmt.Errorf("backup existing %s toolchain: %w", stack, err)
		}
		hadExisting = true
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, nil, err
	}
	if err := os.Rename(stagingDir, target); err != nil {
		if hadExisting {
			_ = os.Rename(backup, target)
		}
		return nil, nil, fmt.Errorf("activate %s toolchain: %w", stack, err)
	}
	undo := func() error {
		if err := os.RemoveAll(target); err != nil {
			return err
		}
		if hadExisting {
			return os.Rename(backup, target)
		}
		return nil
	}
	finalize := func() {
		if hadExisting {
			_ = os.RemoveAll(backup)
		}
	}
	return undo, finalize, nil
}

func (s *ToolchainStore) restoreNodeActiveLink(previousRevID string) error {
	activeLink := s.stackDir("nodejs")
	if previousRevID == "" {
		_ = os.Remove(activeLink)
		return nil
	}
	if !hasAllNodeCoreBinaries(filepath.Join(s.nodeRevisionsDir(), previousRevID)) {
		return fmt.Errorf("previous Node.js revision %s is no longer healthy", previousRevID)
	}
	tmp := filepath.Join(filepath.Dir(activeLink), ".tmp-link-nodejs-"+randHex(6))
	relTarget := filepath.Join("nodejs-revisions", previousRevID)
	if err := os.Symlink(relTarget, tmp); err != nil {
		return err
	}
	if err := os.Rename(tmp, activeLink); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// reconcileStackBackups restores the last committed healthy backup when a swap was interrupted
// before state commit, and removes backups only after verifying the active revision matches state.
func (s *ToolchainStore) reconcileStackBackups(m map[string]toolchainState) {
	toolchainsRoot := filepath.Join(s.dir, "toolchains")
	entries, err := os.ReadDir(toolchainsRoot)
	if err != nil {
		return
	}
	for _, e := range entries {
		name := e.Name()
		if !strings.HasPrefix(name, ".backup-") {
			continue
		}
		rest := strings.TrimPrefix(name, ".backup-")
		stack := rest
		if idx := strings.LastIndex(rest, "-"); idx > 0 {
			stack = rest[:idx]
		}
		if !isLSPStack(stack) && stack != "video" {
			continue
		}
		backupPath := filepath.Join(toolchainsRoot, name)
		target := s.stackDir(stack)
		stateRev := m[stack].Revision
		activeMeta, activeOK := readRevisionMeta(target)
		if stateRev != "" && activeOK && activeMeta.Revision == stateRev {
			// Committed swap: active matches state, backup is no longer needed.
			_ = os.RemoveAll(backupPath)
			continue
		}
		// State was not committed or active is incomplete: preserve/restore last healthy backup.
		_ = os.RemoveAll(target)
		if err := os.Rename(backupPath, target); err == nil {
			if meta, ok := readRevisionMeta(target); ok {
				st := m[stack]
				st.Installed = meta.Version
				st.ProbeVersion = meta.ProbeVersion
				st.Verified = meta.Verified
				st.HealthCheckedAt = meta.HealthCheckedAt
				st.Revision = meta.Revision
				st.Profiles = meta.Profiles
				m[stack] = st
			}
		}
	}
}

// nowRFC3339 is a small helper kept here so installers and tests share one UTC timestamp format.
func nowRFC3339() string { return time.Now().UTC().Format(time.RFC3339) }
