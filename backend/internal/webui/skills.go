package webui

import (
	"embed"
	"io/fs"
)

//go:embed all:skills
var embeddedSkills embed.FS

// SkillsFS returns the read-only filesystem containing all built-in Agent Skills.
func SkillsFS() (fs.FS, error) {
	return fs.Sub(embeddedSkills, "skills")
}
