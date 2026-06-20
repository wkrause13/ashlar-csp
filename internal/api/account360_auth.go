package api

import (
	"errors"
	"strings"

	"github.com/solo-io/customer360/internal/auth"
)

var errAccount360ImpersonationForbidden = errors.New("impersonation requires admin access")

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func (s *Server) resolveAccount360OwnerEmail(user *auth.User, ownerEmail, asUser string) (string, error) {
	requested := strings.TrimSpace(ownerEmail)
	if requested == "" {
		requested = strings.TrimSpace(asUser)
	}

	if requested == "" {
		return user.Email, nil
	}
	if normalizeEmail(requested) == normalizeEmail(user.Email) {
		return user.Email, nil
	}
	if !user.IsAdmin() {
		return "", errAccount360ImpersonationForbidden
	}
	return requested, nil
}

func normalizeSalesforceAccountID(id string) string {
	norm := strings.TrimSpace(id)
	if len(norm) > 15 {
		norm = norm[:15]
	}
	return strings.ToLower(norm)
}
