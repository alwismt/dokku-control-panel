#!/usr/bin/env bash
# Install Dokku Control Panel on a Linux VPS (does not modify existing Dokku/Nginx apps).
set -euo pipefail

PREFIX="${PREFIX:-/opt/dokku-panel}"
DATA_DIR="${DATA_DIR:-/var/lib/dokku-panel}"
RUN_DIR="${RUN_DIR:-/run/dokku-panel}"
WEB_USER="${WEB_USER:-dokku-panel}"
EXEC_USER="${EXEC_USER:-dokku-panel-executor}"
SOCKET_GROUP="${SOCKET_GROUP:-dokku-panel-socket}"

if [[ "$(id -u)" -ne 0 ]]; then
  echo "Run as root (or with sudo)." >&2
  exit 1
fi

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "${SCRIPT_DIR}/.." && pwd)"

echo "==> Creating users/groups"
getent group "${SOCKET_GROUP}" >/dev/null || groupadd --system "${SOCKET_GROUP}"
getent group "${WEB_USER}" >/dev/null || groupadd --system "${WEB_USER}"
id -u "${WEB_USER}" >/dev/null 2>&1 || useradd --system --home "${DATA_DIR}" --shell /usr/sbin/nologin --gid "${WEB_USER}" "${WEB_USER}"
id -u "${EXEC_USER}" >/dev/null 2>&1 || useradd --system --home /nonexistent --shell /usr/sbin/nologin --gid "${SOCKET_GROUP}" "${EXEC_USER}"
usermod -aG "${SOCKET_GROUP}" "${WEB_USER}" || true

echo "==> Installing binary to ${PREFIX}"
install -d -m 0755 "${PREFIX}" "${DATA_DIR}" "${RUN_DIR}"
chown "${EXEC_USER}:${SOCKET_GROUP}" "${RUN_DIR}"
chmod 0750 "${RUN_DIR}"
ARCH="$(uname -m)"
case "${ARCH}" in
  x86_64|amd64) BIN_SRC="${REPO_ROOT}/dokku-panel-linux-amd64" ;;
  aarch64|arm64) BIN_SRC="${REPO_ROOT}/dokku-panel-linux-arm64" ;;
  *) BIN_SRC="${REPO_ROOT}/dokku-panel" ;;
esac
if [[ ! -f "${BIN_SRC}" ]]; then
  BIN_SRC="${REPO_ROOT}/dokku-panel"
fi
if [[ ! -f "${BIN_SRC}" ]]; then
  echo "Binary not found. Run: make build-linux-amd64 (or arm64) from the repo." >&2
  exit 1
fi
install -m 0755 "${BIN_SRC}" "${PREFIX}/dokku-panel"
chown -R "${WEB_USER}:${WEB_USER}" "${DATA_DIR}"
chmod 0700 "${DATA_DIR}"

ENV_FILE="${PREFIX}/dokku-panel.env"
if [[ ! -f "${ENV_FILE}" ]]; then
  SECRET="$(openssl rand -base64 32)"
  cat > "${ENV_FILE}" <<EOF
DATABASE_URL=${DATA_DIR}/dokku-panel.db
ORIGIN=https://dokku-panel.example.com
BETTER_AUTH_SECRET=${SECRET}
DOKKU_BIN=/usr/bin/dokku
EXECUTOR_SOCKET=${RUN_DIR}/executor.sock
SETUP_TOKEN_FILE=${DATA_DIR}/setup.token
HOST=127.0.0.1
PORT=7290
USE_FIXTURES=false
EOF
  chmod 0600 "${ENV_FILE}"
  chown root:root "${ENV_FILE}"
  echo "Wrote ${ENV_FILE} — edit ORIGIN before enabling the service."
fi

# systemd reads this file as root. The executor must not be able to read web secrets.
chmod 0600 "${ENV_FILE}"
chown root:root "${ENV_FILE}"
EXEC_ENV_FILE="${PREFIX}/executor.env"
if [[ ! -f "${EXEC_ENV_FILE}" ]]; then
  cat > "${EXEC_ENV_FILE}" <<EOF
EXECUTOR_SOCKET=${RUN_DIR}/executor.sock
EXECUTOR_SOCKET_MODE=660
EXECUTOR_AUDIT_LOG=/var/log/dokku-panel/executor-audit.log
DOKKU_BIN=/usr/bin/dokku
EOF
  chmod 0644 "${EXEC_ENV_FILE}"
  chown root:root "${EXEC_ENV_FILE}"
fi

echo "==> Installing systemd units"
install -m 0644 "${REPO_ROOT}/deploy/dokku-panel.service" /etc/systemd/system/dokku-panel.service
install -m 0644 "${REPO_ROOT}/deploy/dokku-panel-executor.service" /etc/systemd/system/dokku-panel-executor.service
systemctl daemon-reload

echo "==> Done"
echo "1. Edit ${ENV_FILE} (set ORIGIN to your public URL)"
echo "2. Optionally install Nginx snippet from deploy/nginx-dokku-panel.conf"
echo "3. systemctl enable --now dokku-panel-executor dokku-panel"
echo "4. Read setup token: cat ${DATA_DIR}/setup.token"
echo
echo "Both services use the Go binary. Node is needed only when building the frontend."
