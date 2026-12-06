package sandboxd

import "testing"

func TestAllocateAppPortIsStableAndStaysInRange(t *testing.T) {
	t.Setenv("APP_PORT_MIN", "29100")
	t.Setenv("APP_PORT_MAX", "29109")
	rm := NewRuntimeManager()
	first, err := rm.allocateAppPort("project-a")
	if err != nil {
		t.Fatal(err)
	}
	again, err := rm.allocateAppPort("project-a")
	if err != nil || again != first {
		t.Fatalf("the same project should keep its port: %d then %d (%v)", first, again, err)
	}
	if first < 29100 || first > 29109 {
		t.Fatalf("port %d is outside the range", first)
	}
}

func TestAllocateAppPortSkipsPortsOfRunningApps(t *testing.T) {
	t.Setenv("APP_PORT_MIN", "29200")
	t.Setenv("APP_PORT_MAX", "29204")
	rm := NewRuntimeManager()
	mine, err := rm.allocateAppPort("project-b")
	if err != nil {
		t.Fatal(err)
	}
	rm.procs["other"] = &managedProcess{projectID: "other", running: true, port: mine}
	other, err := rm.allocateAppPort("project-b")
	if err != nil {
		t.Fatal(err)
	}
	// project-b asks again while "other" holds its first choice: it is not given that one.
	if other == mine {
		t.Fatalf("port %d is already held by another app", mine)
	}
}

func TestAllocateAppPortSaysWhenThereIsNone(t *testing.T) {
	t.Setenv("APP_PORT_MIN", "29300")
	t.Setenv("APP_PORT_MAX", "29300")
	rm := NewRuntimeManager()
	rm.procs["other"] = &managedProcess{projectID: "other", running: true, port: 29300}
	if _, err := rm.allocateAppPort("project-c"); err == nil {
		t.Fatal("expected an error when every port is taken")
	}
}
