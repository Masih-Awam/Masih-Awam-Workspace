package sandboxd

import "testing"

func TestRuntimeBindHostAlwaysLoopback(t *testing.T) {
	t.Setenv("RUNTIME_BIND_HOST", "0.0.0.0")
	t.Setenv("BIND_HOST", "0.0.0.0")
	if got := runtimeBindHost(); got != "127.0.0.1" {
		t.Fatalf("wildcard bind must not widen runtime listener, got %q", got)
	}
	t.Setenv("RUNTIME_BIND_HOST", "192.168.1.20")
	if got := runtimeBindHost(); got != "127.0.0.1" {
		t.Fatalf("non-loopback runtime bind must be ignored, got %q", got)
	}
	t.Setenv("RUNTIME_BIND_HOST", "127.0.0.2")
	if got := runtimeBindHost(); got != "127.0.0.2" {
		t.Fatalf("loopback override should be honored, got %q", got)
	}
}
