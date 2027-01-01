#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")"

if ! command -v go >/dev/null 2>&1; then
  echo "Go is not installed or not on PATH."
  exit 1
fi

if [ ! -f .env ]; then
  cp .env.example .env
  echo "Created .env from .env.example. Set APP_PASSWORD and SESSION_SECRET before using the app."
fi

BIN="housereviwer"
case "$(uname -s)" in
  MINGW*|MSYS*|CYGWIN*) BIN="housereviwer.exe" ;;
esac

echo "Building ${BIN}..."
go build -o "${BIN}" .

echo "Starting House Reviewer..."
exec "./${BIN}"
