package execbroker

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// lspTrustIdentity fingerprints the persisted managed/host trust metadata that
// controls an LSP session (its server stack and prerequisite SDK plus explicit
// override/pin configuration). It is cheap metadata-only work: no executable
// probes, binary hashing, or large file reads. Session reuse compares this value
// so activation, repair, removal, or identity changes invalidate old servers.
func lspTrustIdentity(spec lspServerSpec) string {
	h := sha256.New()
	write := func(s string) {
		_, _ = h.Write([]byte(s))
		_, _ = h.Write([]byte{0})
	}
	stacks := []string{}
	switch spec.language {
	case "go":
		stacks = []string{"go-lsp", "go-sdk"}
	case "rust":
		stacks = []string{"rust-lsp", "rust-sdk"}
	case "typescript":
		stacks = []string{"ts-lsp", "nodejs"}
	}
	snap := loadManagedSnapshot()
	for _, stack := range stacks {
		write("stack=" + stack)
		st, ok := snap.states[stack]
		if !ok {
			write("absent")
			continue
		}
		raw, err := json.Marshal(st)
		if err != nil {
			write("marshal-error")
			continue
		}
		_, _ = h.Write(raw)
		_, _ = h.Write([]byte{0})
		if st.SDKStack == "host-go" || st.SDKStack == "host-rust" {
			for _, hostPath := range []string{st.SDKHostPath, st.SDKHostRoot, st.SDKHostCargo} {
				if hostPath == "" {
					continue
				}
				write("host-path=" + hostPath)
				if info, statErr := os.Stat(hostPath); statErr == nil {
					write(fmt.Sprintf("stat=%d:%d:%v", info.Size(), info.ModTime().UnixNano(), info.IsDir()))
				} else {
					write("stat-missing")
				}
			}
		}
	}
	for _, key := range []string{
		"MAWAM_GO_BIN",
		"MAWAM_GO_HOST_OVERRIDE",
		"MAWAM_RUST_HOST_OVERRIDE",
		"MAWAM_TRUSTED_TOOLCHAINS_JSON",
		"MAWAM_REQUIRE_TRUSTED_TOOLCHAINS",
		"SANDBOX_TOOLCHAINS_DIR",
		"SANDBOX_STATE_DIR",
		"XDG_STATE_HOME",
	} {
		write(key + "=" + os.Getenv(key))
	}
	pinFile := strings.TrimSpace(os.Getenv("MAWAM_TRUSTED_TOOLCHAINS_FILE"))
	write("pin-file=" + pinFile)
	if pinFile != "" {
		if raw, err := os.ReadFile(pinFile); err == nil {
			_, _ = h.Write(raw)
			_, _ = h.Write([]byte{0})
		} else {
			write("pin-file-unreadable")
		}
	}
	return hex.EncodeToString(h.Sum(nil))
}
