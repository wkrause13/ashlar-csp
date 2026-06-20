//go:build integration

package slack

import (
	"context"
	"os"
	"testing"
)

func TestSlackClientIntegration(t *testing.T) {
	token := os.Getenv("SLACK_BOT_TOKEN")
	if token == "" {
		t.Skip("SLACK_BOT_TOKEN not set")
	}

	client := NewClient(token)
	ctx := context.Background()

	t.Run("GetUserInfo", func(t *testing.T) {
		// This requires a valid user ID from your workspace
		userID := os.Getenv("TEST_SLACK_USER_ID")
		if userID == "" {
			t.Skip("TEST_SLACK_USER_ID not set")
		}

		user, err := client.GetUserInfo(ctx, userID)
		if err != nil {
			t.Fatalf("GetUserInfo failed: %v", err)
		}

		if user.ID != userID {
			t.Errorf("expected user ID %q, got %q", userID, user.ID)
		}

		t.Logf("User: %s <%s>", user.RealName, user.Profile.Email)
	})
}
