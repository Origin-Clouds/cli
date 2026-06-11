package authcmd

import (
	"context"
	"fmt"

	"github.com/origin-clouds/orcl/internal/auth"
	"github.com/urfave/cli/v3"
)

func tokenCommand(client *auth.Client) *cli.Command {
	return &cli.Command{
		Name:  "token",
		Usage: "Print the current access token (for debugging/CI)",
		Action: func(ctx context.Context, cmd *cli.Command) error {
			token, err := auth.GetValidAccessToken(client)
			if err != nil {
				return err
			}
			fmt.Println(token)
			return nil
		},
	}
}
