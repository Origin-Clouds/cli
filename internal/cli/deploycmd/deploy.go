package deploycmd

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/origin-clouds/orcl/internal/auth"
	"github.com/origin-clouds/orcl/internal/deploy"
	"github.com/urfave/cli/v3"
)

func Command() *cli.Command {
	return &cli.Command{
		Name:  "deploy",
		Usage: "Deploy the current directory to Origin Clouds",
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:    "name",
				Usage:   "Deployment name",
				Sources: cli.EnvVars("OC_DEPLOY_NAME"),
			},
			&cli.StringFlag{
				Name:    "env",
				Usage:   "Environment (production, staging, development)",
				Aliases: []string{"e"},
				Sources: cli.EnvVars("OC_DEPLOY_ENV"),
			},
			&cli.IntFlag{
				Name:    "memory",
				Usage:   "Memory in MB",
				Aliases: []string{"m"},
				Sources: cli.EnvVars("OC_DEPLOY_MEMORY"),
			},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			authClient := auth.NewClient()
			progress := deploy.NewProgress()

			token, err := auth.GetValidAccessToken(authClient)
			if err != nil {
				return err
			}
			fmt.Println("✔ Authenticated")

			root, err := os.Getwd()
			if err != nil {
				return fmt.Errorf("get working directory: %w", err)
			}

			cfgPath := deploy.ConfigFilePath(root)
			cfg, err := deploy.LoadConfig(cfgPath)
			if err != nil {
				if !os.IsNotExist(err) {
					return fmt.Errorf("load config: %w", err)
				}
				cfg = deploy.DefaultConfig(root)
			} else {
				fmt.Printf("Loaded configuration from %s\n", filepath.Base(cfgPath))
			}

			mergeFlags(cfg, cmd)
			fmt.Print(deploy.DisplayConfig(cfg))

			ok, err := deploy.ConfirmDeploy("")
			if err != nil {
				return err
			}
			if !ok {
				fmt.Println("Deployment cancelled")
				return nil
			}

			progress.StartStage("Packaging project")
			tmpFile, err := os.CreateTemp("", "oc-deploy-*.tar.gz")
			if err != nil {
				return fmt.Errorf("create temp file: %w", err)
			}
			tmpPath := tmpFile.Name()

			size, err := deploy.CreateTarball(root, tmpFile)
			tmpFile.Close()
			if err != nil {
				os.Remove(tmpPath)
				return fmt.Errorf("create tarball: %w", err)
			}
			sizeMB := float64(size) / (1024 * 1024)
			progress.CompleteStage(fmt.Sprintf("Packaging complete (%.1f MB)", sizeMB))

			deployClient := deploy.NewClient(token)

			progress.StartStage("Uploading")
			f, err := os.Open(tmpPath)
			if err != nil {
				os.Remove(tmpPath)
				return fmt.Errorf("open tarball: %w", err)
			}

			uploadResp, err := deployClient.Upload(ctx, f, size, cfg.Deploy.Name, cfg.Deploy.Env, cfg.Resources.Memory)
			f.Close()
			os.Remove(tmpPath)
			if err != nil {
				return fmt.Errorf("upload failed: %w", err)
			}
			progress.CompleteStage("Upload complete")

			progress.StartStage("Deploying on Firecracker")
			start := time.Now()
			deployID := uploadResp.DeploymentID

			ticker := time.NewTicker(2 * time.Second)
			defer ticker.Stop()
			timeout := time.After(30 * time.Minute)

			var finalStatus *deploy.DeployStatusResponse
		pollLoop:
			for {
				select {
				case <-ctx.Done():
					progress.FailStage("Deployment cancelled")
					return ctx.Err()
				case <-timeout:
					progress.FailStage("Deployment timed out")
					fmt.Printf("You can check status later with: oc deploy status %s\n", deployID)
					return fmt.Errorf("deployment timed out after 30 minutes")
				case <-ticker.C:
					status, err := deployClient.PollStatus(ctx, deployID)
					if err != nil {
						progress.FailStage("Status check failed")
						return fmt.Errorf("status check: %w", err)
					}
					if status.Progress > 0 {
						progress.UpdateMessage(fmt.Sprintf("%d%%", status.Progress))
					}
					switch status.Status {
					case "running":
						finalStatus = status
						break pollLoop
					case "failed":
						progress.FailStage("Deployment failed")
						return fmt.Errorf("deployment failed: %s", status.Message)
					case "building":
						continue
					default:
						continue
					}
				}
			}

			duration := time.Since(start).Round(time.Second)
			progress.CompleteStage("Deployment complete")

			printResult(finalStatus, cfg.Deploy.Name, duration)
			return nil
		},
	}
}

func mergeFlags(cfg *deploy.DeployConfig, cmd *cli.Command) {
	deploy.MergeFlags(cfg, cmd.String("name"), cmd.String("env"), int(cmd.Int("memory")))
}

func printResult(s *deploy.DeployStatusResponse, name string, dur time.Duration) {
	url := s.URL
	if url == "" {
		url = fmt.Sprintf("https://%s.originclouds.app", name)
	}

	fmt.Println()
	fmt.Println("┌──────────────────────────────────────────────┐")
	fmt.Println("│           Deployment Complete                │")
	fmt.Println("├──────────────────────────────────────────────┤")
	fmt.Printf("│  ID:       %-36s │\n", truncate(s.ID, 34))
	fmt.Printf("│  Name:     %-36s │\n", truncate(name, 34))
	fmt.Printf("│  Status:   %-36s │\n", s.Status)
	fmt.Printf("│  URL:      %-36s │\n", truncate(url, 34))
	fmt.Printf("│  Duration: %-36s │\n", dur)
	fmt.Println("└──────────────────────────────────────────────┘")
	fmt.Println()
}

func truncate(s string, n int) string {
	if len(s) > n {
		return s[:n-3] + "..."
	}
	return s
}
