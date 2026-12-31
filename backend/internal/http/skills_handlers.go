package httpapi

import (
	"fmt"
	"io"
	"io/fs"
	"mime"
	"path"
	"strings"

	"github.com/gofiber/fiber/v2"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/governance"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/skills"
	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/webui"
)

type skillFileEntry struct {
	Path   string `json:"path"`
	URL    string `json:"url"`
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
}

type skillSummary struct {
	Name                    string           `json:"name"`
	Description             string           `json:"description"`
	Mode                    string           `json:"mode"`
	Version                 string           `json:"version,omitempty"`
	Lines                   int              `json:"lines"`
	EstimatedMetadataTokens int              `json:"estimatedMetadataTokens"`
	References              []string         `json:"references,omitempty"`
	Files                   []skillFileEntry `json:"files"`
}

func (s *server) listSkills(c *fiber.Ctx) error {
	cat, _, err := skills.LoadDefaultCatalog()
	if err != nil {
		return writeProblem(c, fiber.StatusInternalServerError, "skills_unavailable", "Built-in skills are unavailable: "+err.Error())
	}

	origin := s.requestOrigin(c)
	out := make([]skillSummary, 0, len(cat.Skills))
	for _, entry := range cat.Skills {
		files := make([]skillFileEntry, 0, len(entry.Files))
		for _, f := range entry.Files {
			files = append(files, skillFileEntry{
				Path:   f.Path,
				URL:    fmt.Sprintf("%s/api/v1/skills/%s", origin, f.Path),
				SHA256: f.SHA256,
				Size:   f.Size,
			})
		}
		out = append(out, skillSummary{
			Name:                    entry.Name,
			Description:             entry.Description,
			Mode:                    entry.Mode,
			Version:                 entry.Version,
			Lines:                   entry.Lines,
			EstimatedMetadataTokens: entry.EstimatedMetadataTokens,
			References:              entry.References,
			Files:                   files,
		})
	}

	_, installerDigest := skills.AgentInstallerScript()
	// The manifest embeds absolute URLs derived from the request origin/proxy headers, so it
	// must never be stored in a shared cache or reused across hosts.
	c.Set("Cache-Control", "private, no-store")
	c.Set("Vary", "Host, X-Forwarded-Host, X-Forwarded-Proto")
	c.Set("ETag", `"`+cat.BundleDigest+`"`)
	return c.JSON(fiber.Map{
		"manifestVersion":   cat.ManifestVersion,
		"policyVersion":     cat.PolicyVersion,
		"bundleUrl":         origin + "/api/v1/skills/bundle.tar.gz",
		"bundleDigest":      cat.BundleDigest,
		"installerUrl":      origin + "/api/v1/skills/installer.mjs",
		"installerSha256":   installerDigest,
		"installerRequires": "Node.js 18+",
		"skillCount":        cat.SkillCount,
		"skills":            out,
	})
}

func (s *server) downloadSkillsBundle(c *fiber.Ctx) error {
	cat, bundleBytes, err := skills.LoadDefaultCatalog()
	if err != nil {
		return writeProblem(c, fiber.StatusInternalServerError, "skills_bundle_failed", "Failed to package skills bundle.")
	}

	c.Set("Content-Type", "application/gzip")
	c.Set("Content-Disposition", `attachment; filename="masih-awam-skills.tar.gz"`)
	c.Set("X-Bundle-SHA256", cat.BundleDigest)
	c.Set("ETag", `"`+cat.BundleDigest+`"`)
	c.Set("Cache-Control", "public, max-age=300")
	return c.Send(bundleBytes)
}

func (s *server) downloadSkillsInstaller(c *fiber.Ctx) error {
	script, digest := skills.AgentInstallerScript()
	c.Set("Content-Type", "text/javascript; charset=utf-8")
	c.Set("X-Installer-SHA256", digest)
	c.Set("Content-Disposition", `inline; filename="mawam-skills-installer.mjs"`)
	c.Set("Cache-Control", "public, max-age=300")
	return c.Send(script)
}

func (s *server) getSkillFile(c *fiber.Ctx) error {
	rel := strings.TrimPrefix(c.Params("*"), "/")
	if rel == "" || strings.Contains(rel, "\\") || !fs.ValidPath(rel) {
		return writeProblem(c, fiber.StatusBadRequest, "invalid_skill_path", "Invalid skill file path.")
	}

	skillsFS, err := webui.SkillsFS()
	if err != nil {
		return writeProblem(c, fiber.StatusInternalServerError, "skills_unavailable", "Built-in skills are unavailable.")
	}
	f, err := skillsFS.Open(rel)
	if err != nil {
		return writeProblem(c, fiber.StatusNotFound, "skill_not_found", "Skill file not found.")
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil || info.IsDir() {
		return writeProblem(c, fiber.StatusNotFound, "skill_not_found", "Skill file not found.")
	}
	data, err := io.ReadAll(f)
	if err != nil {
		return writeProblem(c, fiber.StatusInternalServerError, "skill_read_failed", "Failed to read skill file.")
	}

	ct := mime.TypeByExtension(path.Ext(rel))
	if ct == "" || strings.HasSuffix(rel, ".md") {
		ct = "text/markdown; charset=utf-8"
	}
	c.Set("Content-Type", ct)
	c.Set("Cache-Control", "public, max-age=300")
	return c.Send(data)
}

func (s *server) getGovernancePolicy(c *fiber.Ctx) error {
	c.Set("Cache-Control", "public, max-age=300")
	return c.JSON(governance.Summary())
}

func (s *server) requestOrigin(c *fiber.Ctx) string {
	trustedProxy := s.isTrustedProxy(s.remoteIP(c))
	proto := ""
	host := ""
	if trustedProxy {
		proto = strings.ToLower(strings.TrimSpace(strings.Split(c.Get("X-Forwarded-Proto"), ",")[0]))
		host = strings.TrimSpace(strings.Split(c.Get("X-Forwarded-Host"), ",")[0])
	}
	if proto != "http" && proto != "https" {
		proto = strings.ToLower(strings.TrimSpace(c.Protocol()))
	}
	if proto != "http" && proto != "https" {
		if c.Secure() {
			proto = "https"
		} else {
			proto = "http"
		}
	}
	if !isSafeOriginHost(host) {
		host = strings.TrimSpace(c.Get("Host"))
	}
	if !isSafeOriginHost(host) {
		host = strings.TrimSpace(string(c.Request().URI().Host()))
	}
	if !isSafeOriginHost(host) {
		host = "localhost"
	}
	return proto + "://" + host
}

func isSafeOriginHost(host string) bool {
	if host == "" || len(host) > 255 {
		return false
	}
	for i := 0; i < len(host); i++ {
		ch := host[i]
		if ch <= 0x20 || ch == 0x7f || strings.ContainsRune("/\\@?#", rune(ch)) {
			return false
		}
	}
	return true
}
