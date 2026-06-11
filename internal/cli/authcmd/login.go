package authcmd

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"time"

	"github.com/origin-clouds/orcl/internal/auth"
	"github.com/urfave/cli/v3"
)

func loginCommand(client *auth.Client) *cli.Command {
	return &cli.Command{
		Name:  "login",
		Usage: "Log in to Origin Clouds via browser",
		Action: func(ctx context.Context, cmd *cli.Command) error {
			if token := os.Getenv("OC_ACCESS_TOKEN"); token != "" {
				fmt.Println("Already authenticated via OC_ACCESS_TOKEN")
				return nil
			}
			if _, err := auth.LoadTokenPair(); err == nil {
				fmt.Println("Already logged in. Run 'oc auth logout' first to re-authenticate.")
				return nil
			}

			session, err := client.CreateCLISession()
			if err != nil {
				return fmt.Errorf("failed to create session: %w", err)
			}
			fmt.Printf("Opening browser to:\n  %s\n\n", session.VerificationURL)

			if err := openBrowser(session.VerificationURL); err != nil {
				fmt.Printf("Could not open browser automatically. Please visit:\n  %s\n\n", session.VerificationURL)
			}

			fmt.Println("Waiting for authentication to complete...")
			ticker := time.NewTicker(1 * time.Second)
			defer ticker.Stop()
			timeout := time.After(15 * time.Minute)

			for {
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-timeout:
					return fmt.Errorf("authentication timed out after 15 minutes")
				case <-ticker.C:
					pollResp, err := client.PollCLISession(session.SessionID)
					if err != nil {
						return fmt.Errorf("poll failed: %w", err)
					}
					switch pollResp.Status {
					case "pending":
						continue
					case "completed":
						if pollResp.TokenPair == nil {
							return fmt.Errorf("session completed but no token pair received")
						}
						if err := auth.SaveTokenPair(pollResp.TokenPair); err != nil {
							return fmt.Errorf("failed to save credentials: %w", err)
						}
						profile, err := client.GetProfile(pollResp.TokenPair.AccessToken)
						if err == nil {
							if username, ok := profile["username"]; ok {
								fmt.Printf("Logged in as %s\n", username)
								return nil
							}
						}
						fmt.Println("Successfully authenticated!")
						return nil
					case "expired":
						return fmt.Errorf("session expired: please try again")
					default:
						return fmt.Errorf("unknown session status: %s", pollResp.Status)
					}
				}
			}
		},
	}
}

func openBrowser(url string) error {
	switch runtime.GOOS {
	case "darwin":
		return exec.Command("open", url).Start()
	case "linux":
		return exec.Command("xdg-open", url).Start()
	case "windows":
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
	default:
		return fmt.Errorf("unsupported platform: %s", runtime.GOOS)
	}
}
