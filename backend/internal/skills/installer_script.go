package skills

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
)

//go:embed agent_installer.mjs
var agentInstallerScript []byte

// AgentInstallerScript returns the canonical cross-platform safe installer script
// and its SHA-256 hex digest. The script verifies bundle digests and archive
// entries and never overwrites user-owned files.
func AgentInstallerScript() ([]byte, string) {
	sum := sha256.Sum256(agentInstallerScript)
	out := make([]byte, len(agentInstallerScript))
	copy(out, agentInstallerScript)
	return out, hex.EncodeToString(sum[:])
}
