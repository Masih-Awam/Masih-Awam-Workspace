package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"regexp"
	"sort"
	"unicode/utf8"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
)

// Assistant modes a chat can start in; a new mode is one entry here and one at Nexus.
const (
	modeChat    = "chat"
	modeUIUX    = "uiux"
	modePlanner = "planner"
)

// projectKindForMode is the kind of project each mode works on; "" means any kind.
var projectKindForMode = map[string]string{modeChat: "", modeUIUX: "uiux", modePlanner: ""}

const (
	maxSnapshotScreens = 50
	// maxSnapshotHTML caps the screens' HTML sent with one message (Nexus caps again what reaches the model).
	maxSnapshotHTML = 60_000
	// maxSnapshotSummary caps the outline of a project without screens.
	maxSnapshotSummary = 16_000
	maxRefSummary      = 6_000
	// A UI/UX prototype's first screens go along as a reference so the design tokens can be read.
	maxRefDesignScreens = 8
	maxRefScreenHTML    = 60_000
)

// inlineImages are pictures written into a page as text; they say nothing about its design and can be hundreds of KB.
var inlineImages = regexp.MustCompile(`data:[a-zA-Z]+/[a-zA-Z0-9.+-]+;base64,[A-Za-z0-9+/=]{200,}`)

var errWrongProjectKind = errors.New("project is not of the mode's kind")

// screenSnapshot is one screen of the project, as the assistant reads it.
type screenSnapshot struct {
	Name  string `json:"name"`
	Route string `json:"route"`
	HTML  string `json:"html"`
	Shell string `json:"shell,omitempty"`
}

// projectSnapshot is what the assistant sees of the project, built here from the Workspace's own store.
type projectSnapshot struct {
	Name    string           `json:"name"`
	Kind    string           `json:"kind"`
	Stack   string           `json:"stack"`
	Shell   string           `json:"shell,omitempty"`
	Screens []screenSnapshot `json:"screens"`
	// Summary outlines a project that has no screens (its document, compacted and capped).
	Summary string `json:"summary,omitempty"`
}

type referenceScreen struct {
	Name  string `json:"name"`
	Route string `json:"route"`
	// HTML is sent for the first screens of a UI/UX prototype only, so Nexus can read its fonts and color tokens.
	HTML  string `json:"html,omitempty"`
	Shell string `json:"shell,omitempty"`
}

// referenceSnapshot is a compact, read-only view of another project (screen names/routes + outline, no heavy HTML).
type referenceSnapshot struct {
	ID      string            `json:"id"`
	Name    string            `json:"name"`
	Kind    string            `json:"kind"`
	Stack   string            `json:"stack"`
	Shell   string            `json:"shell,omitempty"`
	Screens []referenceScreen `json:"screens"`
	Summary string            `json:"summary,omitempty"`
}

func referenceSnapshotFor(p *domain.Project) (*referenceSnapshot, error) {
	var doc struct {
		UIUXShell string `json:"uiuxShell"`
		Elements  []struct {
			Kind  string `json:"kind"`
			Name  string `json:"name"`
			Route string `json:"route"`
			HTML  string `json:"html"`
			Shell string `json:"shell"`
		} `json:"elements"`
	}
	if err := json.Unmarshal([]byte(p.Data), &doc); err != nil {
		return nil, err
	}
	out := &referenceSnapshot{
		ID:      p.ID,
		Name:    p.Name,
		Kind:    p.Kind,
		Stack:   p.StackID,
		Shell:   truncateUTF8(inlineImages.ReplaceAllString(doc.UIUXShell, "data:…"), maxRefScreenHTML),
		Screens: []referenceScreen{},
	}
	for _, el := range doc.Elements {
		if el.Kind != "screen" || len(out.Screens) >= maxSnapshotScreens {
			continue
		}
		screen := referenceScreen{
			Name:  truncateUTF8(el.Name, 200),
			Route: truncateUTF8(el.Route, 300),
			Shell: truncateUTF8(el.Shell, 20),
		}
		if p.Kind == "uiux" && len(out.Screens) < maxRefDesignScreens {
			screen.HTML = truncateUTF8(inlineImages.ReplaceAllString(el.HTML, "data:…"), maxRefScreenHTML)
		}
		out.Screens = append(out.Screens, screen)
	}
	if len(out.Screens) == 0 {
		var compact bytes.Buffer
		if json.Compact(&compact, []byte(p.Data)) == nil {
			out.Summary = truncateUTF8(compact.String(), maxRefSummary)
		}
	}
	return out, nil
}

// truncateUTF8 cuts s to at most n bytes without splitting a character.
func truncateUTF8(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

// snapshotFor builds the capped screens of a project for a mode (or plain chat when mode is empty), or errWrongProjectKind.
func snapshotFor(p *domain.Project, mode string) (*projectSnapshot, error) {
	if mode != "" {
		if kind, ok := projectKindForMode[mode]; !ok || (kind != "" && p.Kind != kind) {
			return nil, errWrongProjectKind
		}
	}
	var doc struct {
		UIUXShell string `json:"uiuxShell"`
		Elements  []struct {
			Kind  string `json:"kind"`
			Name  string `json:"name"`
			Route string `json:"route"`
			HTML  string `json:"html"`
			Shell string `json:"shell"`
		} `json:"elements"`
	}
	if err := json.Unmarshal([]byte(p.Data), &doc); err != nil {
		return nil, err
	}
	out := &projectSnapshot{
		Name:    p.Name,
		Kind:    p.Kind,
		Stack:   p.StackID,
		Shell:   truncateUTF8(inlineImages.ReplaceAllString(doc.UIUXShell, "data:…"), maxSnapshotHTML),
		Screens: []screenSnapshot{},
	}
	var htmls []string
	for _, el := range doc.Elements {
		if el.Kind != "screen" || len(out.Screens) >= maxSnapshotScreens {
			continue
		}
		out.Screens = append(out.Screens, screenSnapshot{
			Name:  truncateUTF8(el.Name, 200),
			Route: truncateUTF8(el.Route, 300),
			Shell: truncateUTF8(el.Shell, 20),
		})
		htmls = append(htmls, el.HTML)
	}
	for i, n := range fairShares(htmls, maxSnapshotHTML) {
		out.Screens[i].HTML = truncateUTF8(htmls[i], n)
	}
	if len(out.Screens) == 0 {
		var compact bytes.Buffer
		if json.Compact(&compact, []byte(p.Data)) == nil {
			out.Summary = truncateUTF8(compact.String(), maxSnapshotSummary)
		}
	}
	return out, nil
}

// fairShares splits budget bytes across texts so every one gets some: short ones whole, the rest an equal share of
// what is left (water-filling), instead of the first long ones taking it all.
func fairShares(texts []string, budget int) []int {
	shares := make([]int, len(texts))
	order := make([]int, len(texts))
	for i := range order {
		order[i] = i
	}
	sort.Slice(order, func(a, b int) bool { return len(texts[order[a]]) < len(texts[order[b]]) })
	left := budget
	for k, i := range order {
		fair := left / (len(order) - k)
		shares[i] = min(len(texts[i]), fair)
		left -= shares[i]
	}
	return shares
}
