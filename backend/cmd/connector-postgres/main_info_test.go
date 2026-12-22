package main

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

func TestRunInfo(t *testing.T) {
	var out bytes.Buffer
	if code := run([]string{"--info"}, strings.NewReader(""), &out); code != 0 || !strings.Contains(out.String(), `"engine":"postgres"`) {
		t.Fatalf("unexpected run output: code=%d out=%q", code, out.String())
	}
}

func TestMainExitsZeroOnInfo(t *testing.T) {
	origExit, origArgs := exitFunc, os.Args
	defer func() { exitFunc, os.Args = origExit, origArgs }()
	var got int
	exitFunc = func(code int) { got = code }
	os.Args = []string{"connector-postgres", "--info"}
	main()
	if got != 0 {
		t.Fatalf("expected exit code 0, got %d", got)
	}
}
