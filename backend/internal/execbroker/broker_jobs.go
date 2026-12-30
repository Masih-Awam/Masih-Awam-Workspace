package execbroker

import (
	"fmt"
	"strings"
)

// GetJob returns a job detail snapshot with output starting at offset.
func (b *Broker) GetJob(projectID, jobID string, offset int) (JobDetail, error) {
	b.mu.Lock()
	entry, ok := b.jobs[jobID]
	b.mu.Unlock()
	if !ok {
		return JobDetail{}, ErrJobNotFound
	}
	entry.mu.Lock()
	defer entry.mu.Unlock()
	if entry.record.ProjectID != projectID {
		return JobDetail{}, ErrJobNotFound
	}
	all := entry.output.String()
	if offset < 0 || offset > len(all) {
		offset = len(all)
	}
	return JobDetail{
		Job:        entry.record,
		Output:     all[offset:],
		NextOffset: len(all),
		Done:       entry.record.Status != "running",
	}, nil
}

// ListJobs returns recent jobs for a project, newest first.
func (b *Broker) ListJobs(projectID string, limit int) []JobRecord {
	if limit <= 0 || limit > maxJobsPerProject {
		limit = 20
	}
	b.mu.Lock()
	ids := append([]string(nil), b.byProj[projectID]...)
	entries := make([]*jobEntry, 0, len(ids))
	for i := len(ids) - 1; i >= 0 && len(entries) < limit; i-- {
		if e, ok := b.jobs[ids[i]]; ok {
			entries = append(entries, e)
		}
	}
	b.mu.Unlock()

	out := make([]JobRecord, 0, len(entries))
	for _, e := range entries {
		e.mu.Lock()
		out = append(out, e.record)
		e.mu.Unlock()
	}
	return out
}

// CancelJob cancels a running job in projectID if caller is owner or the job's actor+credential.
func (b *Broker) CancelJob(projectID, jobID, callerActorID, callerCredID string, isOwner bool) (JobRecord, error) {
	b.mu.Lock()
	entry, ok := b.jobs[jobID]
	b.mu.Unlock()
	if !ok {
		return JobRecord{}, ErrJobNotFound
	}
	entry.mu.Lock()
	if entry.record.ProjectID != projectID {
		entry.mu.Unlock()
		return JobRecord{}, ErrJobNotFound
	}
	if !isOwner && (entry.record.Actor != callerActorID || (entry.record.CredentialID != "" && entry.record.CredentialID != callerCredID)) {
		entry.mu.Unlock()
		return JobRecord{}, fmt.Errorf("%w: cannot cancel job owned by another actor/credential", ErrPolicyDenied)
	}
	cancel := entry.cancel
	rec := entry.record
	entry.mu.Unlock()
	if rec.Status == "running" && cancel != nil {
		cancel()
	}
	return rec, nil
}

// CancelByGrant cancels all active jobs launched under grantID.
func (b *Broker) CancelByGrant(grantID string) {
	if strings.TrimSpace(grantID) == "" {
		return
	}
	b.mu.Lock()
	var toCancel []*jobEntry
	for _, e := range b.jobs {
		e.mu.Lock()
		if e.record.GrantID == grantID && e.record.Status == "running" {
			toCancel = append(toCancel, e)
		}
		e.mu.Unlock()
	}
	b.mu.Unlock()
	for _, e := range toCancel {
		e.mu.Lock()
		if e.cancel != nil {
			e.cancel()
		}
		e.mu.Unlock()
	}
}

// SubscribeJobOutput registers a channel notified whenever new output or completion arrives.
func (b *Broker) SubscribeJobOutput(projectID, jobID string) (chan struct{}, func(), error) {
	b.mu.Lock()
	entry, ok := b.jobs[jobID]
	b.mu.Unlock()
	if !ok {
		return nil, nil, ErrJobNotFound
	}
	entry.mu.Lock()
	defer entry.mu.Unlock()
	if entry.record.ProjectID != projectID {
		return nil, nil, ErrJobNotFound
	}
	ch := make(chan struct{}, 8)
	entry.subscribers[ch] = struct{}{}
	unsub := func() {
		entry.mu.Lock()
		delete(entry.subscribers, ch)
		entry.mu.Unlock()
	}
	return ch, unsub, nil
}

// EvictProjectCache removes disposable per-project caches if no job or LSP holds a lease.
func (b *Broker) EvictProjectCache(projectID string) error {
	return b.caches.Evict(projectID)
}

// Shutdown cancels all running jobs and waits for process-tree and workspace cleanup.
func (b *Broker) Shutdown() {
	b.mu.Lock()
	for _, e := range b.jobs {
		e.mu.Lock()
		if e.record.Status == "running" && e.cancel != nil {
			e.cancel()
		}
		e.mu.Unlock()
	}
	b.mu.Unlock()
	b.wg.Wait()
}
