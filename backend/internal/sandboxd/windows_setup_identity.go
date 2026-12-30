package sandboxd

import (
	"errors"
	"fmt"
	"strings"
)

type windowsSetupCLIArgs struct {
	Elevated bool
	StateDir string
	OwnerSID string
}

func parseWindowsSandboxSetupCLIArgs(args []string) (windowsSetupCLIArgs, error) {
	var parsed windowsSetupCLIArgs
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--elevated":
			parsed.Elevated = true
		case "--state-dir":
			if i+1 >= len(args) || strings.TrimSpace(args[i+1]) == "" {
				return parsed, errors.New("--state-dir requires a non-empty path")
			}
			parsed.StateDir = args[i+1]
			i++
		case "--owner-sid":
			if i+1 >= len(args) || strings.TrimSpace(args[i+1]) == "" {
				return parsed, errors.New("--owner-sid requires a non-empty SID")
			}
			parsed.OwnerSID = args[i+1]
			i++
		default:
			return parsed, fmt.Errorf("unexpected sandbox-setup argument %q", args[i])
		}
	}
	return parsed, nil
}

// validateWindowsSandboxSetupOwnerIdentity enforces same-account UAC elevation:
// user-scoped DPAPI credentials and protected state ACLs belong to the original
// operating-system account, so elevated setup under a different administrator
// identity must fail before it mutates setup state.
func validateWindowsSandboxSetupOwnerIdentity(originalOwnerSID, elevatedUserSID string) error {
	owner := strings.TrimSpace(originalOwnerSID)
	current := strings.TrimSpace(elevatedUserSID)
	if owner == "" || current == "" {
		return errors.New("cannot verify Windows sandbox setup account identity: missing user SID")
	}
	if !strings.EqualFold(owner, current) {
		return fmt.Errorf("cross-account UAC elevation is not supported: the elevated account SID %s does not match the original user SID %s; run `%s` from an administrator account for the same Windows user and approve its UAC consent prompt (do not enter different administrator credentials)", current, owner, WindowsSandboxSetupCommand)
	}
	return nil
}
