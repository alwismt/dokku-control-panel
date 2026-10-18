# Dokku Control Panel security model

Target: Dokku 0.38.31. The browser is an untrusted client. Authentication, authorization,
validation, credential storage, and execution are owned by Go.

## 1. Processes and trust boundary

The same Go binary runs as two separate processes:

```
Browser → HTTPS → Nginx → dokku-panel serve (unprivileged web user)
                             ↓ newline-delimited JSON over a Unix socket
                         dokku-panel executor (dedicated executor user)
                             ↓ fixed executable and validated argument arrays
                         Dokku / allowlisted Docker reads / ss
```

The web user must never be root or belong to the docker/dokku groups. Only the executor user
has local Dokku privileges. Its binary and configuration must not be writable by either service
user. Socket mode defaults to 0660; its directory must grant no access to other users. The
shared socket group contains only the service users. These filesystem permissions are the
socket access control; peer credentials are recorded as unverified, not claimed as verified.

An allowlist reduces command exposure but does not make Dokku harmless: allowed operations can
change deployments, environment, and installed datastore plugins. A compromised authenticated
admin or web service can request those allowed operations. No generic shell endpoint exists.

SSH targets are resolved and executed by Go using encrypted credentials. The existing local
runner remains available when EXECUTOR_SOCKET is unset, primarily for development. In that mode
the web process shares the local runner's privileges; production uses the separate executor.

## 2. Validation and process execution

- The operation registry in backend/internal/executor defines fixed binaries, argument builders,
  deadlines, output bounds, and safe audit descriptions. Both Go processes validate operations.
- Unknown operations, extra fields, incorrect types, fractional counts, reserved DOKKU_ keys,
  unsafe identifiers, and invalid final argument arrays are rejected. Arguments are built only
  from validated input. Identifiers cannot begin with a flag prefix.
- Local execution uses os/exec with argument arrays, not a shell. Child environments include only
  PATH, HOME, locale, and terminal settings. Web secrets are never inherited by commands.
- Timeout, disconnection, and executor shutdown cancel work and kill local process groups.
- Golden tests captured from the old Node executor preserve operation argv, binary selection,
  unary/stream modes, timeouts, and output limits.

## 3. Authentication and authorization

Go implements email/password authentication with Better Auth-compatible password hashes and
SQLite tables. Public signup is absent. The first admin requires a one-time random token stored
on disk with mode 0600. Setup attempts and login failures are rate-limited.

Authenticated API handlers require an admin session on the backend; client route guards are
only a UI convenience. Sessions use HttpOnly, SameSite=Lax cookies and Secure cookies on HTTPS.
The session endpoint returns public user fields and expiry, never its bearer token. State-changing
API requests reject foreign browser origins. No-Origin requests still require authentication
where applicable. Rate limits are process-local; deploy one web instance with these settings.

## 4. Browser boundary

frontend/ contains only browser UI, API models, and build/test tooling. Its lint configuration
rejects imports of private environment modules, Node builtins, and removed server dependencies.
The browser never receives stored SSH passwords/private keys, their ciphertext, the encryption
secret, or database/session internals. A credential entered into a browser form is necessarily
present there while it is submitted; Go encrypts it and does not return it afterward.

Go sets framing, MIME, referrer, permissions, and cross-origin resource headers. HTTPS origins
enable HSTS. API responses use private/no-store caching and a restrictive API CSP. Production
SPA builds use script hashes through SvelteKit's CSP configuration; styles permit inline values
needed by UI components. The pre-paint theme script is a same-origin external asset. Production
source maps are disabled. The UI and the data deliberately rendered to an admin are observable.

## 5. Secrets, errors, and auditing

Environment listings contain names and a fixed mask. An authenticated admin may explicitly
reveal one non-reserved key; Go audits its name. Revealed values stay in component memory and
are cleared on a timer or navigation. Config-command failures never expose command output.

Server list/create responses expose connection metadata but exclude secrets and ciphertext.
Service info is reduced to public status/version/link fields. Activity metadata and errors are
redacted before persistence or serialization. Progress output is redacted by complete stdout/
stderr lines so credentials split across transport chunks are not persisted as raw fragments.
Application logs are admin-only application output; applications should avoid logging secrets.

Executor audit records contain operation identifiers, key names, outcome, exit code, timing,
and an informational caller-supplied actor. They never contain raw requests, environment values,
stdout, or stderr. Audit files are regular files with mode 0640, also mirrored to stdout.
The executor does not load the web .env, open the application database, or require its secret.
Its only settings are DOKKU_BIN and EXECUTOR_SOCKET / EXECUTOR_SOCKET_MODE /
EXECUTOR_SOCKET_GID / EXECUTOR_AUDIT_LOG ("-" selects stdout-only audit).

## 6. Socket protocol and lifecycle

One newline-delimited JSON request per connection: requestId, op, args, actor. Callers never
choose executable paths, argv, deadlines, or output limits. Result/error/data/end frames remain
compatible with the former Node helper. Requests are bounded to 2 MiB with a 10-second initial
read deadline, at most 16 executing operations, and at most 32 open connections. Writes have
bounded deadlines. Live sockets and regular files are never replaced during startup; only a
confirmed stale socket may be removed. Shutdown stops accepting clients and cancels all work.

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

Additional read operations are `nginx.show-config`, `docker.version`, `docker.ps`,
`docker.inspect`, `docker.stats`, `docker.logs.tail`, `docker.logs.follow`, and `host.ss`.
They use fixed binaries and validated app/container identifiers; no arbitrary Docker command exists.

`<plugin>` ∈ `postgres | redis | mysql | mariadb`, and missing plugin commands yield `PLUGIN_MISSING`. Host CPU,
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
| `nginx:set`, custom `nginx.conf.sigil`    | Arbitrary proxy/server config; can expose internal services or leak config.                                     |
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

- The existing Go SSH transport uses `ssh.InsecureIgnoreHostKey()`. Remote hosts are not
  authenticated by a pinned key or known_hosts file. This executor replacement preserves
  that behavior; SSH host-key verification requires a separate trust-management change.
- The default web systemd unit restricts outbound IP traffic to localhost. Remote SSH
  deployments need an explicit systemd IPAddressAllow entry for their target addresses.

- App/service names are validated more strictly than Dokku itself (`^[a-z0-9]([a-z0-9-]*[a-z0-9])?$`,
  ≤63). Apps created on the CLI with underscores/dots cannot be managed from the UI.
- Single admin role; there is no per-app RBAC. Everyone with an account is a full administrator.
- Rate limiting and log-stream limits are per process.
- Host metrics probes currently target Linux; unsupported hosts return an unavailable result.
- Log streaming forwards container output as-is; applications that print secrets expose them to
  admins viewing logs.

## 10. Smoke checklist on a real host

1. Confirm no sign-up API exists; first visit redirects to `/setup`; token file is `0600`.
2. Start `dokku-panel executor` as its dedicated user and inspect the socket: mode 0660,
   group = dokku-panel-socket, parent directory mode 0750.
3. With `USE_FIXTURES=false`: apps list, create/destroy an app, scale, domains, `config:set` then
   confirm the audit files contain key names but no values.
4. Open a log stream, close the tab, confirm no `dokku logs` / `docker logs` process is left behind.
5. Confirm production units set `USE_FIXTURES=false`, load no fixture data, and run the web
   process without root/Dokku/Docker privileges.
