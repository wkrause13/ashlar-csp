package api

import "strings"

// desiredRoleForLogin returns the role we want a user to have at login time.
// This allows bootstrapping initial admins so the system isn't stuck with only pending users.
func desiredRoleForLogin(email, currentRole string) (role string, needsUpdate bool) {
	email = strings.ToLower(strings.TrimSpace(email))

	// Bootstrap: ensure william is always admin.
	// This is intentionally explicit rather than relying on a migration having run.
	if email == "william.krause@solo.io" {
		if currentRole != "admin" {
			return "admin", true
		}
		return currentRole, false
	}

	return currentRole, false
}
