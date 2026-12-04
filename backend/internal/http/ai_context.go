package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"sort"
	"unicode/utf8"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
)

// Assistant modes a chat can start in; a new mode is one entry here and one at Nexus.
const (
	modeUIUX    = "uiux"
	modePlanner = "planner"
)

// projectKindForMode is the kind of project each mode works on; "" means any kind.
var projectKindForMode = map[string]string{modeUIUX: "uiux", modePlanner: ""}

const (
	maxSnapshotScreens = 50
	// maxSnapshotHTML caps the screens' HTML sent with one message (Nexus caps again what reaches the model).
	maxSnapshotHTML = 60_000
	// maxSnapshotSummary caps the outline of a project without screens.
	maxSnapshotSummary = 16_000
)

var errWrongProjectKind = errors.New("project is not of the mode's kind")

// screenSnapshot is one screen of the project, as the assistant reads it.
type screenSnapshot struct {
	Name  string `json:"name"`
	Route string `json:"route"`
	HTML  string `json:"html"`
}

// projectSnapshot is what the assistant sees of the project, built here from the Workspace's own store.
type projectSnapshot struct {
	Name    string           `json:"name"`
	Kind    string           `json:"kind"`
	Stack   string           `json:"stack"`
	Screens []screenSnapshot `json:"screens"`
	// Summary outlines a project that has no screens (its document, compacted and capped).
	Summary string `json:"summary,omitempty"`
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

// snapshotFor builds the capped screens of a project for a mode, or errWrongProjectKind.
func snapshotFor(p *domain.Project, mode string) (*projectSnapshot, error) {
	if kind, ok := projectKindForMode[mode]; !ok || (kind != "" && p.Kind != kind) {
		return nil, errWrongProjectKind
	}
	var doc struct {
		Elements []struct {
			Kind  string `json:"kind"`
			Name  string `json:"name"`
			Route string `json:"route"`
			HTML  string `json:"html"`
		} `json:"elements"`
	}
	if err := json.Unmarshal([]byte(p.Data), &doc); err != nil {
		return nil, err
	}
	out := &projectSnapshot{Name: p.Name, Kind: p.Kind, Stack: p.StackID, Screens: []screenSnapshot{}}
	var htmls []string
	for _, el := range doc.Elements {
		if el.Kind != "screen" || len(out.Screens) >= maxSnapshotScreens {
			continue
		}
		out.Screens = append(out.Screens, screenSnapshot{Name: truncateUTF8(el.Name, 200), Route: truncateUTF8(el.Route, 300)})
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
