package main

import (
	"fmt"
	"os"
	"time"

	"github.com/spf13/cobra"

	"github.com/solo-io/customer360/internal/auth"
)

func newDevTokenCmd() *cobra.Command {
	var email, name, role, tenantID string
	var duration time.Duration

	cmd := &cobra.Command{
		Use:   "dev-token",
		Short: "Generate a JWT token for development/testing",
		Long: `Generate a valid JWT token for API access during development.

This command creates a signed JWT token using the JWT_SECRET environment variable.
The token can be used to authenticate API requests without going through OAuth.

Examples:
  # Generate a token for a dev user
  c360 dev-token --email dev@solo.io

  # Generate an admin token
  c360 dev-token --email admin@solo.io --role admin

  # Use the token with curl
  curl -H "Cookie: auth_token=<token>" http://localhost:8080/api/companies`,
		Run: func(cmd *cobra.Command, args []string) {
			jwtSecret := cfg.JWTSecret
			if jwtSecret == "" {
				logger.Error("JWT_SECRET environment variable is required")
				os.Exit(1)
			}

			jwtManager := auth.NewJWTManager(jwtSecret, duration)
			token, expiresAt, err := jwtManager.GenerateToken(email, name, "", role, tenantID)
			if err != nil {
				logger.Error("failed to generate token", "error", err)
				os.Exit(1)
			}

			fmt.Println("Generated JWT Token:")
			fmt.Println()
			fmt.Println(token)
			fmt.Println()
			fmt.Println("Token Details:")
			fmt.Printf("  Email:   %s\n", email)
			fmt.Printf("  Name:    %s\n", name)
			fmt.Printf("  Role:    %s\n", role)
			fmt.Printf("  Tenant:  %s\n", tenantID)
			fmt.Printf("  Expires: %s\n", expiresAt.Format(time.RFC3339))
			fmt.Println()
			fmt.Println("Usage with curl:")
			fmt.Printf("  curl -H \"Cookie: auth_token=%s\" http://localhost:8080/api/...\n", token)
			fmt.Println()
			fmt.Println("Or export for convenience:")
			fmt.Printf("  export AUTH_TOKEN='%s'\n", token)
			fmt.Println("  curl -H \"Cookie: auth_token=$AUTH_TOKEN\" http://localhost:8080/api/...")
		},
	}

	cmd.Flags().StringVarP(&email, "email", "e", "dev@solo.io", "Email address for the token")
	cmd.Flags().StringVarP(&name, "name", "n", "Dev User", "Display name for the token")
	cmd.Flags().StringVarP(&role, "role", "r", "admin", "Role (admin, user, pending)")
	cmd.Flags().StringVarP(&tenantID, "tenant", "t", "solo-io", "Tenant ID for multi-tenancy")
	cmd.Flags().DurationVarP(&duration, "duration", "d", 7*24*time.Hour, "Token validity duration")

	return cmd
}
