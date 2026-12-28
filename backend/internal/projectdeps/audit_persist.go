package projectdeps

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

func (s *Service) auditDir(projectID string) string {
	dataDir := s.projectDataDir(projectID)
	if dataDir == "" {
		return ""
	}
	return filepath.Join(dataDir, "audits")
}

func (s *Service) saveAuditRecord(rec AuditRecord) error {
	dir := s.auditDir(rec.ProjectID)
	if dir == "" {
		return nil
	}
	raw, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return err
	}
	if err := writeDurableFile(filepath.Join(dir, rec.ID+".json"), append(raw, '\n'), 0o600); err != nil {
		return err
	}
	s.enforceAuditRetention(dir)
	return nil
}

func (s *Service) enforceAuditRetention(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) <= auditPersistLimit {
		return
	}
	type fileInfo struct {
		name string
		mod  time.Time
	}
	files := make([]fileInfo, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		if info, err := e.Info(); err == nil {
			files = append(files, fileInfo{name: e.Name(), mod: info.ModTime()})
		}
	}
	sort.Slice(files, func(i, j int) bool { return files[i].mod.After(files[j].mod) })
	for i := auditPersistLimit; i < len(files); i++ {
		_ = os.Remove(filepath.Join(dir, files[i].name))
	}
}

func (s *Service) loadAuditRecord(projectID, id string) (AuditRecord, bool) {
	dir := s.auditDir(projectID)
	if dir == "" || strings.ContainsAny(id, `/\`) {
		return AuditRecord{}, false
	}
	raw, err := os.ReadFile(filepath.Join(dir, id+".json"))
	if err != nil || len(raw) > 8<<20 {
		return AuditRecord{}, false
	}
	var rec AuditRecord
	if err := json.Unmarshal(raw, &rec); err != nil || rec.ID != id || rec.ProjectID != projectID {
		return AuditRecord{}, false
	}
	return rec, true
}

func (s *Service) loadAllAudits(projectID string) []AuditRecord {
	dir := s.auditDir(projectID)
	if dir == "" {
		return nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	out := make([]AuditRecord, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		id := strings.TrimSuffix(e.Name(), ".json")
		if rec, ok := s.loadAuditRecord(projectID, id); ok {
			out = append(out, rec)
		}
	}
	return out
}

// AttachAudit attaches the latest audit summary for the graph's exact all-roots scope when available.
func (s *Service) AttachAudit(g *Graph) {
	s.AttachAuditForRoot(g, "")
}

// AttachAuditForRoot attaches the latest audit summary only when its persisted scope metadata
// exactly matches the graph snapshot and the requested rootID (empty selects all roots).
func (s *Service) AttachAuditForRoot(g *Graph, rootID string) {
	if g == nil {
		return
	}
	rootID = strings.TrimSpace(rootID)
	g.Audit = nil
	scopeDigest := auditScopeDigestForRoot(*g, rootID)
	rec := s.LatestAuditForScope(g.ProjectID, g.Revision, g.TreeDigest, g.SnapshotID, rootID, scopeDigest)
	if rec == nil {
		return
	}
	sum := rec.AuditSummary
	g.Audit = &sum
}
