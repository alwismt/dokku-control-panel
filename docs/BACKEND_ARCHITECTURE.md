# Backend architecture

The root Go module builds `backend/cmd/dokku-panel` into the existing `dokku-panel`
executable. Its `serve` and `executor` commands retain separate privilege and
configuration boundaries. Selectify-Go informed the organization and testing;
packages follow this application's actual responsibilities.

## Packages and dependency direction

- `app` constructs concrete dependencies and owns database, HTTP, SSH and job
  lifetimes. There is no global application registry.
- `api` registers the existing routes and groups handlers into feature files.
  `middleware` enforces authorization, selected-server context, origin checks and
  response security. `httpx` contains shared JSON, error, settled-result and SSE
  formatting. These preserve the frontend's existing wire contracts.
- `auth` owns setup, password verification, session rules and per-application
  authentication rate limits. Persistence is delegated to `repo`.
- `service` contains application/server workflows, auditing, monitoring and
  operation jobs. Simple reads can use repositories directly; command execution
  is never modeled as database persistence.
- `repo` owns SQLite queries and transaction operations for authentication,
  servers, activity, application metadata/deployments and jobs. `db` retains the
  existing connection settings and startup schema. `model` holds shared data.
- `dokku` interprets Dokku operations and output. `docker` performs Docker
  discovery. They use validated execution capabilities.
- `executor` owns the operation allowlist, argument validation, binary selection,
  safe command construction, local runner and privileged Unix-socket protocol.
  Its SSH adapter passes completed commands to `ssh`, which owns transport,
  connection pooling, session limits, reconnects and streaming. `ssh` has no
  dependency on executor policy, repositories or HTTP.
- `config`, `security`, `serverctx`, `validation` and `webembed` retain their
  configuration, encryption/redaction, selected-server, validation and SPA
  responsibilities. `testkit` provides isolated SQLite fixtures and an in-process
  SSH server for tests.

Concrete constructors are preferred. Functions provide replaceable execution
capabilities where useful in tests. Repositories are tested against real isolated
SQLite databases rather than mocked SQL.

## Resource lifecycle

HTTP request cancellation closes its stream without terminating shared SSH
connections or background jobs. Jobs capture their selected server and actor and
run under an application-owned context. During shutdown the application stops
new work, allows existing work to drain within the shutdown deadline, cancels
remaining work, joins workers and closes transports before closing SQLite.
Persisted interrupted jobs retain restart recovery and are never automatically
replayed.

## Compatibility and security

`make dev` runs Go on port `7290` and Vite on port `5173`. The API proxy
follows `PORT`, with an explicit `GO_API_URL` taking precedence. Direct `serve` startup
loads `.env` without overriding process variables.
The privileged executor reads only its dedicated process configuration. `make
build` still builds Svelte, synchronizes embedded assets and creates the same Go
executable. It serves the embedded frontend and API at `http://localhost:7290`
by default; `PORT` overrides the listener. Linux AMD64 and ARM64 targets remain
available.

The refactor introduces no SQLite schema migration, frontend change, dependency,
remote agent or managed-server installation. Authorization, privilege separation,
command validation, secret encryption, masking and explicitly authorized reveal
remain enforced. Existing SSH pooling/concurrency behavior is retained; dashboard
caching and new performance optimizations are outside this change.

## Verification

Run `go test ./...` and a backend build after each migration phase. Final checks
include `go test -race ./...`, `go vet ./...`, `make test`, `make build` and Linux
cross-compilation. Socket and SSH integration tests require permission to bind
local test sockets. API regressions cover authorization, secret boundaries,
selected-server isolation and operation recovery; repository tests cover
persistence and transaction rollback.
