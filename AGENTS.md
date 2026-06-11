# orcl — Origin Clouds CLI

Go CLI for authenticating with and deploying projects to Origin Clouds.

## Toolchain

- **Go 1.26.1**, module `github.com/origin-clouds/orcl`
- CLI framework: `github.com/urfave/cli/v3` v3.9.0
- `github.com/briandowns/spinner` — terminal spinners for progress display
- `github.com/BurntSushi/toml` — TOML config parsing (`orcl.toml`)
- `github.com/sabhiram/go-gitignore` — `.gitignore`/`.deployignore` matching for tarball creation
- `gopkg.in/yaml.v3` — YAML for credential storage (`~/.config/originclouds/config.yml`)

## Commands

```sh
go run .                    # prints usage (no subcommand)
go run . auth login         # browser-based OAuth login
go run . auth logout        # remove stored credentials
go run . auth whoami        # show current user profile
go run . auth token         # print access token (debug/CI)
go run . deploy             # deploy current directory to Origin Clouds
go build -o orcl .          # build binary
go test ./...               # run tests (none exist yet)
go vet ./...                # static analysis
go fmt ./...                # format
```

## Project layout

```
main.go                  # entrypoint — wires auth + deploy subcommands
internal/
  auth/                  # API client, token storage/refresh, session polling
    client.go            #   HTTP client for auth API (sessions, tokens, profile)
    token.go             #   YAML-based credential persistence, JWT expiry checks
  cli/
    authcmd/             # "auth" subcommand tree
      auth.go            #   parent command wiring
      login.go           #   browser-based device-code login
      logout.go          #   credential removal
      token.go           #   access token display
      whoami.go          #   user profile display
    deploycmd/           # "deploy" subcommand
      deploy.go          #   packaging → upload → poll → result flow
  deploy/                # deployment logic
    client.go            #   HTTP client for deploy upload/status API
    config.go            #   orcl.toml loading, flag merging, display
    progress.go          #   spinner-based stage tracking
    tarball.go           #   gitignore-aware tarball packaging
  config/                # (empty, reserved)
  logger/                # (empty, reserved)
cmd/                     # (empty, reserved)
pkg/                     # (empty, reserved)
helpers/                 # (empty, reserved)
docs/                    # design docs
  cli_auth_sessions.md
  deployment-plan.md
  upload_deploy.md
```

## Config

- **Deployment config**: `orcl.toml` in project root (TOML — deploy name, env, resources, build, ports)
- **Credentials**: `~/.config/originclouds/config.yml` (YAML — access/refresh tokens)
- **Env overrides**: `OC_API_URL`, `OC_ACCESS_TOKEN`, `OC_DEPLOY_NAME`, `OC_DEPLOY_ENV`, `OC_DEPLOY_MEMORY`

## State

- No tests, no CI, no Makefile, no Dockerfile
- Git repo initialized (no commits yet)
- `.gitignore` excludes `bin/`
- Pre-built binary at `bin/orcl`
