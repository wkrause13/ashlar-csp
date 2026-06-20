package api

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
	"github.com/solo-io/customer360/internal/google"
)

const (
	defaultServiceAccountTokenRefreshInterval     = 15 * time.Minute
	defaultServiceAccountTokenRefreshBeforeExpiry = 30 * time.Minute
	// Shared advisory lock key for cross-replica service account token refresh cycles.
	serviceAccountTokenRefreshLockKey int64 = 823746120311
)

func (s *Server) startServiceAccountTokenRefresher(ctx context.Context) {
	if s.googleIntegrationOAuthClient == nil {
		s.logger.Info("service account token refresher disabled (Google OAuth not configured)")
		return
	}
	if s.pool == nil {
		s.logger.Info("service account token refresher disabled (database pool not configured)")
		return
	}

	enabled := getEnvBoolWithDefault("ENABLE_SERVICE_ACCOUNT_TOKEN_REFRESHER", true)
	if !enabled {
		s.logger.Info("service account token refresher disabled (ENABLE_SERVICE_ACCOUNT_TOKEN_REFRESHER=false)")
		return
	}

	interval := getEnvDurationWithDefault(
		"SERVICE_ACCOUNT_TOKEN_REFRESH_INTERVAL",
		defaultServiceAccountTokenRefreshInterval,
		s.logger,
	)
	if interval <= 0 {
		s.logger.Warn(
			"service account token refresher disabled due to invalid interval",
			"interval", interval.String(),
		)
		return
	}

	refreshBefore := getEnvDurationWithDefault(
		"SERVICE_ACCOUNT_TOKEN_REFRESH_BEFORE_EXPIRY",
		defaultServiceAccountTokenRefreshBeforeExpiry,
		s.logger,
	)
	if refreshBefore < 0 {
		s.logger.Warn(
			"service account token refresh window is negative; defaulting to zero",
			"refresh_before", refreshBefore.String(),
		)
		refreshBefore = 0
	}

	s.logger.Info(
		"service account token refresher started",
		"interval", interval.String(),
		"refresh_before", refreshBefore.String(),
	)

	// Run once on startup to catch already expired tokens.
	s.refreshActiveServiceAccountTokens(ctx, refreshBefore)

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			s.logger.Info("service account token refresher stopped")
			return
		case <-ticker.C:
			s.refreshActiveServiceAccountTokens(ctx, refreshBefore)
		}
	}
}

func (s *Server) refreshActiveServiceAccountTokens(ctx context.Context, refreshBefore time.Duration) {
	releaseLock, acquired, err := s.tryAcquireServiceAccountTokenRefreshLock(ctx)
	if err != nil {
		s.logger.Error("failed to acquire service account token refresh lock", "error", err)
		return
	}
	if !acquired {
		s.logger.Debug("skipping service account token refresh cycle (lock held by another replica)")
		return
	}
	defer releaseLock()

	accounts, err := s.queries.ListActiveServiceAccounts(ctx)
	if err != nil {
		s.logger.Error("failed to list active service accounts for token refresh", "error", err)
		return
	}

	now := time.Now()
	refreshed := 0

	for _, account := range accounts {
		// token_expiry is NOT NULL in schema, but guard anyway.
		if !account.TokenExpiry.Valid {
			continue
		}

		timeUntilExpiry := account.TokenExpiry.Time.Sub(now)
		if timeUntilExpiry > refreshBefore {
			continue
		}

		refreshToken := strings.TrimSpace(account.RefreshToken)
		if refreshToken == "" {
			s.logger.Warn("service account has no refresh token; skipping token refresh", "email", account.Email)
			continue
		}

		tokenResp, err := s.googleIntegrationOAuthClient.RefreshAccessToken(ctx, refreshToken)
		if err != nil {
			s.logger.Warn(
				"failed to refresh service account token",
				"email", account.Email,
				"expires_in", timeUntilExpiry.String(),
				"error", err,
			)
			continue
		}

		if tokenResp.AccessToken == "" {
			s.logger.Warn("token refresh returned empty access token", "email", account.Email)
			continue
		}

		expiry := google.CalculateExpiry(tokenResp.ExpiresIn)
		_, err = s.queries.UpdateServiceAccountTokens(ctx, db.UpdateServiceAccountTokensParams{
			ID:           account.ID,
			AccessToken:  tokenResp.AccessToken,
			TokenExpiry:  pgtype.Timestamptz{Time: expiry, Valid: true},
			RefreshToken: tokenResp.RefreshToken,
		})
		if err != nil {
			s.logger.Error("failed to persist refreshed service account token", "email", account.Email, "error", err)
			continue
		}

		refreshed++
		s.logger.Info(
			"refreshed service account token",
			"email", account.Email,
			"previous_expiry", account.TokenExpiry.Time.Format(time.RFC3339),
			"new_expiry", expiry.Format(time.RFC3339),
		)
	}

	if refreshed > 0 {
		s.logger.Info("service account token refresh cycle complete", "accounts_refreshed", refreshed)
	}
}

func (s *Server) tryAcquireServiceAccountTokenRefreshLock(ctx context.Context) (release func(), acquired bool, err error) {
	conn, err := s.pool.Acquire(ctx)
	if err != nil {
		return nil, false, fmt.Errorf("acquiring db connection for advisory lock: %w", err)
	}

	var locked bool
	err = conn.QueryRow(ctx, "SELECT pg_try_advisory_lock($1)", serviceAccountTokenRefreshLockKey).Scan(&locked)
	if err != nil {
		conn.Release()
		return nil, false, fmt.Errorf("acquiring advisory lock: %w", err)
	}

	if !locked {
		conn.Release()
		return nil, false, nil
	}

	release = func() {
		unlockCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		defer conn.Release()

		var unlocked bool
		if err := conn.QueryRow(unlockCtx, "SELECT pg_advisory_unlock($1)", serviceAccountTokenRefreshLockKey).Scan(&unlocked); err != nil {
			s.logger.Warn("failed to release service account token refresh lock", "error", err)
			return
		}
		if !unlocked {
			s.logger.Warn("service account token refresh lock was not held during unlock")
		}
	}

	return release, true, nil
}

func getEnvDurationWithDefault(key string, defaultValue time.Duration, logger interface {
	Warn(msg string, args ...any)
}) time.Duration {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return defaultValue
	}

	d, err := time.ParseDuration(raw)
	if err != nil {
		logger.Warn("invalid duration env var; using default", "key", key, "value", raw, "default", defaultValue.String())
		return defaultValue
	}

	return d
}

func getEnvBoolWithDefault(key string, defaultValue bool) bool {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return defaultValue
	}

	switch strings.ToLower(raw) {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	default:
		return defaultValue
	}
}
