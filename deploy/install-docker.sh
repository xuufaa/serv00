#!/bin/sh
set -eu

cd "$(dirname "$0")/.."

if [ ! -f .env ]; then
  command -v openssl >/dev/null 2>&1 || {
    echo "openssl is required to generate ADMIN_KEY" >&2
    exit 1
  }
  printf 'ADMIN_KEY=%s\nHOST_NAME=自托管服务器\n' "$(openssl rand -hex 32)" > .env
  chmod 600 .env
elif ! grep -Eq '^ADMIN_KEY=[^[:space:]]{32,}$' .env; then
  echo ".env exists but ADMIN_KEY is missing or too short; update it before deploying" >&2
  exit 1
fi

docker compose up -d --build
