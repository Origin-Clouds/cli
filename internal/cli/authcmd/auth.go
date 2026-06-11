package authcmd

import (
	"github.com/origin-clouds/orcl/internal/auth"
	"github.com/urfave/cli/v3"
)

func Command() *cli.Command {
	client := auth.NewClient()

	return &cli.Command{
		Name:  "auth",
		Usage: "Authenticate with Origin Clouds",
		Commands: []*cli.Command{
			loginCommand(client),
			logoutCommand(),
			whoamiCommand(client),
			tokenCommand(client),
		},
	}
}
