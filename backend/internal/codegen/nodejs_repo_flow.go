package codegen

import (
	"fmt"
	"strconv"
	"strings"
)

func emitRepoAction(ir IRProject, filePath string, ra IRFlow) string {
	return compileFlowAction(ir, filePath, ra, true)
}

func formatSQLLiteral(sql string) string {
	trimmed := strings.TrimSpace(sql)
	if trimmed == "" {
		return `"SELECT 1"`
	}
	if strings.Contains(trimmed, "\n") {
		return "`" + strings.ReplaceAll(trimmed, "`", "'") + "`"
	}
	return fmt.Sprintf("%q", trimmed)
}

func parseStatusCode(raw string, fallback int) int {
	n, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || n < 100 || n > 599 {
		return fallback
	}
	return n
}
