# Dokku Control Panel – Security Model

Target: Dokku **0.38.31**. This document describes who can do what, which Dokku operations the UI
may perform, and which operations are deliberately impossible to reach through it.

## 1. Threat model in one paragraph

Dokku Control Panel is an admin tool for a host where `dokku` is effectively root-equivalent (it can run
containers, mount volumes, install plugins). The browser-facing web process is the most exposed
component, so it is treated as **untrusted relative to Dokku**: a bug in it (XSS, SSRF, injection,
dependency compromise) must not be able to turn into arbitrary command execution on the host. The
design therefore (a) only ever runs a fixed **allowlist** of Dokku commands with validated
arguments, (b) can route them through a separate **executor** process that holds the privileges,
and (c) never puts secrets in logs or the database.

## 2. Components and privileges

```
 Browser ──HTTPS──▶ Go web server (unprivileged user, e.g. `dokku-panel`)
                       │  middleware: headers, session, route protection, rate limits
                       │  services → dokku client → executor Unix socket
                       │
                       │  (EXECUTOR_SOCKET set)        (EXECUTOR_SOCKET unset)
                       ▼                                ▼
              Unix socket (0660)                  Go runner runs the same allowlisted
                       │                          commands as the web user
                       ▼
              executor/ (privileged user)  ──execFile, shell:false──▶  dokku 0.38.31
```

| Component     | Runs as                                   | Can                                                               |
| ------------- | ----------------------------------------- | ----------------------------------------------------------------- |
| Go web server | dedicated unprivileged user               | read/write its SQLite DB and `data/`; talk to the executor socket |
| Executor      | user allowed to run `dokku` (see §6)      | run **only** the allowlisted operations below                     |
| Dokku         | `dokku` system user (via the `dokku` CLI) | everything Dokku can do (never exposed directly)                  |

**Recommended production setup:** run the executor under a user that may execute the `dokku` binary,
create a group that contains _only_ the web app user, and set `EXECUTOR_SOCKET_GID` to it. The web
process then has **no** Dokku privileges of its own. Using no executor (`EXECUTOR_SOCKET` unset) is
supported for simple/dev setups, but then the web process user itself must be able to run `dokku`
and a compromise of the web app is a compromise of Dokku (still limited to the allowlist, because
the allowlist is enforced in the web code too).

### Defence in depth for every command

1. **Zod validation** in the web app (`src/lib/server/dokku/validation.ts`,
   `executor/validation.ts`) – strict objects, unknown fields rejected.
2. **argv builders** (`executor/operations.ts`) – the only way to obtain an argv; `assertSafeArgv`
   checks the final array (command shape, no NUL, no empty elements).
3. **Independent re-validation in the executor** (`executor/src/validators`) – zero-dependency,
   written separately so a bug in one implementation does not become a hole in both. A parity test
   (`executor-parity.test.ts`) fails if the two allowlists or their argv output drift.
4. **`execFile`/`spawn` with `shell: false`**, argument arrays only, **fixed `DOKKU_BIN`**, minimal
   environment (no inherited secrets), timeout and `maxBuffer` on every call.
5. Identifiers (app, service, process, domain) must **start with an alphanumeric** so they can never
   be parsed as a flag (`--force`, `-t`, …). Config entries are always passed as one `KEY=VALUE`
   element, so a value can never become an option either.

## 3. Authentication and sessions

- Better Auth, email + password. **Public sign-up is disabled** (`disableSignUp: true`); the
  `/api/auth/sign-up/*` and `/delete-user` paths are additionally blocked in `hooks.server.ts`.
- **First admin**: while no user exists a random 256-bit token is written to `SETUP_TOKEN_FILE`
  (mode `0600`). `/setup` accepts it exactly once: tokens are compared in constant time, attempts
  are rate-limited per IP, creation is serialised, and after the first user exists the token file
  is deleted and `/setup` redirects to `/login` forever. The token is never logged (only its path).
- Passwords: 12–128 characters. Sessions: 12 h lifetime, `httpOnly`, `SameSite=Lax`, `Secure` +
  HSTS when `ORIGIN` is `https://`, cookie prefix `dokku-panel`, no cookie cache (revocation is
  immediate).
- Login brute-force protection: per-IP (5 failures / 15 min) **and** per-account (10 / 15 min)
  limiters in memory (`security/rate-limit.ts`), plus Better Auth's own rate limiter. Applies to
  both `/api/auth/sign-in/email` (hook) and form actions using `loginWithPassword`. In-memory ⇒
  per process; use a shared store if you ever run several instances. Behind a reverse proxy make
  sure the client address seen by SvelteKit is the real one (adapter-node `ADDRESS_HEADER` /
  `XFF_DEPTH`), otherwise all users share one bucket.
- **Authorization**: the hook enforces "signed in **and** `role === 'admin'`" for everything except
  `/login`, `/setup` (only before setup) and an allowlist of `/api/auth/*` endpoints. Routes and
  actions that perform privileged work must also call `requireAdmin(event)`
  (`src/lib/server/auth/permissions.ts`). The `role` column is server-assigned (`input: false`).
- CSRF: SvelteKit's origin check for form posts, Better Auth's origin check, and an explicit
  `Origin` check for state-changing `/api/*` requests.

## 4. Browser-facing hardening

Set in `hooks.server.ts` on every response: `X-Frame-Options: DENY`, `X-Content-Type-Options:
nosniff`, `Referrer-Policy: same-origin`, `Permissions-Policy` (everything off),
COOP/CORP `same-origin`, HSTS (https origins), `Cache-Control: private, no-store` for API and
authenticated responses. CSP: in production builds SvelteKit emits a nonce/hash-based policy
configured in `vite.config.ts` (`script-src 'self'`, no inline script allowance, `frame-ancestors
'none'`, `object-src 'none'`, …); API responses get `default-src 'none'`; the dev server falls back
to a relaxed policy for HMR.

## 5. Secrets handling

- **Environment variable values are never listed.** `config:show` output is reduced to names by the
  parser (`parseConfigKeys`); the UI model (`EnvVar`) carries only `name` + a fixed-width mask.
  The single path that returns a value is `revealApplicationEnv` (admin only, explicit, audited by
  key _name_).
- `config:set` values travel as one argv element; Linux exposes argv of running processes in
  `/proc/<pid>/cmdline` to the same user (and root) for the duration of the command. This is
  inherent to Dokku's CLI and is why the executor should run under a dedicated user.
- The activity log, security audit and executor audit log record **names only** (keys, apps,
  domains) – never values, stdout, stderr, passwords or tokens. `security/redact.ts` scrubs metadata
  (sensitive key names, `scheme://user:pass@`, bearer tokens, `*_PASSWORD=…`) before it is
  persisted, and error messages are scrubbed before they leave the server layer.
- Service `*:info` output is parsed and DSNs/passwords are masked before returning.
- `DOKKU_*` variables are reserved: they cannot be read or written through the UI.
- Child processes get a minimal environment, so `BETTER_AUTH_SECRET` etc. never reach Dokku.
- Fixture data (`USE_FIXTURES`) is gated twice – `USE_FIXTURES === true` **and**
  `NODE_ENV !== 'production'` – and the runtime logs a loud warning when active.

## 6. Executor (`executor/`)

- Newline-delimited JSON over a Unix domain socket, one request per connection; request size,
  idle time, concurrency (16) and per-operation timeout/output limits are bounded.
- Only operations in `executor/src/operations` exist. Unknown operation ⇒ `NOT_ALLOWED`; invalid
  args ⇒ `VALIDATION`; both are audited as `rejected`.
- Streaming (`logs.follow`): the child runs in its own process group and is killed when the client
  socket closes, the 15-minute lifetime expires, or the executor shuts down.
- **Access control:** socket file mode `0660` (the server refuses to start if "other" has any
  access or the configured mode would allow it), directory `0750`, optional group via
  `EXECUTOR_SOCKET_GID`. Stale sockets are only removed if nothing answers on them and the path
  really is a socket.
- **SO_PEERCRED:** Node's `net` API cannot read `SO_PEERCRED`, so per-connection uid/gid/pid
  verification is **not implemented** (`executor/src/peer.ts` returns "unverified" and the audit
  log says so). Filesystem permissions give the equivalent guarantee (only the web user and root can
  connect). If you need kernel-verified peer checks, use systemd socket activation with
  `SocketUser=`/`SocketGroup=`/`SocketMode=`, or replace `getPeerCredentials` with a native helper
  and make the executor fail closed.
- Audit log (`EXECUTOR_AUDIT_LOG`, JSON lines, `0640`, also mirrored to stdout): time, request id,
  operation, audit-safe params, outcome, exit code, duration, claimed actor, whether the peer was
  verified. The `actor` string is supplied by the web app and is informational only.
- Giving the executor user access to `dokku`: the `dokku` wrapper switches to the `dokku` system
  user via `sudo`. Prefer a sudoers rule that allows exactly `dokku` for the executor user
  (`executoruser ALL=(dokku) NOPASSWD: /usr/bin/dokku` style rules are distribution-specific; test
  it) over running the executor as root.

## 7. Allowlisted operations (Dokku 0.38.31)

All operations are non-interactive and take validated identifiers only.

| Operation (`op`)                                 | Dokku command (argv)                                             | Mutating |
| ------------------------------------------------ | ---------------------------------------------------------------- | :------: |
| `version`                                        | `version`                                                        |    –     |
| `report`                                         | `report`                                                         |    –     |
| `plugin.list`                                    | `plugin:list`                                                    |    –     |
| `plugin.install` (stream)                        | `plugin:install <hardcoded-url> <plugin>` (postgres/redis/mysql/mariadb only) | ✔ |
| `apps.list` / `apps.exists`                      | `apps:list` / `apps:exists <app>`                                |    –     |
| `apps.create` (stream)                           | `apps:create <app>`                                              |    ✔     |
| `apps.destroy` (stream)                          | `apps:destroy <app> --force`                                     |    ✔     |
| `ps.report`                                      | `ps:report [<app>]`                                              |    –     |
| `ps.scale.show`                                  | `ps:scale <app>`                                                 |    –     |
| `ps.scale.set`                                   | `ps:scale <app> <proc>=<n>…` (0–100 per type, ≤20 types)         |    ✔     |
| `ps.restart` / `ps.stop` / `ps.start`            | `ps:restart <app> [<proc>]` / `ps:stop <app>` / `ps:start <app>` |    ✔     |
| `ps.rebuild`                                     | `ps:rebuild <app>` (rebuild from last deployed source + redeploy) |    ✔     |
| `config.show`                                    | `config:show <app>` (names only leave the server layer)          |    –     |
| `config.get`                                     | `config:get <app> <KEY>` (explicit reveal, audited)              |    –     |
| `config.set`                                     | `config:set [--no-restart] <app> KEY=VALUE…` (≤50, ≤16 KiB)      |    ✔     |
| `config.unset`                                   | `config:unset [--no-restart] <app> KEY…`                         |    ✔     |
| `domains.report`                                 | `domains:report [<app>]`                                         |    –     |
| `domains.add` / `domains.remove` / `domains.set` | `domains:add\|remove\|set <app> <domain>…` (≤20)                 |    ✔     |
| `logs.tail`                                      | `logs <app> -n <1–1000> [-p <proc>]`                             |    –     |
| `logs.follow` (stream)                           | `logs <app> -t -n <1–1000> [-p <proc>]`                          |    –     |
| `service.list` / `service.info`                  | `<plugin>:list` / `<plugin>:info <name>`                         |    –     |
| `service.logs`                                   | `<plugin>:logs <name> -n <1–1000>` (bounded snapshot, no `--tail`) |    –     |
| `service.create`                                 | `<plugin>:create <name>`                                         |    ✔     |
| `service.destroy` (stream)                       | `<plugin>:destroy <name> --force`                                |    ✔     |
| `service.link` / `service.unlink`                | `<plugin>:link\|unlink <name> <app>`                             |    ✔     |
| `certs.report`                                   | `certs:report [<app>]`                                           |    –     |
| `letsencrypt.list`                               | `letsencrypt:list`                                               |    –     |
| `letsencrypt.enable` / `letsencrypt.disable`     | `letsencrypt:enable\|disable <app>`                              |    ✔     |

`<plugin>` ∈ `postgres | redis | mysql | mariadb`, and the application layer additionally checks
`plugin:list` first (a missing plugin yields `PLUGIN_MISSING`; nothing is executed). Host CPU,
memory and disk metrics do **not** go through Dokku: they come from `os`, `/proc/meminfo` and
`/bin/df -kP` run with a constant mount-point allowlist (`/`, `/var/lib/dokku`).

Not verified against a live 0.38.31 host (written from the Dokku docs, parsed tolerantly): exact
stdout/stderr split of `ps:scale`, flag order for `logs`, the table layout of `letsencrypt:list`,
and the empty-key behaviour of `config:get`. Run the smoke checklist below once on a real server.

## 8. Operations that **cannot be safely exposed** (and are therefore absent)

| Command(s)                                                     | Why it must not be reachable from a web UI                                                                      |
| -------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------- |
| `run`, `enter`, `ps:exec`, `<service>:connect`/`enter`         | Arbitrary command execution inside containers (and on service hosts).                                           |
| `plugin:update`, `plugin:uninstall`, free-form `plugin:install` | Installs/executes arbitrary third-party code as root. Equivalent to remote code execution. A narrow `plugin.install` op exists for the four official datastore plugins only (URL hardcoded). |
| `docker-options:add/remove`                                    | Arbitrary `docker run` flags: `--privileged`, `-v /:/host`, `--pid=host`… ⇒ trivial host takeover.              |
| `storage:mount` / `storage:ensure-directory`                   | Bind-mounts arbitrary host paths into containers.                                                               |
| `ssh-keys:add/remove`, `git:*` auth (`git:set`, deploy keys)   | Grants/changes who can push code (⇒ run code) or access the host.                                               |
| `nginx:set`, `nginx:show-config`, custom `nginx.conf.sigil`    | Arbitrary proxy/server config; can expose internal services or leak config.                                     |
| `certs:add`/`certs:update`/`certs:remove`                      | Handles private keys and tar/stdin uploads; needs a purpose-built, size/format-checked flow, not a passthrough. |
| `config:export`, `config:bundle`                               | Dumps **all** secrets at once; the UI only supports per-key, audited reveal.                                    |
| `config:set DOKKU_*` (and reading them)                        | Dokku-internal toggles (build/proxy/ports behaviour). Blocked by validation.                                    |
| `<service>:expose`, `:export`, `:import`, `:clone`, `:backup*` | Opens datastore ports to the internet / moves whole databases / needs credentials for remote storage.           |
| `registry:*`, `builder:set`, `buildpacks:set`, `scheduler:*`   | Credentials for registries and build/runtime pipeline control (arbitrary image/buildpack sources).              |
| `network:*`, `proxy:*`, `ports:*` (raw)                        | Can bridge/expose internal networks or take over ports; needs dedicated UX and validation.                      |
| `trace:on`, `events`, `dokku --trace`                          | Trace output includes secrets (env, DSNs).                                                                      |
| `report` for a single plugin with `--format`/raw flags         | Plugin reports can embed docker options and URLs with credentials; only the scrubbed global report is used.     |
| Free-form/“advanced” command box                               | By definition not allowlistable.                                                                                |

Operations in §7 that deserve extra care even though they are exposed: `config.set` (env vars can
change build/runtime behaviour, e.g. `BUILDPACK_URL`), `apps.destroy` and `service.destroy`
(irreversible; the service layer requires typed confirmation of the name), `letsencrypt.enable`
(talks to a third party and needs a configured contact e-mail), and `service.link` (injects
credentials into the app environment and restarts it).

## 9. Known limitations

- App/service names are validated more strictly than Dokku itself (`^[a-z0-9]([a-z0-9-]*[a-z0-9])?$`,
  ≤63). Apps created on the CLI with underscores/dots cannot be managed from the UI.
- Single admin role; there is no per-app RBAC. Everyone with an account is a full administrator.
- Rate limiting and log-stream limits are per process.
- macOS reports memory via `os.freemem()` which understates available memory; Linux uses
  `/proc/meminfo` (`MemAvailable`).
- Log streaming forwards container output as-is; applications that print secrets expose them to
  admins viewing logs.

## 10. Smoke checklist on a real host

1. `curl` sign-up endpoint ⇒ 403; first visit redirects to `/setup`; token file is `0600`.
2. `pnpm executor:start` (as the executor user) and `stat` the socket: `srw-rw----`, group = web.
3. With `USE_FIXTURES=false`: apps list, create/destroy an app, scale, domains, `config:set` then
   confirm the audit files contain key names but no values.
4. Open a log stream, close the tab, confirm no `dokku logs` / `docker logs` process is left behind.
5. Production build with `USE_FIXTURES=true` must log that fixtures are ignored.
