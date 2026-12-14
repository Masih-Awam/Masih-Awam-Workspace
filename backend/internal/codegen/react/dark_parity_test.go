package react

import (
	"encoding/json"
	"os"
	"reflect"
	"regexp"
	"testing"
)

// The same cases are read by the Studio's tests (apps/test/domain/dark-tokens.test.ts), so the dark palette the Studio
// shows and the one the generated app ships cannot drift apart.
func TestDarkPaletteMatchesTheSharedCases(t *testing.T) {
	raw, err := os.ReadFile("../testdata/dark-palette-cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Name       string            `json:"name"`
		Colors     map[string]string `json:"colors"`
		DarkColors map[string]string `json:"darkColors"`
		Dark       map[string]string `json:"dark"`
	}
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	line := regexp.MustCompile(`--([a-z-]+): ([^;]+);`)
	for _, c := range cases {
		colors, _ := json.Marshal(c.Colors)
		dark, _ := json.Marshal(c.DarkColors)
		css := generateWithTokens(t, `{"id":"dt","kind":"designTokens","name":"T","colors":`+string(colors)+`,"darkColors":`+string(dark)+`,"fonts":{"sans":"Inter","serif":"Georgia","mono":"monospace"},"radius":"0.5rem"}`)["src/index.css"]
		got := map[string]string{}
		for _, m := range line.FindAllStringSubmatch(darkBlock(t, css), -1) {
			got[m[1]] = m[2]
		}
		if !reflect.DeepEqual(got, c.Dark) {
			t.Errorf("%s:\n got  %v\n want %v", c.Name, got, c.Dark)
		}
	}
}
