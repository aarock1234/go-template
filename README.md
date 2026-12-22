# go-template

<!-- [setup] -->

![Go](https://img.shields.io/badge/Go-1.27-00ADD8?logo=go&logoColor=white)
![License](https://img.shields.io/badge/License-Elastic_2.0-blue)
![CI](https://github.com/aarock1234/go-template/actions/workflows/ci.yaml/badge.svg)

An opinionated Go project template for scraper, bot, and service workloads. Batteries included: a TLS-fingerprinted HTTP client via [`fphttp`](https://github.com/aarock1234/fphttp), an HTTP server with graceful shutdown, exponential backoff, bounded concurrency, crash-safe file-backed state, PostgreSQL, and structured logging.

## Quick Start

Install [`gonew`](https://pkg.go.dev/golang.org/x/tools/cmd/gonew):

```bash
go install golang.org/x/tools/cmd/gonew@latest
```

Scaffold a new project, which clones the template and rewrites all import paths to your module name:

```bash
gonew github.com/aarock1234/go-template@latest github.com/you/myproject
```

Then choose the features you need. Setup removes the rest, strips its markers, renames `cmd/template` to your module name, tidies modules, and deletes itself:

```bash
make setup                                          # interactive
make setup ARGS="-y"                                # accept every default
make setup ARGS="-y -server=false -packages=retry"  # scraper only, keep pkg/retry
```

Flags: `-name`, `-server`, `-client`, `-docker`, `-postgres` (default `true`), `-postgres-hosting` (`docker` or `external`), `-packages` (comma-separated: `worker`, `retry`, `state`, `cycle`, `fake`, `ptr`), and `-y` to skip the form.

<!-- [/setup] -->

## Setup

**Prerequisites:**

- [Go 1.27+](https://go.dev/dl/). Development tools run through `go run` at pinned versions.
- [Docker](https://docs.docker.com/get-docker/) for the container and bundled database targets. <!-- [docker] -->

1. Replace `pkg/template` with your own domain logic <!-- [client] -->
1. Wire your services in `cmd/template/main.go`
1. Add migrations with `make migrate-new name=<name>`, queries to `pkg/db/queries/`, then run `make generate` <!-- [postgres] -->
1. Copy and configure your environment:

```bash
cp .env.example .env
```

## Running

<!-- [postgres-docker] -->

Optionally start the bundled PostgreSQL on localhost:5432:

```bash
make db
```

<!-- [/postgres-docker] -->

Locally:

```bash
make dev
```

<!-- [docker] -->

With Docker Compose:

```bash
make up     # build and start in the background
make watch  # or: hot reload on file changes
```

<!-- [/docker] -->

The entrypoint runs each enabled workload concurrently: the HTTP server until it receives `SIGINT` or `SIGTERM`, and the client workload once. If either fails, the other is stopped and the process exits non-zero.

## Project Structure

| Path              | Purpose                                                                |
| ----------------- | ---------------------------------------------------------------------- |
| `cmd/setup/`      | interactive feature selection (deletes itself)                         | <!-- [setup] -->
| `cmd/template/`   | entrypoint: config, dependencies, workloads                            |
| `pkg/apperr/`     | application error types and sentinels                                  | <!-- [server] -->
| `pkg/client/`     | fphttp client: TLS/HTTP2 fingerprints, cookies, redirects, proxies     | <!-- [client] -->
| `pkg/cycle/`      | thread-safe round-robin file-backed line rotation                      | <!-- [cycle] -->
| `pkg/db/`         | PostgreSQL pool, sqlc queries, transactions, advisory locks, pg errors | <!-- [postgres] -->
| `pkg/env/`        | .env loader and struct-tag config parsing                              |
| `pkg/fake/`       | fake data generation                                                   | <!-- [fake] -->
| `pkg/handler/`    | HTTP handlers, liveness and readiness probes                           | <!-- [server] -->
| `pkg/log/`        | slog with tint/JSON output and request-scoped context values           |
| `pkg/middleware/` | request ID, request logging, panic recovery                            | <!-- [server] -->
| `pkg/ptr/`        | nil-safe pointer helpers                                               | <!-- [ptr] -->
| `pkg/respond/`    | strict JSON request decoding and response helpers                      | <!-- [server] -->
| `pkg/retry/`      | exponential backoff with full jitter, `After` delays, and `DoValue`    | <!-- [retry] -->
| `pkg/service/`    | business logic behind consumer-defined interfaces                      | <!-- [server] [postgres] -->
| `pkg/state/`      | file-backed JSON state with locking and atomic saves                   | <!-- [state] -->
| `pkg/template/`   | example client workload (replace this)                                 | <!-- [client] -->
| `pkg/worker/`     | bounded-concurrency primitives (fail-fast and continue-on-error)       | <!-- [worker] -->
| `Dockerfile`      | multi-stage: dev, builder (multi-arch), production (Alpine, non-root)  | <!-- [docker] -->
| `compose.yaml`    | app and PostgreSQL with docker compose watch                           | <!-- [docker] -->
| `Makefile`        | run `make` to list targets                                             |

## Development

| Command         | Description                           |
| --------------- | ------------------------------------- |
| `make dev`      | Run the application                   |
| `make build`    | Compile the binary to `bin/template`  |
| `make lint`     | Static analysis via golangci-lint     |
| `make format`   | Format with gofmt and goimports       |
| `make fix`      | Modernize code via `go fix`           |
| `make test`     | Run tests with the race detector      |
| `make generate` | Run code generation (`sqlc generate`) | <!-- [postgres] -->

<!-- [postgres] -->

### Database

| Command                        | Description                            |
| ------------------------------ | -------------------------------------- |
| `make db`                      | Start PostgreSQL only (localhost:5432) | <!-- [postgres-docker] -->
| `make db-down`                 | Stop PostgreSQL                        | <!-- [postgres-docker] -->
| `make migrate`                 | Apply migrations                       |
| `make migrate-down`            | Roll back the last migration           |
| `make migrate-new name=<name>` | Create a migration file                |

To use an external database, set `DATABASE_URL` in `.env`.

<!-- [/postgres] -->

<!-- [docker] -->

### Docker

| Command      | Description                         |
| ------------ | ----------------------------------- |
| `make up`    | Build and start the stack           |
| `make down`  | Stop the stack                      |
| `make watch` | Hot reload via docker compose watch |

<!-- [/docker] -->

<!-- [server] -->

### HTTP Endpoints

| Route              | Description                               |
| ------------------ | ----------------------------------------- |
| `GET /livez`       | Liveness: the process is serving requests |
| `GET /readyz`      | Readiness: the database answers a ping    | <!-- [postgres] -->
| `GET /api/example` | Example handler backed by a sqlc query    | <!-- [postgres] -->

<!-- [/server] -->

### Releases

Pushing a `v*.*.*` tag runs the CI checks and publishes a GitHub Release with generated notes:

```bash
git tag v1.2.3
git push origin v1.2.3
```

## Configuration

Configured via environment variables, loaded from `.env` when present. Process environment variables take precedence.

| Variable           | Required | Default | Description                                                                   |
| ------------------ | -------- | ------- | ----------------------------------------------------------------------------- |
| `LOG_LEVEL`        | No       | `info`  | `debug`, `info`, `warn`, `error`                                              |
| `LOG_FORMAT`       | No       | `auto`  | `auto` (text on TTY, json otherwise), `text`, `json`                          |
| `PROXY`            | No       | none    | Client proxy URL (`http://user:pass@host:port`, `socks5h://...`) or shorthand | <!-- [client] -->
| `DATABASE_URL`     | Yes      | none    | PostgreSQL connection string                                                  | <!-- [postgres] -->
| `PORT`             | No       | `8080`  | HTTP server port                                                              | <!-- [server] -->
| `READ_TIMEOUT`     | No       | `10s`   | Server read timeout                                                           | <!-- [server] -->
| `WRITE_TIMEOUT`    | No       | `10s`   | Server write timeout                                                          | <!-- [server] -->
| `SHUTDOWN_TIMEOUT` | No       | `10s`   | Graceful shutdown deadline                                                    | <!-- [server] -->

<!-- [client] -->

The HTTP client sends requests as the newest Chrome release on Windows and
verifies TLS certificates. Select another release with `client.WithBrowser`,
`client.WithPlatform`, and `client.WithBrowserVersion`, or pass a profile from
`http.NewProfile` that you have edited to `client.WithProfile`. Unknown
browsers, platforms, and versions return errors.

`Do` sends a request as a page load. Set `req.Destination` and `req.Initiator`
to send it as a `fetch()`, script, or image instead; fphttp derives the
`Sec-Fetch-*`, `Origin`, `Referer`, and `Accept` headers, the header order, and
the cookie rules from them. The template keeps its own cookie jar (with
`SnapshotCookies` / `RestoreCookies` for persistence), cookie serializer, and
dynamic proxy configuration (`WithProxy`, `SetProxy`, `WithTimeout`,
`WithCheckRedirect`, `WithCookieJar`). `client.WithDefaultHeaderOverrides`
replaces headers on every request; an empty value suppresses a header.

Enable `client.WithInsecureSkipVerify(true)` only for targets that require it.

<!-- [/client] -->

## License

[Elastic License 2.0](LICENSE)
