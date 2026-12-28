package dependency

import (
	"regexp"
	"strings"
)

var (
	ansiEscape = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]`)
	// Redact common credential shapes before they can reach persisted operation logs or the UI.
	secretPatterns = []*regexp.Regexp{
		regexp.MustCompile(`(?i)(authorization\s*[:=]\s*)(bearer\s+)?[^\s,;]+`),
		regexp.MustCompile(`(?i)(bearer\s+)[A-Za-z0-9._~+/=-]{6,}`),
		regexp.MustCompile(`(?i)((?:password|passwd|pwd|secret|token|api[_-]?key|cookie)\s*[:=]\s*)[^\s,;]+`),
		regexp.MustCompile(`(?i)((?:postgres(?:ql)?|mysql|mariadb)://[^:\s/@]+:)([^@\s]+)(@)`),
		regexp.MustCompile(`(?i)(https?://[^:\s/@]+:)([^@\s]+)(@)`),
	}
)

// SanitizeText strips terminal escapes/control characters and redacts credential-looking values.
func SanitizeText(s string) string {
	if s == "" {
		return ""
	}
	s = ansiEscape.ReplaceAllString(s, "")
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	s = strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' {
			return r
		}
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, s)
	for _, re := range secretPatterns {
		s = re.ReplaceAllStringFunc(s, func(match string) string {
			groups := re.FindStringSubmatch(match)
			if len(groups) >= 4 && groups[3] == "@" {
				return groups[1] + "***" + groups[3]
			}
			if len(groups) >= 3 && strings.HasPrefix(strings.ToLower(groups[1]), "authorization") {
				return groups[1] + "***"
			}
			if len(groups) >= 3 && strings.HasPrefix(strings.ToLower(groups[1]), "bearer") {
				return groups[1] + "***"
			}
			if len(groups) >= 2 {
				return groups[1] + "***"
			}
			return "***"
		})
	}
	// Bound every line so a single noisy subprocess cannot dominate persisted logs.
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		if len(line) > 1024 {
			lines[i] = line[:1024] + "… (line truncated)"
		}
	}
	out := strings.Join(lines, "\n")
	if len(out) > 8192 {
		out = out[:8192] + "\n… (truncated)"
	}
	return strings.TrimSpace(out)
}
