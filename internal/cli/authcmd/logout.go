package authcmd

import (
	"context"
	"fmt"

	"github.com/origin-clouds/orcl/internal/auth"
	"github.com/urfave/cli/v3"
)

func logoutCommand() *cli.Command {
	return &cli.Command{
		Name:  "logout",
		Usage: "Log out and remove stored credentials",
		Action: func(ctx context.Context, cmd *cli.Command) error {
			if err := auth.DeleteTokenPair(); err != nil {
				return fmt.Errorf("failed to log out: %w", err)
			}
			fmt.Println("Logged out")
			return nil
		},
	}
}
