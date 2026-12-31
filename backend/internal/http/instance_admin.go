package httpapi

import (
	"strings"

	"github.com/Masih-Awam/Masih-Awam-Workspace/backend/internal/domain"
)

// isInstanceAdmin reports whether user is explicitly configured as an instance
// administrator (by user ID or email). Instance-global actions such as connector
// and managed-toolchain installation are restricted to this explicit allowlist.
func (s *server) isInstanceAdmin(user *domain.User) bool {
	if user == nil {
		return false
	}
	id := strings.ToLower(strings.TrimSpace(user.ID))
	email := strings.ToLower(strings.TrimSpace(user.Email))
	for _, entry := range s.opt.InstanceAdmins {
		entry = strings.ToLower(strings.TrimSpace(entry))
		if entry == "" {
			continue
		}
		if (id != "" && entry == id) || (email != "" && entry == email) {
			return true
		}
	}
	return false
}
