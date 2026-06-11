# CLI Auth Sessions (Browser-Based Login)

## Overview

Browser-based CLI login flow, modeled after [flyctl](https://github.com/superfly/flyctl). Allows a CLI tool to authenticate users by:

1. Creating a pending auth session on the server
2. Opening the user's browser to a verification URL
3. Having the user log in via the web UI
4. The CLI polls the server until the session is completed
5. The CLI receives a JWT token pair and persists it locally

## Flow

```mermaid
sequenceDiagram
    participant CLI
    participant Portal API
    participant Redis
    participant Browser
    participant Web App

    CLI->>Portal API: POST /auth/cli-sessions
    Portal API->>Redis: SET cli_session:{id} {"status":"pending"} TTL 15m
    Portal API-->>CLI: { session_id, verification_url }

    CLI->>Browser: Open verification_url in browser
    Browser->>Web App: GET /cli-auth?session_id=xxx

    Web App-->>Browser: Login page (email/OTP)
    Browser->>Portal API: POST /auth/signin
    Portal API-->>Browser: { session_id }
    Browser->>Portal API: POST /auth/verify-session
    Portal API-->>Browser: { token_pair }

    Browser->>Portal API: POST /auth/cli-sessions/{id}/complete
    Note over Portal API: Stores token_pair in Redis
    Portal API->>Redis: SET cli_session:{id} {"status":"completed",...}
    Portal API-->>Browser: { status: "completed" }

    loop Every 1s (up to 15 min)
        CLI->>Portal API: GET /auth/cli-sessions/{id}/status
        Portal API->>Redis: GET cli_session:{id}
        Redis-->>Portal API: {"status":"completed","access_token":"...",...}
        Portal API-->>CLI: { status: "completed", token_pair: {...} }
    end

    CLI->>CLI: Persist token_pair to ~/.config/originclouds/config.yml
    CLI->>Portal API: GET /profile/me (with Bearer token)
    Portal API-->>CLI: { user info }
    CLI-->>CLI: Print "Logged in as user@example.com"
```

## Redis Storage

| Key | Value | TTL |
|---|---|---|
| `cli_session:{uuid}` | `{"status":"pending"}` | 15 min |
| `cli_session:{uuid}` (after complete) | `{"status":"completed","user_id":"...","access_token":"...","refresh_token":"...","refresh_id":"..."}` | Removed after first poll (one-time delivery) |

No database migration needed — sessions are ephemeral and Redis-only.

## API Endpoints

### `POST /api/v1/auth/cli-sessions`

Creates a new pending CLI auth session.

**Response** `201`:
```json
{
  "status": "ok",
  "data": {
    "session_id": "uuid",
    "verification_url": "https://api.originclouds.dev/cli-auth?session_id=uuid"
  }
}
```

### `GET /api/v1/auth/cli-sessions/{id}/status`

Polls the status of a CLI session. The CLI should poll this every 1-2 seconds.

**Response** (pending) `200`:
```json
{
  "status": "ok",
  "data": {
    "status": "pending"
  }
}
```

**Response** (completed — one-time delivery, session is then deleted) `200`:
```json
{
  "status": "ok",
  "data": {
    "status": "completed",
    "token_pair": {
      "access_token": "eyJ...",
      "refresh_token": "eyJ...",
      "refresh_id": "uuid"
    }
  }
}
```

**Response** (expired/not found) `200`:
```json
{
  "status": "ok",
  "data": {
    "status": "expired"
  }
}
```

### `POST /api/v1/auth/cli-sessions/{id}/complete`

Called by the web frontend after the user successfully authenticates via the browser. Stores the JWT pair into the session so the CLI can retrieve it.

**Request**:
```json
{
  "user_id": "uuid",
  "token_pair": {
    "access_token": "eyJ...",
    "refresh_token": "eyJ...",
    "refresh_id": "uuid"
  }
}
```

**Response** `200`:
```json
{
  "status": "ok",
  "data": {
    "status": "completed"
  }
}
```

## Web Frontend Integration

The web app (separate repo) needs a page at `/cli-auth?session_id=xxx` that:

1. Shows a login prompt (email/OTP — existing flow)
2. After successful authentication, calls `POST /api/v1/auth/cli-sessions/{id}/complete` with the user's JWT pair
3. Displays "CLI authenticated! You may close this window."

## CLI Integration (Separate Repo)

The CLI tool should implement:

1. **Login command** (`oc auth login`):
   - `POST /auth/cli-sessions` → get session_id + verification_url
   - Open browser to verification_url
   - Poll `GET /auth/cli-sessions/{id}/status` every 1s (timeout 15 min)
   - On completion, persist `token_pair` to `~/.config/originclouds/config.yml`

2. **Token persistence**:
   - Config file: `~/.config/originclouds/config.yml` (permissions 0600)
   - Store `access_token`, `refresh_token`, `refresh_id`
   - Support `OC_ACCESS_TOKEN` env var override for CI

3. **Token auto-refresh**:
   - Before each API call, check if `access_token` is expired (decode JWT `exp` claim)
   - If expired, call `POST /auth/refresh-token` with the refresh token
   - Persist the new token pair
   - If refresh fails, prompt user to re-authenticate

4. **Logout** (`oc auth logout`):
   - Delete the config file

5. **Other commands**:
   - `oc auth whoami` — show current user info from `GET /profile/me`
   - `oc auth token` — print current access token (for debugging/CI)

## Files in This Repository

| File | Purpose |
|---|---|
| `models/cli.go` | DTOs for CLI session requests/responses |
| `internal/services/auth/contracts.go` | Added `CreateCLISession`, `PollCLISession`, `CompleteCLISession` to `Service` interface |
| `internal/services/auth/cli.go` | CLI session service implementation (Redis-backed) |
| `handlers/cli.go` | HTTP handlers for CLI session endpoints |
| `app/app.go` | Wiring: `CLIHandler` field + initialization |
| `main.go` | Route registration under `/api/v1/auth/` |
