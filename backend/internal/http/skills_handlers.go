package httpapi

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"path"
	"sort"
	"strings"

	"github.com/gofiber/fiber/v2"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/webui"
)

type skillFileEntry struct {
	Path string `json:"path"`
	URL  string `json:"url"`
}

type skillSummary struct {
	Name        string           `json:"name"`
	Description string           `json:"description"`
	Files       []skillFileEntry `json:"files"`
}

func (s *server) listSkills(c *fiber.Ctx) error {
	skillsFS, err := webui.SkillsFS()
	if err != nil {
		return writeProblem(c, fiber.StatusInternalServerError, "skills_unavailable", "Built-in skills are unavailable.")
	}

	origin := s.requestOrigin(c)
	bySkill := map[string]*skillSummary{}
	err = fs.WalkDir(skillsFS, ".", func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil || d.IsDir() || p == "." {
			return walkErr
		}
		parts := strings.Split(p, "/")
		if len(parts) < 2 {
			return nil
		}
		skillName := parts[0]
		entry, ok := bySkill[skillName]
		if !ok {
			entry = &skillSummary{Name: skillName}
			bySkill[skillName] = entry
		}
		entry.Files = append(entry.Files, skillFileEntry{
			Path: p,
			URL:  fmt.Sprintf("%s/api/v1/skills/%s", origin, p),
		})
		if p == skillName+"/SKILL.md" {
			if raw, readErr := fs.ReadFile(skillsFS, p); readErr == nil {
				_, desc := parseSkillFrontmatter(raw)
				entry.Description = desc
			}
		}
		return nil
	})
	if err != nil {
		return writeProblem(c, fiber.StatusInternalServerError, "skills_walk_failed", "Failed to enumerate built-in skills.")
	}

	names := make([]string, 0, len(bySkill))
	for name := range bySkill {
		names = append(names, name)
	}
	sort.Strings(names)

	skills := make([]skillSummary, 0, len(names))
	for _, name := range names {
		item := bySkill[name]
		sort.Slice(item.Files, func(i, j int) bool { return item.Files[i].Path < item.Files[j].Path })
		skills = append(skills, *item)
	}

	c.Set("Cache-Control", "public, max-age=300")
	return c.JSON(fiber.Map{
		"bundleUrl": origin + "/api/v1/skills/bundle.tar.gz",
		"skills":    skills,
	})
}

func (s *server) downloadSkillsBundle(c *fiber.Ctx) error {
	skillsFS, err := webui.SkillsFS()
	if err != nil {
		return writeProblem(c, fiber.StatusInternalServerError, "skills_unavailable", "Built-in skills are unavailable.")
	}

	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)

	err = fs.WalkDir(skillsFS, ".", func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil || d.IsDir() || p == "." {
			return walkErr
		}
		data, readErr := fs.ReadFile(skillsFS, p)
		if readErr != nil {
			return readErr
		}
		hdr := &tar.Header{
			Name: p,
			Mode: 0o644,
			Size: int64(len(data)),
		}
		if err := tw.WriteHeader(hdr); err != nil {
			return err
		}
		_, err := tw.Write(data)
		return err
	})
	if err != nil {
		return writeProblem(c, fiber.StatusInternalServerError, "skills_bundle_failed", "Failed to package skills bundle.")
	}
	if err := tw.Close(); err != nil {
		return writeProblem(c, fiber.StatusInternalServerError, "skills_bundle_failed", "Failed to finalize skills archive.")
	}
	if err := gz.Close(); err != nil {
		return writeProblem(c, fiber.StatusInternalServerError, "skills_bundle_failed", "Failed to compress skills archive.")
	}

	c.Set("Content-Type", "application/gzip")
	c.Set("Content-Disposition", `attachment; filename="masih-awam-skills.tar.gz"`)
	c.Set("Cache-Control", "public, max-age=300")
	return c.Send(buf.Bytes())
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

func parseSkillFrontmatter(raw []byte) (string, string) {
	text := string(raw)
	if !strings.HasPrefix(text, "---\n") {
		return "", ""
	}
	rest := text[len("---\n"):]
	end := strings.Index(rest, "\n---\n")
	if end == -1 {
		return "", ""
	}
	var name, desc string
	for _, line := range strings.Split(rest[:end], "\n") {
		if v, ok := strings.CutPrefix(line, "name:"); ok {
			name = strings.Trim(strings.TrimSpace(v), `"'`)
		} else if v, ok := strings.CutPrefix(line, "description:"); ok {
			desc = strings.Trim(strings.TrimSpace(v), `"'`)
		}
	}
	return name, desc
}

func (s *server) requestOrigin(c *fiber.Ctx) string {
	proto := strings.ToLower(strings.TrimSpace(strings.Split(c.Get("X-Forwarded-Proto"), ",")[0]))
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
	host := strings.TrimSpace(strings.Split(c.Get("X-Forwarded-Host"), ",")[0])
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
