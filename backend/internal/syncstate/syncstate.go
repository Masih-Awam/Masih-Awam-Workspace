// Package syncstate computes lightweight durable fingerprints for independently
// stored project resources without walking canonical source trees or reading
// artifact/report payloads.
package syncstate

import (
	"crypto/sha256"
	"encoding/hex"
	"hash"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const (
	ResourceDependencies = "dependencies"
	ResourceReports      = "reports"
	ResourceHandoff      = "handoff"
	ResourceArtifacts    = "artifacts"
)

// Resources lists the independently stored resources observed for a project.
var Resources = []string{
	ResourceDependencies,
	ResourceReports,
	ResourceHandoff,
	ResourceArtifacts,
}

// Snapshot returns deterministic fingerprints for every known independent
// resource of projectID. An absent/empty resource has an empty fingerprint.
func Snapshot(projectsDir, projectID string) map[string]string {
	out := make(map[string]string, len(Resources))
	for _, resource := range Resources {
		out[resource] = Fingerprint(projectsDir, projectID, resource)
	}
	return out
}

// Fingerprint returns a lightweight fingerprint for one independent resource.
// It uses only bounded directory/file metadata relevant to that resource.
func Fingerprint(projectsDir, projectID, resource string) string {
	projectsDir = strings.TrimSpace(projectsDir)
	if projectsDir == "" || !validProjectID(projectID) {
		return ""
	}
	h := sha256.New()
	any := false
	projectDir := filepath.Join(projectsDir, projectID)
	switch resource {
	case ResourceDependencies:
		any = hashJSONDir(h, "evidence", filepath.Join(projectDir, "dependency-data", "evidence")) || any
		any = hashJSONDir(h, "audits", filepath.Join(projectDir, "dependency-data", "audits")) || any
	case ResourceReports:
		any = hashJSONDir(h, "highcode-reports", filepath.Join(projectDir, "source", ".reports")) || any
		any = hashJSONDir(h, "lowcode-reports", filepath.Join(projectDir, ".reports")) || any
	case ResourceHandoff:
		any = hashFile(h, "handoff", filepath.Join(projectDir, "source", ".handoff.json")) || any
	case ResourceArtifacts:
		any = hashFile(h, "artifacts-registry", filepath.Join(projectsDir, ".execbroker", "artifacts", projectID, "registry.json")) || any
	}
	if !any {
		return ""
	}
	return hex.EncodeToString(h.Sum(nil))
}

func validProjectID(projectID string) bool {
	if projectID == "" || projectID == "." || projectID == ".." {
		return false
	}
	return !strings.ContainsAny(projectID, `/\`) && filepath.Base(projectID) == projectID
}

func hashJSONDir(h hash.Hash, label, dir string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	added := false
	for _, entry := range entries {
		if entry.IsDir() || strings.HasPrefix(entry.Name(), ".") || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		info, infoErr := entry.Info()
		if infoErr != nil || !info.Mode().IsRegular() {
			continue
		}
		if !added {
			_, _ = h.Write([]byte("dir:" + label + "\x00"))
			added = true
		}
		_, _ = h.Write([]byte("file:" + entry.Name() + "\x00"))
		writeMeta(h, info)
	}
	return added
}

func hashFile(h hash.Hash, label, path string) bool {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	_, _ = h.Write([]byte("file:" + label + "\x00"))
	writeMeta(h, info)
	return true
}

func writeMeta(h hash.Hash, info os.FileInfo) {
	// Size + nanosecond mtime is lightweight and changes on atomic rename or rewrite.
	_, _ = h.Write([]byte(info.ModTime().UTC().Format("20060102T150405.000000000Z")))
	_, _ = h.Write([]byte("\x00"))
	var size [24]byte
	n := len(size)
	v := info.Size()
	if v == 0 {
		n--
		size[n] = '0'
	}
	for v > 0 {
		n--
		size[n] = byte('0' + v%10)
		v /= 10
	}
	_, _ = h.Write([]byte("\x00"))
	_, _ = h.Write(size[n:])
	_, _ = h.Write([]byte("\x00"))
}
