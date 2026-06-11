package main

import (
	"context"
	"log"
	"os"

	"github.com/origin-clouds/orcl/internal/cli/authcmd"
	"github.com/origin-clouds/orcl/internal/cli/deploycmd"
	"github.com/urfave/cli/v3"
)

func main() {
	cmd := cli.Command{
		Name:  "orcl",
		Usage: "Origin Clouds CLI",
		Commands: []*cli.Command{
			authcmd.Command(),
			deploycmd.Command(),
		},
	}

	if err := cmd.Run(context.Background(), os.Args); err != nil {
		log.Fatal(err)
	}
}
