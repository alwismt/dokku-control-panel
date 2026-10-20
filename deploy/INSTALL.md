# Production install (systemd + host Nginx)

Step-by-step install of Dokku Control Panel on the **same host that runs Dokku 0.38.x**, using two
unprivileged-by-design systemd services and your existing Nginx.

```
Browser ─HTTPS─▶ Nginx (host) ─▶ 127.0.0.1:7290  dokku-panel.service            (user: dokku-panel)
                                         │
                                         │ Unix socket /run/dokku-panel/executor.sock
                                         ▼
                                  dokku-panel-executor.service                 (user: dokku-panel-executor)
                                         │ allowlisted argv only, shell:false
                                         ▼
                                       dokku
```

> ## ⚠️ Read this first
>
> - **Do not run the web app as root.** `dokku-panel.service` runs as the `dokku-panel` user and must stay
>   that way.
> - **Do not mount `/var/run/docker.sock`** into anything, and do not add the web user to the
>   `docker` or `dokku` groups. Docker socket access is root on the host.
> - **Do not expose port 7290 publicly.** The app binds to `127.0.0.1`; only Nginx talks to it.
> - Nothing in this repository changes your system for you. Every command below is run by you, as
>   root (or with `sudo`), after you have read it.
> - Never set `USE_FIXTURES=true` on a real server.

The privilege model in one paragraph: the web process has **no** Dokku privileges. Every Dokku call
goes to the executor, which can only run a fixed allowlist of operations with re-validated
arguments and writes an audit log. The executor user is the only account allowed to run `dokku`.
Full model, threats and the list of operations that are deliberately _not_ available:
[`docs/SECURITY_MODEL.md`](../docs/SECURITY_MODEL.md).

## 0. Prerequisites

- Linux with systemd, Dokku **0.38.x** installed and working (`dokku version`).
- A built `dokku-panel` binary (`make build-linux-amd64` / `arm64`) — the web process needs **no Node.js**.
- Both services use the same Go binary. Node.js and pnpm are needed only on the build machine.
- A DNS name for the UI (e.g. `dokku-panel.example.com`) and a TLS certificate for it.

## 1. Create users and groups

```sh
# Shared group that may talk to the executor socket. Only these two users belong to it.
sudo groupadd --system dokku-panel-socket

# Web app: no shell, no password, no Dokku/Docker access.
sudo groupadd --system dokku-panel
sudo useradd --system --gid dokku-panel --groups dokku-panel-socket \
  --home-dir /var/lib/dokku-panel --shell /usr/sbin/nologin dokku-panel

# Executor: its own user. Primary group is the socket group.
sudo useradd --system --gid dokku-panel-socket \
  --home-dir /nonexistent --no-create-home --shell /usr/sbin/nologin dokku-panel-executor
```

Neither user may be in the `docker` group.

## 2. Allow the executor user to run `dokku` (and nothing else)

`/usr/bin/dokku` re-executes itself as the `dokku` system user through `sudo`. The executor user
therefore needs permission to do exactly that. **This is not done automatically.** Inspect what
your Dokku package already ships first:

```sh
sudo grep -rn dokku /etc/sudoers /etc/sudoers.d/ 2>/dev/null
```

Pick **one** option:

**Option A – `dokku` group.** Only if the existing sudoers rule above grants the `%dokku` group:

```sh
sudo usermod -aG dokku dokku-panel-executor
# and uncomment `SupplementaryGroups=dokku` in dokku-panel-executor.service
```

**Option B – dedicated sudoers drop-in (recommended when A does not apply).** The rule allows the
executor user to run **one binary, as one user**. Mirror the form of the rule your Dokku package
ships (compare with the grep output above; Dokku preserves its environment, hence `SETENV`):

```sh
sudo tee /etc/sudoers.d/dokku-panel-executor >/dev/null <<'EOF'
# Dokku Control Panel executor: may run /usr/bin/dokku as the dokku user. Nothing else.
dokku-panel-executor ALL=(dokku) NOPASSWD:SETENV: /usr/bin/dokku
EOF
sudo chmod 0440 /etc/sudoers.d/dokku-panel-executor
sudo visudo -cf /etc/sudoers.d/dokku-panel-executor     # must print "parsed OK"
```

Rules for this file: never use `ALL` as the command, never grant `NOPASSWD: ALL`, never wildcard the
path, and never grant it to `dokku-panel` (the web user). Note that sudoers cannot meaningfully
restrict `dokku`'s _arguments_; the executor's allowlist is what limits which Dokku commands can
run. That is why the executor user is as sensitive as Dokku itself and why its code must not be
writable by either service user (step 3).

Verify (the executor user must be able to run dokku, the web user must not):

```sh
sudo -u dokku-panel-executor /usr/bin/dokku version      # prints "dokku version 0.38.x"
sudo -u dokku-panel          /usr/bin/dokku version      # must FAIL (permission denied)
```

## 3. Get the code and build

Build as a normal admin user (not as `dokku-panel` or `dokku-panel-executor`). `/opt/dokku-panel` stays owned
by that admin account and is read-only for both service users, so neither can modify the code the
executor runs. Never `chown` it to a service user.

```sh
sudo mkdir -p /opt/dokku-panel
sudo chown "$USER" /opt/dokku-panel
git clone <your-repo-url> /opt/dokku-panel          # or rsync/copy the project here
cd /opt/dokku-panel

# Cross-compile on a build machine, or build on the host:
make build-linux-amd64   # or make build-linux-arm64 / make build
install -m 0755 dokku-panel-linux-amd64 /opt/dokku-panel/dokku-panel   # adjust arch

# The executor unit runs /opt/dokku-panel/dokku-panel executor. No Node sources are needed.
```

Or use `sudo ./scripts/install.sh` after building the binary in the repo root.

## 4. Configuration and directories

```sh
sudo install -d -m 0755 /etc/dokku-panel
```

**`/etc/dokku-panel/dokku-panel.env`** (web app). systemd reads it as root, so it can be `root:root 0600`:

```sh
sudo install -m 0600 /dev/null /etc/dokku-panel/dokku-panel.env
sudoedit /etc/dokku-panel/dokku-panel.env
```

```ini
# Public URL exactly as users reach it (scheme + host, no path). https:// => Secure cookies + HSTS.
ORIGIN=https://dokku-panel.example.com

# openssl rand -base64 32     (>= 32 chars; changing it signs everyone out)
BETTER_AUTH_SECRET=<paste generated secret>

# Database OUTSIDE the source tree. /var/lib/dokku-panel is created by systemd (StateDirectory,
# owned by dokku-panel, mode 0700).
DATABASE_URL=/var/lib/dokku-panel/dokku-panel.db

# All Dokku access goes through the executor.
EXECUTOR_SOCKET=/run/dokku-panel/executor.sock

# One-time first-run setup token (see step 8).
SETUP_TOKEN_FILE=/var/lib/dokku-panel/setup.token

# DOKKU_BIN is only used by the executor in this setup. Leave USE_FIXTURES unset/false.
USE_FIXTURES=false
```

**`/etc/dokku-panel/executor.env`** (executor; contains no secrets, optional overrides only):

```sh
sudo install -m 0644 /dev/null /etc/dokku-panel/executor.env
```

Local Docker discovery needs no Docker-specific environment settings. The executing process
finds Docker automatically and uses that user's current Docker context, including any existing
explicit Docker environment overrides. Docker must be running and accessible to that user.
`EXECUTOR_SOCKET` selects the panel's privileged helper; it must never point to the Docker
executable or Docker daemon socket. Keep it set for this production deployment to preserve
privilege separation.

Executor-only overrides belong in `executor.env`: `EXECUTOR_SOCKET`, `EXECUTOR_SOCKET_MODE`
(octal), `EXECUTOR_SOCKET_GID` (numeric socket-owning group), and `EXECUTOR_AUDIT_LOG`
(JSON-lines output; `-` means stdout only). The executor does not load the web app's `.env`.

The unit file already sets the socket (`/run/dokku-panel/executor.sock`, mode `660`, group
`dokku-panel-socket`), the audit log (`/var/log/dokku-panel/executor-audit.log`) and `DOKKU_BIN`.

Create the state directory now (systemd keeps the same ownership later because the unit uses
`StateDirectory=dokku-panel`):

```sh
sudo install -d -o dokku-panel -g dokku-panel -m 0700 /var/lib/dokku-panel
```

## 5. Database schema

The Go server applies the SQLite schema on startup (`backend/internal/db`). No separate migration
tool is required. Back up `/var/lib/dokku-panel/dokku-panel.db*` (SQLite, WAL mode) before upgrades.

## 6. Install and start the services

```sh
sudo cp /opt/dokku-panel/deploy/dokku-panel-executor.service /etc/systemd/system/
sudo cp /opt/dokku-panel/deploy/dokku-panel.service          /etc/systemd/system/
sudo systemctl daemon-reload

sudo systemctl enable --now dokku-panel-executor.service
sudo systemctl enable --now dokku-panel.service

systemctl status dokku-panel-executor dokku-panel
journalctl -u dokku-panel-executor -u dokku-panel -f
```

Checks:

```sh
ls -l /run/dokku-panel/executor.sock       # srw-rw---- dokku-panel-executor dokku-panel-socket
curl -sI http://127.0.0.1:7290/login     # HTTP/1.1 200 (or a redirect to /setup on first run)
sudo ss -ltnp | grep ':7290'             # must be bound to 127.0.0.1 only
```

If a unit fails, `systemd-analyze security dokku-panel.service` helps review the sandbox, and the
journal shows which directive blocked what. The executor intentionally keeps `NoNewPrivileges=false`
(it needs `sudo`), see the comments in its unit file.

## 7. Nginx (host)

The sample is `deploy/nginx-dokku-panel.conf`. It is **never** installed for you.

```sh
sudo cp /opt/dokku-panel/deploy/nginx-dokku-panel.conf /etc/nginx/conf.d/dokku-panel.conf
sudoedit /etc/nginx/conf.d/dokku-panel.conf        # replace dokku-panel.example.com, check cert paths
sudo nginx -t && sudo systemctl reload nginx
```

It terminates TLS, redirects HTTP to HTTPS, proxies to `127.0.0.1:7290`, sets security headers,
overwrites `X-Forwarded-For` (the app is configured with `XFF_DEPTH=1`), and disables buffering for
the live-log Server-Sent Events endpoint (`/api/apps/logs/`). Make sure `ORIGIN` in the env file is
exactly the HTTPS URL users visit, then `sudo systemctl restart dokku-panel`.

## 8. First-run setup token

Public sign-up is disabled. While no user exists, the app writes a random one-time token to
`SETUP_TOKEN_FILE` (mode `0600`, owner `dokku-panel`, in a `0700` directory) — it is never logged.

```sh
sudo cat /var/lib/dokku-panel/setup.token
```

Open `https://dokku-panel.example.com/` → you are redirected to `/setup`. Paste the token, choose the
administrator email and a password (12–128 characters). The token file is deleted and `/setup`
permanently redirects to `/login`. If you do not see the token file, check
`journalctl -u dokku-panel` for `[setup]` messages.

## 9. Smoke test

Run the checklist at the end of [`docs/SECURITY_MODEL.md`](../docs/SECURITY_MODEL.md#10-smoke-checklist-on-a-real-host)
once on the real host: sign-up endpoint blocked, socket permissions, a real create/scale/destroy
cycle with the audit log showing key _names_ but no values, and no leftover `dokku logs` processes
after closing a log tab.

## Upgrading

```sh
cd /opt/dokku-panel
git pull
make build-linux-amd64   # or arm64 / make build
sudo install -m 0755 dokku-panel-linux-amd64 /opt/dokku-panel/dokku-panel
sudo systemctl restart dokku-panel-executor dokku-panel
```

## Troubleshooting

| Symptom                                           | Likely cause / fix                                                                                              |
| ------------------------------------------------- | --------------------------------------------------------------------------------------------------------------- |
| Login works but forms fail with 403               | `ORIGIN` does not exactly match the public URL (scheme, host, port).                                            |
| "Dokku is unreachable" in the UI                  | Executor not running, or web user not in `dokku-panel-socket`. Check `ls -l /run/dokku-panel/` and the journal.      |
| Executor logs `sudo: ... not allowed` / `password` | Step 2 is incomplete: `sudo -u dokku-panel-executor /usr/bin/dokku version` must work without a password.        |
| Executor fails with `EACCES` on the audit log     | `/var/log/dokku-panel` must be writable by `dokku-panel-executor` (created by `LogsDirectory=`).                      |
| Every user is rate-limited together               | The client address seen by the app is Nginx's. Keep `X-Forwarded-For` depth consistent with your proxy.         |
| Live logs appear in bursts                        | Nginx buffering: make sure the `/api/apps/` location (with `proxy_buffering off`) is in effect.                 |

## Upgrading from the Node executor

Build and install the new Go binary, replace both systemd units, then run
`sudo systemctl daemon-reload` and `sudo systemctl restart dokku-panel-executor dokku-panel`.
The Unix socket protocol, paths, users, and SQLite database remain compatible. Ensure the socket
parent directory is mode 0750 or stricter; the Go executor rejects world-accessible directories.
Keep the web environment file root-owned mode 0600, separately from executor.env.
After the new services are healthy, the old Node executor source and Node runtime are unnecessary
unless that host also builds the frontend.

## Remote SSH targets

The default web unit limits outbound IP traffic to localhost. Add explicit `IPAddressAllow=`
entries for remote target addresses in a systemd override before using remote SSH servers.
The existing SSH client currently skips host-key verification; use it only where the network
is trusted until host-key pinning/known_hosts management is implemented.
