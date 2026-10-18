# Go backend migration

The SvelteKit frontend is a static SPA. All authentication, authorization, SQLite access, SSH,
Dokku command validation, and execution live in Go. The obsolete TypeScript backend has been removed.

## Runtime and compatibility

- `dokku-panel serve` serves embedded browser assets and the HTTP API as the unprivileged web user.
- `dokku-panel executor` runs separately as the executor user and listens on the existing Unix socket.
- The newline-delimited JSON socket protocol, unary results, streaming frames, operation allowlist,
  and executor environment settings are preserved. Golden tests retain the former Node contract.
- Existing SQLite data, encrypted SSH credentials, and Better Auth password hashes remain compatible.
  The earlier SvelteKit-to-Go session-cookie migration still requires one login.
- Node and pnpm are build tools only. No JavaScript server runs in production.

## Upgrade

Follow deploy/INSTALL.md. Install the binary and updated units, reload systemd, and restart both
services. The executor loads only its exported environment; never give it the web secret file.
No database migration is needed for the Go executor replacement.

## Browser boundary

The browser renders data and sends same-origin API requests. It has no SSH, database, or command
runner dependencies. Credentials submitted while adding a server are encrypted by Go and never
returned by server-list APIs. Environment values are masked by default, with an explicit audited
admin reveal. Generated production assets contain no private environment configuration or source maps.

## Still requires a live Dokku host

Infrastructure correlation, host PostgreSQL management, remote SSH CRUD, and systemd/sudo policy
should be exercised against the target installation. Local fixture and socket tests do not replace
that deployment smoke test.
