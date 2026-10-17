# SvelteKit → Go migration notes

## What changed

- Backend logic moved from SvelteKit (`+page.server.ts`, form actions, `hooks.server.ts`) to Go (`backend/`).
- Frontend is a SvelteKit SPA (`adapter-static`) under `frontend/`.
- Production is a single Go binary: `./dokku-panel serve` (embedded SPA + `/api/*`).
- Development: Vite HMR on `:5173` proxies `/api` to Go on `:8080`.

## Compatibility

| Item                         | Status                                      |
| ---------------------------- | ------------------------------------------- |
| SQLite schema / data         | Preserved                                   |
| Better Auth password hashes  | Compatible (scrypt `salt:key`)              |
| Better Auth session cookies  | **Not** compatible — users must re-login    |
| SSE app logs URL             | Now `GET /api/apps/{name}/logs`             |
| Form actions                 | Replaced by JSON `/api/*` endpoints         |
| Privileged executor protocol | Unchanged (Node `executor/` still used)     |

## Verified in smoke test

- Setup token → create admin → login → list apps (fixtures)
- Embedded SPA `GET /` → 200
- `go test ./...` passes
- `pnpm build` (adapter-static) succeeds

## Remaining / unverified on a live Dokku host

- Full infrastructure correlation (nginx/docker/ss) parity with the old TS discoverer
- Host PostgreSQL cluster management UI paths
- Remote SSH server CRUD end-to-end against a real host
- Long-running operation job streaming under load
- Playwright e2e suite (still points at old assumptions; needs update)

## Legacy TypeScript server

Former `frontend/src/lib/server` sources were moved to `frontend/legacy-server/server`
as a reference during the port. They are not used at runtime. Remove once Go parity
is confirmed on production.
