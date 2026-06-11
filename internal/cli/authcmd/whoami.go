package authcmd

import (
	"context"
	"fmt"

	"github.com/origin-clouds/orcl/internal/auth"
	"github.com/urfave/cli/v3"
)

func whoamiCommand(client *auth.Client) *cli.Command {
	return &cli.Command{
		Name:  "whoami",
		Usage: "Show current user information",
		Action: func(ctx context.Context, cmd *cli.Command) error {
			token, err := auth.GetValidAccessToken(client)
			if err != nil {
				return err
			}
			profile, err := client.GetProfile(token)
			if err != nil {
				return fmt.Errorf("failed to get profile: %w", err)
			}
			fmt.Printf("User ID:    %v\n", profile["id"])
			fmt.Printf("Username:   %v\n", profile["username"])
			if emailVerified, ok := profile["is_email_verified"]; ok {
				fmt.Printf("Email Verified: %v\n", emailVerified)
			}
			if accountType, ok := profile["account_type"]; ok {
				fmt.Printf("Account Type: %v\n", accountType)
			}
			return nil
		},
	}
}
