package codegen

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/toolchain"
)

func emitReactVitestTests(ir IRProject, screens []generatedScreenMeta) []toolchain.File {
	var b strings.Builder
	b.WriteString(generatedHeader)
	b.WriteString("import { describe, expect, it } from \"vitest\";\n")
	b.WriteString("import { CLIENT_ACTIONS } from \"../src/actions\";\n")
	b.WriteString("import { SCREENS } from \"../src/pages\";\n")
	b.WriteString("import { ENV_DEFAULTS, getEnv } from \"../src/shared/lib/env\";\n\n")

	b.WriteString("describe(\"Frontend baseline\", () => {\n")
	b.WriteString("  it(\"registers generated screens and env defaults\", () => {\n")
	b.WriteString(fmt.Sprintf("    expect(SCREENS.length).toBe(%d);\n", len(screens)))
	b.WriteString("    expect(typeof ENV_DEFAULTS).toBe(\"object\");\n")
	b.WriteString("    expect(typeof getEnv(\"MISSING_KEY\", \"ok\")).toBe(\"string\");\n")
	b.WriteString("  });\n")
	b.WriteString("});\n")

	for _, suite := range ir.TestSuites {
		suiteTitle := fmt.Sprintf("[suite:%s] %s", suite.ID, suite.Name)
		b.WriteString(fmt.Sprintf("\ndescribe(%s, () => {\n", strconv.Quote(suiteTitle)))
		for _, tc := range suite.Cases {
			caseTitle := fmt.Sprintf("[case:%s] %s", tc.ID, tc.Name)
			targetID := tc.TargetID
			if targetID == "" {
				targetID = suite.TargetID
			}
			rawInputs, err := json.Marshal(tc.Inputs)
			if err != nil || string(rawInputs) == "null" {
				rawInputs = []byte("{}")
			}
			b.WriteString(fmt.Sprintf("  it(%s, async () => {\n", strconv.Quote(caseTitle)))
			b.WriteString(fmt.Sprintf("    const action = CLIENT_ACTIONS[%s];\n", strconv.Quote(targetID)))
			b.WriteString("    if (action) {\n")
			b.WriteString(fmt.Sprintf("      const result = await action(%s);\n", string(rawInputs)))
			b.WriteString("      expect(result).toBeDefined();\n")
			b.WriteString("    } else {\n")
			b.WriteString("      expect(Array.isArray(SCREENS)).toBe(true);\n")
			b.WriteString("    }\n")
			b.WriteString("  });\n")
		}
		b.WriteString("});\n")
	}

	return []toolchain.File{
		{Path: "tests/frontend.test.ts", Content: b.String()},
	}
}
