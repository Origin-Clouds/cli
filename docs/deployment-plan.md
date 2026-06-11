# `oc deploy` — Deployment Plan

## Overview

The `oc deploy` command packages the user's project directory into a tarball,
uploads it to the Origin Clouds portal service, and deploys it as a Firecracker
microVM. The CLI blocks until the VM is running.

## User Flow

```
$ oc deploy
✔ Authenticated as auser
── Deployment Configuration ─────────────────
  Name:        my-project
  Environment: production
  Resources:
    CPU:    2 vCPUs
    Memory: 2048 MB
  Build:
    Command:    npm run build
    Entrypoint: ./dist/server.js
  Ports:
    - 8080/tcp
─────────────────────────────────────────────
Continue with this configuration? [Y/n]: Y

⏳ Packaging project...                          [create .tar.gz]
✔ Packaging complete (12.4 MB)
⏳ Uploading...                                   [multipart POST]
✔ Upload complete
⏳ Deploying on Firecracker...                    [poll status every 2s]
✔ Deployment complete

┌──────────────────────────────────────────────┐
│           Deployment Complete                │
├──────────────────────────────────────────────┤
│  ID:       dep_a1b2c3d4                      │
│  Name:     my-project                        │
│  Env:      production                        │
│  Status:   running                           │
│  URL:      https://my-project.oc.dev          │
│  Duration: 1m 23s                            │
└──────────────────────────────────────────────┘
```

## Configuration

### `orcl.toml` (project root)

Generated with defaults if absent — defaults are displayed on screen and user
confirms before deploying.

```toml
[deploy]
name = "{{directory-name}}"
env = "production"

[resources]
cpu = 2
memory = 2048

[build]
command = ""
entrypoint = ""

[[ports]]
port = 8080
protocol = "tcp"
```

### CLI Flags

| Flag | Env var | Description |
|------|---------|-------------|
| `--name` | `OC_DEPLOY_NAME` | Deployment name (default: directory name) |
| `--env`, `-e` | `OC_DEPLOY_ENV` | Environment: `production`, `staging`, `development` |
| `--memory`, `-m` | `OC_DEPLOY_MEMORY` | VM memory in MB |

CLI flags override values from `orcl.toml`.

### `.deployignore`

Standard `.gitignore` syntax. If absent, falls back to `.gitignore`. If neither
exists, all files are included (with a warning).

## Stages

| # | Stage | CLI Action | Portal API |
|---|-------|-----------|------------|
| 1 | Auth | `auth.GetValidAccessToken(client)` — auto-refresh if expired | — |
| 2 | Config | Load `orcl.toml`, merge flags, display, prompt confirm | — |
| 3 | Package | Walk directory, parse `.deployignore`/`.gitignore`, write `.tar.gz` to temp file | — |
| 4 | Upload | Multipart POST with tarball + fields | `POST /api/v1/deployments` |
| 5 | Deploy | Poll status every 2s (30 min timeout) | `GET /api/v1/deployments/{id}/status` |
| 6 | Result | Print result table with deployment ID and URL | — |

## Project Layout (CLI)

```
internal/
  auth/                              # existing, no changes
    client.go
    token.go
  deploy/
    tarball.go                       # directory → .tar.gz
    config.go                        # orcl.toml read/generate/merge/display
    client.go                        # upload + poll HTTP calls
    progress.go                      # spinner stage-manager
  cli/
    authcmd/                         # existing, no changes
    deploycmd/
      deploy.go                      # oc deploy command
main.go                              # wire deploy command
```

## Dependencies

```
github.com/briandowns/spinner        # spinner for progress stages
github.com/BurntSushi/toml           # orcl.toml parsing
github.com/sabhiram/go-gitignore     # .deployignore pattern matching
```

## Portal Service Changes

| File | Change |
|---|---|
| `models/deployment.go` | Refactor `SDKDeploymentRequest` for multipart; add `DeployUploadResponse`, `DeployStatusResponse` |
| `handlers/deployment.go` | Rewrite `CreateDeployment` for multipart (tarball + fields); implement `GetDeploymentStatus`, `CancelDeployment` |
| `internal/services/deployments/contracts.go` | Extend `Service` interface with upload + status methods |
| `internal/services/deployments/service.go` | Implement tarball storage, job creation, status tracking |
| `app/app.go` | Wire `DeploymentHandler` |
| `main.go` | Register `/api/v1/deployments` routes (JWT-protected) |
| `config/config.go` | Add deployment storage/config section |

## Error Handling

| Scenario | Behaviour |
|---|---|
| Not authenticated | Print `run 'oc auth login' first`, exit 1 |
| No ignore file found | Warn "no ignore file found, packaging all files", continue |
| Upload fails (network) | Retry 2x, then fail |
| Upload fails (401) | Prompt user to re-authenticate |
| Poll times out (30 min) | Print timeout + deployment ID for later check |
| User declines prompt | Clean exit, no files modified |

## Domain

All API and deployment URLs use `originclouds.app`.
