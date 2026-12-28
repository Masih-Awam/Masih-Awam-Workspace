package launch

// ProcessIdentity returns an OS-specific stable token for a running process,
// used to distinguish the recorded runtime instance from PID reuse.
func ProcessIdentity(pid int) (string, error) { return processIdentity(pid) }
