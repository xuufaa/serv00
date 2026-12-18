#!/bin/sh
set -eu

REPO=${REPO:-xuufaa/serv00}
VERSION=${VERSION:-latest}
HOST_NAME=${HOST_NAME:-self-hosted}
PORT=${PORT:-8080}
LISTEN_ADDR=${LISTEN_ADDR:-127.0.0.1:$PORT}
MEDIA_SOURCE=${MEDIA_SOURCE:-}

fail() {
  echo "guestbook installer: $*" >&2
  exit 1
}

case "$HOST_NAME" in
  *[!A-Za-z0-9._-]*) fail "HOST_NAME may contain only letters, digits, dot, underscore, and hyphen" ;;
esac
case "$LISTEN_ADDR" in
  *[!A-Za-z0-9.:]*) fail "LISTEN_ADDR contains unsupported characters" ;;
esac
case "$PORT" in
  ''|*[!0-9]*) fail "PORT must be a number from 1 to 65535" ;;
esac
if ! awk -v port="$PORT" 'BEGIN { exit !(port >= 1 && port <= 65535) }'; then
  fail "PORT must be a number from 1 to 65535"
fi
case "$VERSION" in
  latest) ;;
  *[!A-Za-z0-9._-]*) fail "VERSION contains unsupported characters" ;;
esac

case "$(uname -s)" in
  Linux) GOOS=linux ;;
  FreeBSD) GOOS=freebsd ;;
  *) fail "unsupported operating system: $(uname -s); supported targets are Linux and FreeBSD" ;;
esac
case "$(uname -m)" in
  x86_64|amd64) GOARCH=amd64 ;;
  aarch64|arm64) GOARCH=arm64 ;;
  *) fail "unsupported CPU architecture: $(uname -m)" ;;
esac

ASSET="guestbook-${GOOS}-${GOARCH}"
if [ "$VERSION" = latest ]; then
  RELEASE_URL="https://github.com/${REPO}/releases/latest/download"
else
  RELEASE_URL="https://github.com/${REPO}/releases/download/${VERSION}"
fi

TMP_BIN=$(mktemp "${TMPDIR:-/tmp}/guestbook.XXXXXX")
TMP_SUMS=$(mktemp "${TMPDIR:-/tmp}/guestbook-sums.XXXXXX")
TMP_PROXY=$(mktemp "${TMPDIR:-/tmp}/guestbook-proxy.XXXXXX")
TMP_HTACCESS=$(mktemp "${TMPDIR:-/tmp}/guestbook-htaccess.XXXXXX")
trap 'rm -f "$TMP_BIN" "$TMP_SUMS" "$TMP_PROXY" "$TMP_HTACCESS"' EXIT HUP INT TERM

download() {
  url=$1
  output=$2
  if command -v curl >/dev/null 2>&1; then
    curl -fsSL --retry 2 "$url" -o "$output"
  elif command -v fetch >/dev/null 2>&1; then
    fetch -q -o "$output" "$url"
  elif command -v wget >/dev/null 2>&1; then
    wget -q "$url" -O "$output"
  else
    fail "install curl, fetch, or wget to download the release"
  fi
}

verify_checksum() {
  file=$1
  asset=$2
  expected=$(awk -v name="$asset" '$2 == name { print $1; exit }' "$TMP_SUMS")
  [ -n "$expected" ] || fail "release checksum is missing for ${asset}"
  if command -v sha256sum >/dev/null 2>&1; then
    actual=$(sha256sum "$file" | awk '{ print $1 }')
  elif command -v sha256 >/dev/null 2>&1; then
    actual=$(sha256 -q "$file")
  else
    fail "sha256sum or sha256 is required to verify release assets"
  fi
  [ "$expected" = "$actual" ] || fail "checksum does not match for ${asset}"
}

download "${RELEASE_URL}/${ASSET}" "$TMP_BIN" || fail "could not download ${ASSET}; publish a release first"
download "${RELEASE_URL}/SHA256SUMS" "$TMP_SUMS" || fail "could not download release checksums"
verify_checksum "$TMP_BIN" "$ASSET"

copy_media() {
  destination=$1
  if [ -n "$MEDIA_SOURCE" ] && [ -d "$MEDIA_SOURCE" ]; then
    mkdir -p "$destination"
    cp -R "$MEDIA_SOURCE/." "$destination/"
  fi
}

make_key() {
  if command -v openssl >/dev/null 2>&1; then
    openssl rand -hex 32
  else
    od -An -N32 -tx1 /dev/urandom | tr -d ' \n'
  fi
}

install_linux() {
  [ "$(id -u)" -eq 0 ] || fail "run as root: sudo sh deploy/install.sh"
  command -v systemctl >/dev/null 2>&1 || fail "systemd is required for Linux installation"
  command -v useradd >/dev/null 2>&1 || fail "useradd is required"

  app_dir=/opt/guestbook
  data_dir=/var/lib/guestbook
  env_file=/etc/guestbook.env
  install -d -m 0755 "$app_dir" "$app_dir/media"
  install -d -m 0750 -o root -g root "$data_dir"
  if ! id guestbook >/dev/null 2>&1; then
    useradd --system --home-dir "$data_dir" --shell /usr/sbin/nologin guestbook
  fi
  install -m 0755 "$TMP_BIN" "$app_dir/server"
  copy_media "$app_dir/media"
  chown -R guestbook:guestbook "$data_dir" "$app_dir/media"

  if [ ! -f "$env_file" ]; then
    umask 077
    printf 'LISTEN_ADDR=%s\nDB_PATH=%s/guestbook.db\nADMIN_KEY=%s\nHOST_NAME=%s\nMEDIA_DIR=%s/media\n' \
      "$LISTEN_ADDR" "$data_dir" "$(make_key)" "$HOST_NAME" "$app_dir" > "$env_file"
  fi
  chmod 0600 "$env_file"

  cat > /etc/systemd/system/guestbook.service <<'UNIT'
[Unit]
Description=Personal Website and Guestbook
After=network.target

[Service]
Type=simple
User=guestbook
Group=guestbook
WorkingDirectory=/opt/guestbook
EnvironmentFile=/etc/guestbook.env
ExecStart=/opt/guestbook/server
Restart=on-failure
RestartSec=3
NoNewPrivileges=true
ProtectSystem=full
ProtectHome=true

[Install]
WantedBy=multi-user.target
UNIT
  systemctl daemon-reload
systemctl enable guestbook
systemctl restart guestbook || systemctl start guestbook
  echo "Guestbook installed and running at ${LISTEN_ADDR}."
  echo "Admin key is stored in ${env_file} (root-readable only)."
  echo "For public HTTPS, configure a reverse proxy and point your domain to this server."
}

install_freebsd() {
  [ "$(id -u)" -eq 0 ] || fail "internal error: FreeBSD user install should be used without root"
  command -v pw >/dev/null 2>&1 || fail "FreeBSD pw utility is required"
  command -v sysrc >/dev/null 2>&1 || fail "FreeBSD sysrc utility is required"

  app_dir=/usr/local/share/guestbook
  data_dir=/var/db/guestbook
  env_file=/usr/local/etc/guestbook.env
  install -d -m 0755 "$app_dir" "$app_dir/media"
  install -d -m 0750 "$data_dir"
  if ! pw usershow guestbook >/dev/null 2>&1; then
    pw useradd guestbook -d "$data_dir" -s /usr/sbin/nologin
  fi
  install -m 0755 "$TMP_BIN" /usr/local/sbin/guestbook
  copy_media "$app_dir/media"
  chown -R guestbook:guestbook "$data_dir" "$app_dir/media"

  if [ ! -f "$env_file" ]; then
    umask 077
    printf 'LISTEN_ADDR=%s\nDB_PATH=%s/guestbook.db\nADMIN_KEY=%s\nHOST_NAME=%s\nMEDIA_DIR=%s/media\n' \
      "$LISTEN_ADDR" "$data_dir" "$(make_key)" "$HOST_NAME" "$app_dir" > "$env_file"
  fi
  chmod 0600 "$env_file"

  cat > /usr/local/etc/rc.d/guestbook <<'RC'
#!/bin/sh
# PROVIDE: guestbook
# REQUIRE: NETWORKING
# KEYWORD: shutdown

. /etc/rc.subr
name=guestbook
rcvar=guestbook_enable
load_rc_config "$name"
: ${guestbook_enable:="NO"}

if [ -r /usr/local/etc/guestbook.env ]; then
  . /usr/local/etc/guestbook.env
fi
export LISTEN_ADDR DB_PATH ADMIN_KEY HOST_NAME MEDIA_DIR

command=/usr/sbin/daemon
pidfile=/var/run/guestbook.pid
command_args="-p ${pidfile} -u guestbook /usr/local/sbin/guestbook"
run_rc_command "$1"
RC
  chmod 0555 /usr/local/etc/rc.d/guestbook
  sysrc guestbook_enable=YES >/dev/null
  service guestbook restart >/dev/null 2>&1 || service guestbook start
  echo "Guestbook installed and running at ${LISTEN_ADDR}."
  echo "Admin key is stored in ${env_file} (root-readable only)."
  echo "For public HTTPS, configure a reverse proxy and point your domain to this server."
}

install_user() {
  [ -n "${HOME:-}" ] || fail "HOME is not set"
  app_dir="$HOME/serv00-guestbook"
  data_dir="$app_dir/data"
  env_file="$app_dir/guestbook.env"
  user_listen_addr=$LISTEN_ADDR
  proxy_enabled=0
  if [ -n "${WEB_ROOT:-}" ]; then
    proxy_enabled=1
    web_root=$WEB_ROOT
    proxy_dir="$web_root/guestbook"
    case "$user_listen_addr" in
      127.0.0.1:*) proxy_port=${user_listen_addr#127.0.0.1:} ;;
      *) fail "Serv00 path proxy requires LISTEN_ADDR=127.0.0.1:PORT" ;;
    esac
    case "$proxy_port" in
      ''|*[!0-9]*) fail "the Serv00 proxy port must be a number from 1 to 65535" ;;
    esac
    if ! awk -v port="$proxy_port" 'BEGIN { exit !(port >= 1 && port <= 65535) }'; then
      fail "the Serv00 proxy port must be a number from 1 to 65535"
    fi
    case "$web_root" in
      /*) ;;
      *) fail "WEB_ROOT must be an absolute path" ;;
    esac
    [ -d "$web_root" ] || fail "website document root not found: $web_root"

    download "${RELEASE_URL}/guestbook-proxy.php" "$TMP_PROXY" || fail "release is missing guestbook-proxy.php; install a release with subpath proxy support"
    download "${RELEASE_URL}/guestbook-proxy.htaccess" "$TMP_HTACCESS" || fail "release is missing guestbook-proxy.htaccess"
    verify_checksum "$TMP_PROXY" "guestbook-proxy.php"
    verify_checksum "$TMP_HTACCESS" "guestbook-proxy.htaccess"

    if [ -e "$proxy_dir/index.php" ] && ! grep -Fq 'managed-by-xuufaa-serv00' "$proxy_dir/index.php"; then
      fail "refusing to overwrite existing file: $proxy_dir/index.php"
    fi
    if [ -e "$proxy_dir/.htaccess" ] && ! grep -Fq 'managed-by-xuufaa-serv00' "$proxy_dir/.htaccess"; then
      fail "refusing to overwrite existing file: $proxy_dir/.htaccess"
    fi
    if [ -e "$proxy_dir/guestbook-proxy-config.php" ] && ! grep -Fq 'managed-by-xuufaa-serv00' "$proxy_dir/guestbook-proxy-config.php"; then
      fail "refusing to overwrite existing file: $proxy_dir/guestbook-proxy-config.php"
    fi
    if [ -f "$env_file" ]; then
      if grep -q '^BASE_PATH=' "$env_file"; then
        grep -qx 'BASE_PATH=/guestbook' "$env_file" || fail "set BASE_PATH=/guestbook in $env_file"
      fi
      if grep -q '^TRUST_PROXY=' "$env_file"; then
        grep -qx 'TRUST_PROXY=1' "$env_file" || fail "set TRUST_PROXY=1 in $env_file for the trusted local PHP proxy"
      fi
    fi
  fi

  mkdir -p "$app_dir/media" "$data_dir"
  if [ -x "$app_dir/stop.sh" ]; then
    sh "$app_dir/stop.sh"
  fi
  cp "$TMP_BIN" "$app_dir/server"
  chmod 0700 "$app_dir" "$data_dir"
  chmod 0755 "$app_dir/server"
  copy_media "$app_dir/media"

  if [ ! -f "$env_file" ]; then
    umask 077
    if [ "$proxy_enabled" -eq 1 ]; then
      printf 'LISTEN_ADDR=%s\nDB_PATH=%s/guestbook.db\nADMIN_KEY=%s\nHOST_NAME=%s\nMEDIA_DIR=%s/media\nBASE_PATH=/guestbook\nTRUST_PROXY=1\n' \
        "$user_listen_addr" "$data_dir" "$(make_key)" "$HOST_NAME" "$app_dir" > "$env_file"
    else
      printf 'LISTEN_ADDR=%s\nDB_PATH=%s/guestbook.db\nADMIN_KEY=%s\nHOST_NAME=%s\nMEDIA_DIR=%s/media\n' \
        "$user_listen_addr" "$data_dir" "$(make_key)" "$HOST_NAME" "$app_dir" > "$env_file"
    fi
  fi
  if [ "$proxy_enabled" -eq 1 ]; then
    if ! grep -q '^BASE_PATH=' "$env_file"; then
      printf 'BASE_PATH=/guestbook\n' >> "$env_file"
    fi
    if ! grep -q '^TRUST_PROXY=' "$env_file"; then
      printf 'TRUST_PROXY=1\n' >> "$env_file"
    fi
  fi
  chmod 0600 "$env_file"

  cat > "$app_dir/start.sh" <<'START'
#!/bin/sh
set -eu
app_dir=$(CDPATH= cd -- "$(dirname "$0")" && pwd)
. "$app_dir/guestbook.env"
BASE_PATH=${BASE_PATH:-}
TRUST_PROXY=${TRUST_PROXY:-}
if [ -f "$app_dir/server.pid" ] && kill -0 "$(cat "$app_dir/server.pid")" 2>/dev/null; then
  echo "Guestbook is already running (pid $(cat "$app_dir/server.pid"))."
  exit 0
fi
nohup env LISTEN_ADDR="$LISTEN_ADDR" DB_PATH="$DB_PATH" ADMIN_KEY="$ADMIN_KEY" \
  HOST_NAME="$HOST_NAME" MEDIA_DIR="$MEDIA_DIR" BASE_PATH="$BASE_PATH" TRUST_PROXY="$TRUST_PROXY" "$app_dir/server" \
  >> "$app_dir/server.log" 2>&1 </dev/null &
pid=$!
echo "$pid" > "$app_dir/server.pid"
sleep 1
if kill -0 "$pid" 2>/dev/null; then
  echo "Guestbook started (pid $pid); logs: $app_dir/server.log"
else
  rm -f "$app_dir/server.pid"
  cat "$app_dir/server.log" >&2
  exit 1
fi
START

  cat > "$app_dir/stop.sh" <<'STOP'
#!/bin/sh
set -eu
app_dir=$(CDPATH= cd -- "$(dirname "$0")" && pwd)
pid_file="$app_dir/server.pid"
if [ ! -f "$pid_file" ]; then
  echo "Guestbook is not running."
  exit 0
fi
pid=$(cat "$pid_file")
if kill -0 "$pid" 2>/dev/null; then
  command_line=$(ps -p "$pid" -o command= 2>/dev/null || true)
  case "$command_line" in
    *"$app_dir/server"*)
      kill -TERM "$pid"
      attempts=0
      while kill -0 "$pid" 2>/dev/null; do
        attempts=$((attempts + 1))
        [ "$attempts" -lt 10 ] || { echo "Timed out waiting for guestbook to stop." >&2; exit 1; }
        sleep 1
      done
      ;;
    *) echo "Refusing to stop unrelated process $pid." >&2; exit 1 ;;
  esac
fi
rm -f "$pid_file"
echo "Guestbook stopped."
STOP
  chmod 0700 "$app_dir/start.sh" "$app_dir/stop.sh"
  if [ "$proxy_enabled" -eq 1 ]; then
    mkdir -p "$proxy_dir"
    cp "$TMP_PROXY" "$proxy_dir/index.php"
    cp "$TMP_HTACCESS" "$proxy_dir/.htaccess"
    cat > "$proxy_dir/guestbook-proxy-config.php" <<CONFIG
<?php
// managed-by-xuufaa-serv00
return ['port' => $proxy_port, 'base_path' => '/guestbook'];
CONFIG
    chmod 0644 "$proxy_dir/index.php" "$proxy_dir/.htaccess" "$proxy_dir/guestbook-proxy-config.php"
  fi
  sh "$app_dir/start.sh"
  echo "Admin key is stored in ${env_file}."
  if [ "$proxy_enabled" -eq 1 ]; then
    echo "Personal site and guestbook proxy installed at ${proxy_dir}."
    echo "Open https://xuufaa.com/guestbook/; no DNS change is required."
    echo "Verify PHP cURL and Apache rewrite support; configure Serv00 process persistence separately."
  else
    echo "Guestbook installed as a standalone service at ${user_listen_addr}."
    echo "Configure a reverse proxy and process persistence separately."
  fi
}

case "$GOOS" in
  linux) install_linux ;;
  freebsd)
    if [ "$(id -u)" -eq 0 ]; then
      install_freebsd
    else
      install_user
    fi
    ;;
esac
