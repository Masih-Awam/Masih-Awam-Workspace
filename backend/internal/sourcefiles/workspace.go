package sourcefiles

import (
	"context"
	"fmt"
	"strings"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/workspace"
)

// WorkspaceDiscoverRequest configures revision-bound workspace and instruction discovery.
type WorkspaceDiscoverRequest struct {
	Revision  int64  `json:"revision,omitempty"`
	Target    string `json:"target,omitempty"`
	Component string `json:"component,omitempty"`
}

// WorkspaceSnapshot is the revision-bound discovery contract returned to HTTP/MCP/IDE clients.
type WorkspaceSnapshot struct {
	ProjectID    string                 `json:"projectId"`
	Revision     int64                  `json:"revision"`
	TreeDigest   string                 `json:"treeDigest"`
	Project      workspace.Project      `json:"project"`
	Instructions workspace.Instructions `json:"instructions"`
	Selected     *workspace.Component   `json:"selected,omitempty"`
}

// DiscoverWorkspace statically discovers components and repository instructions for
// an exact committed revision. Results are cached only by project/revision/digest/target.
func (s *Service) DiscoverWorkspace(ctx context.Context, projectID string, req WorkspaceDiscoverRequest) (WorkspaceSnapshot, error) {
	if err := ctx.Err(); err != nil {
		return WorkspaceSnapshot{}, err
	}
	rev := req.Revision
	if rev <= 0 {
		tree, err := s.Tree(ctx, projectID)
		if err != nil {
			return WorkspaceSnapshot{}, err
		}
		if tree.Revision <= 0 {
			return WorkspaceSnapshot{}, ErrNotFound
		}
		rev = tree.Revision
	}
	tree, err := s.TreeAtRevision(ctx, projectID, rev)
	if err != nil {
		return WorkspaceSnapshot{}, err
	}
	cacheKey := fmt.Sprintf("%s|%d|%s|%s", projectID, tree.Revision, tree.TreeDigest, req.Target)
	s.wsCacheMu.Lock()
	if cached, ok := s.wsCache[cacheKey]; ok {
		s.wsCacheMu.Unlock()
		if req.Component != "" {
			comp, rErr := cached.Project.ResolveComponent(req.Component)
			if rErr != nil {
				return WorkspaceSnapshot{}, rErr
			}
			cached.Selected = &comp
		}
		return cached, nil
	}
	s.wsCacheMu.Unlock()

	paths := make([]string, 0, len(tree.Files))
	for _, f := range tree.Files {
		paths = append(paths, f.Path)
	}
	read := func(rel string) ([]byte, bool) {
		fc, rErr := s.ReadFile(ctx, projectID, rel, tree.Revision)
		if rErr != nil || fc.Binary || fc.Truncated {
			return nil, false
		}
		return []byte(fc.Content), true
	}
	proj, err := workspace.Discover(workspace.FileSource{Paths: paths, Read: read}, tree.Revision, tree.TreeDigest)
	if err != nil {
		return WorkspaceSnapshot{}, err
	}
	inst, err := workspace.DiscoverInstructions(paths, read, req.Target, tree.Revision, tree.TreeDigest)
	if err != nil {
		return WorkspaceSnapshot{}, err
	}
	snap := WorkspaceSnapshot{
		ProjectID:    projectID,
		Revision:     tree.Revision,
		TreeDigest:   tree.TreeDigest,
		Project:      proj,
		Instructions: inst,
	}
	if strings.TrimSpace(req.Component) != "" {
		comp, rErr := proj.ResolveComponent(req.Component)
		if rErr != nil {
			return WorkspaceSnapshot{}, rErr
		}
		snap.Selected = &comp
	}
	s.wsCacheMu.Lock()
	if s.wsCache == nil {
		s.wsCache = map[string]WorkspaceSnapshot{}
	}
	if len(s.wsCache) >= 32 {
		for k := range s.wsCache {
			delete(s.wsCache, k)
			if len(s.wsCache) < 24 {
				break
			}
		}
	}
	s.wsCache[cacheKey] = snap
	s.wsCacheMu.Unlock()
	return snap, nil
}
