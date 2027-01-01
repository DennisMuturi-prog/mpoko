#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT_DIR"

read_dotenv_var() {
    local key="$1"
    if [[ -f ".env" ]]; then
        local line
        line="$(grep -E "^${key}=" .env | tail -n 1 || true)"
        if [[ -n "$line" ]]; then
            local val="${line#*=}"
            val="${val%\"}"
            val="${val#\"}"
            val="${val%\'}"
            val="${val#\'}"
            printf '%s' "$val"
        fi
    fi
}

ENV_DATABASE_URL="${DATABASE_URL:-$(read_dotenv_var DATABASE_URL)}"
if [[ -z "$ENV_DATABASE_URL" ]]; then
    ENV_DATABASE_URL="postgres://postgres@127.0.0.1/laravel"
fi

ENV_APP_KEY="${APP_KEY:-$(read_dotenv_var APP_KEY)}"
if [[ -z "$ENV_APP_KEY" ]]; then
    ENV_APP_KEY="base64:$(node -e "console.log(require('crypto').randomBytes(32).toString('base64'))")"
fi

export APP_ENV="local"
export APP_DEBUG="true"
export APP_KEY="$ENV_APP_KEY"
export APP_URL="http://127.0.0.1:8123"
export E2E_BASE_URL="http://127.0.0.1:8123"
export DATABASE_URL="$ENV_DATABASE_URL"

export BROADCAST_CONNECTION="reverb"
export REVERB_APP_ID="${REVERB_APP_ID:-mpoko-e2e}"
export REVERB_APP_KEY="${REVERB_APP_KEY:-$(node -e "console.log(require('crypto').randomBytes(16).toString('hex'))")}"
export REVERB_APP_SECRET="${REVERB_APP_SECRET:-$(node -e "console.log(require('crypto').randomBytes(32).toString('hex'))")}"
export REVERB_HOST="127.0.0.1"
export REVERB_PORT="8180"
export REVERB_SCHEME="http"
export REVERB_SERVER_HOST="127.0.0.1"
export REVERB_SERVER_PORT="8180"

export VITE_REVERB_APP_KEY="$REVERB_APP_KEY"
export VITE_REVERB_HOST="127.0.0.1"
export VITE_REVERB_PORT="8180"
export VITE_REVERB_SCHEME="http"

export VERIFICATION_PROVIDER="fake"
export QUEUE_CONNECTION="sync"
export SESSION_DRIVER="database"
export BCRYPT_ROUNDS="4"
export OTEL_SDK_DISABLED="true"
export INERTIA_SSR="false"

TMP_DIR="$(mktemp -d "${TMPDIR:-/tmp}/mpoko-e2e.XXXXXX")"
APP_BIN="$TMP_DIR/mpoko-e2e"
REVERB_LOG="$TMP_DIR/reverb.log"
APP_LOG="$TMP_DIR/app.log"
REVERB_PID=""
APP_PID=""
HOT_BACKUP=""

cleanup() {
    local exit_code=$?
    if [[ -n "$HOT_BACKUP" ]] && [[ -f "$HOT_BACKUP" ]] && [[ ! -f "public/hot" ]]; then
        mv "$HOT_BACKUP" "public/hot"
    fi
    if [[ -n "$APP_PID" ]] && kill -0 "$APP_PID" 2>/dev/null; then
        kill "$APP_PID" 2>/dev/null || true
        wait "$APP_PID" 2>/dev/null || true
    fi
    if [[ -n "$REVERB_PID" ]] && kill -0 "$REVERB_PID" 2>/dev/null; then
        kill "$REVERB_PID" 2>/dev/null || true
        wait "$REVERB_PID" 2>/dev/null || true
    fi
    if [[ -n "$APP_BIN" ]] && [[ -x "$APP_BIN" ]]; then
        if [[ "$exit_code" -eq 0 ]]; then
            "$APP_BIN" e2e:prepare >/dev/null 2>&1 || true
        else
            "$APP_BIN" e2e:prepare --prune-only >/dev/null 2>&1 || true
        fi
    fi
    if [[ "$exit_code" -ne 0 ]]; then
        if [[ -s "$REVERB_LOG" ]]; then
            echo "=== Reverb log ===" >&2
            tail -n 50 "$REVERB_LOG" >&2 || true
        fi
        if [[ -s "$APP_LOG" ]]; then
            echo "=== App server log ===" >&2
            tail -n 50 "$APP_LOG" >&2 || true
        fi
    fi
    rm -rf "$TMP_DIR"
    exit "$exit_code"
}
trap cleanup EXIT INT TERM

echo "[e2e] Building frontend assets with E2E Reverb config..."
npm run build

if [[ -f "public/hot" ]]; then
    HOT_BACKUP="$TMP_DIR/hot.bak"
    mv "public/hot" "$HOT_BACKUP"
fi

echo "[e2e] Building Go application binary..."
go build -o "$APP_BIN" .

echo "[e2e] Running database migrations..."
"$APP_BIN" migrate --force --no-interaction

echo "[e2e] Preparing reusable verified E2E accounts and cleaning legacy test users..."
"$APP_BIN" e2e:prepare

echo "[e2e] Starting Reverb on 127.0.0.1:8180..."
"$APP_BIN" reverb:start --host=127.0.0.1 --port=8180 >"$REVERB_LOG" 2>&1 &
REVERB_PID=$!

echo "[e2e] Starting app web server on 127.0.0.1:8123..."
"$APP_BIN" serve --host=127.0.0.1 --port=8123 >"$APP_LOG" 2>&1 &
APP_PID=$!

wait_for_reverb() {
    for _ in $(seq 1 60); do
        if ! kill -0 "$REVERB_PID" 2>/dev/null; then
            echo "[e2e] Reverb process exited prematurely." >&2
            return 1
        fi
        if node -e "const net=require('net');const s=net.createConnection({host:'127.0.0.1',port:8180},()=>{s.end();process.exit(0)});s.on('error',()=>process.exit(1));setTimeout(()=>process.exit(1),500);" 2>/dev/null; then
            return 0
        fi
        sleep 0.25
    done
    echo "[e2e] Timed out waiting for Reverb on 127.0.0.1:8180" >&2
    return 1
}

wait_for_app() {
    for _ in $(seq 1 60); do
        if ! kill -0 "$APP_PID" 2>/dev/null; then
            echo "[e2e] App server process exited prematurely." >&2
            return 1
        fi
        if node -e "fetch('http://127.0.0.1:8123/up').then(r=>process.exit(r.status===200?0:1)).catch(()=>process.exit(1));" 2>/dev/null; then
            return 0
        fi
        sleep 0.25
    done
    echo "[e2e] Timed out waiting for app server /up on 127.0.0.1:8123" >&2
    return 1
}

wait_for_reverb
wait_for_app

echo "[e2e] Running Playwright tests..."
npx playwright test "$@"
