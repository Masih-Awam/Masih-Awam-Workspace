package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestRunInfo(t *testing.T) {
	var out bytes.Buffer
	if code := run([]string{"--info"}, strings.NewReader(""), &out); code != 0 || !strings.Contains(out.String(), `"engine":"postgres"`) {
		t.Fatalf("unexpected run output: code=%d out=%q", code, out.String())
	}
}
