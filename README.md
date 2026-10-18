# Dokku Control Panel

A self-hosted web admin UI for a single [Dokku](https://dokku.com) server (target: **Dokku
0.38.31**). Manage applications, processes, environment variables, domains, TLS (Let's Encrypt),
datastores (postgres / redis / mysql / mariadb), live logs and an audit trail from the browser.

**Architecture:** a **Go** HTTP server serves the API and an embedded **Svelte 5** SPA.
The browser-facing process stays unprivileged; Dokku calls go through a separate allowlisted
**executor**. See [Security](#security).

## Features

- Applications: list/search, create, start / stop / restart / rebuild, scale, delete
- Environment variables (masked; audited reveal), domains, TLS via Let's Encrypt
- Live application logs (Server-Sent Events) and datastore log snapshots
- Datastores: create, link/unlink, info, logs, delete
- Multi-server SSH targets, Docker discovery, activity log, single admin role
- First-run setup via a one-time token; public sign-up is disabled

## Stack

| Area       | Choice                                                                 |
| ---------- | ---------------------------------------------------------------------- |
| Backend    | Go (`net/http`), SQLite (`modernc.org/sqlite`), embedded SPA           |
| Frontend   | SvelteKit 3 + Svelte 5 (SPA / `adapter-static`), Tailwind, shadcn-svelte |
| Auth       | Go sessions (Better Auth–compatible password hashes / SQLite tables)   |
| Executor   | Go allowlisted helper over Unix socket (`dokku-panel executor`)              |
| Tests      | `go test` (including executor), Vitest, Playwright                                |

## Development

Requirements: **Go ≥ 1.24**, **Node.js ≥ 24**, **pnpm**.

```sh
cp .env.example .env
# BETTER_AUTH_SECRET=$(openssl rand -base64 32)
# USE_FIXTURES=true
# ORIGIN=http://localhost:5173

cd frontend && pnpm install && cd ..
make dev
```

- Vite HMR: http://localhost:5173 (proxies `/api` → Go `:7290`)
- Go API: http://127.0.0.1:7290

Set `PORT` to use another backend port; the development proxy follows it.
`GO_API_URL` can explicitly override the development proxy target.

`USE_FIXTURES=true` serves in-memory fake Dokku data when `NODE_ENV` is not `production`.
Production units explicitly set `USE_FIXTURES=false`.

### First login

1. Start with `make dev` and open the app → redirected to `/setup`.
2. `cat data/setup.token`
3. Create the administrator (password 12–128 chars).

### Makefile

| Target              | What it does                                      |
| ------------------- | ------------------------------------------------- |
| `make dev`          | Go API + Vite HMR                                 |
| `make build`        | Frontend build + embed + Go binary `./dokku-panel` |
| `make build-all`    | Linux AMD64 + ARM64 binaries                      |
| `make test`         | Go tests (+ frontend/executor when available)     |

### Production binary

```sh
make build
./dokku-panel serve
```

The executable serves the embedded frontend and API at [http://localhost:7290](http://localhost:7290)
by default. Set `PORT` to change the listener and `ORIGIN` when using a different public URL.

Both runtime services use the same Go binary: `dokku-panel serve` and `dokku-panel executor`.
Node.js and pnpm are required only for frontend development and builds. The executor reads
exported executor settings; it does not load the web app’s `.env` or require its secrets.

## Layout

```
frontend/     SvelteKit SPA (adapter-static)
backend/      Go server, APIs, auth, services, privileged socket executor
deploy/       systemd + Nginx samples
scripts/      install.sh
Makefile
```

## Backend architecture

See [backend architecture](docs/BACKEND_ARCHITECTURE.md) for package responsibilities, dependency wiring, lifecycle management, and verification commands.

## Security

The web process must **never** run as root and must not be in the `docker`/`dokku` groups.
See [docs/SECURITY_MODEL.md](docs/SECURITY_MODEL.md) and [deploy/INSTALL.md](deploy/INSTALL.md).

## Migration notes

- Existing SQLite databases and Better Auth password hashes remain valid.
- Existing Better Auth **signed session cookies** are not accepted; users re-login once.
- Form actions were replaced by `/api/*` JSON endpoints; SSE log URLs are unchanged.
- Infrastructure correlation / host-postgres depth may still need parity testing against a live Dokku host.

## License

Private / see repository owner.
