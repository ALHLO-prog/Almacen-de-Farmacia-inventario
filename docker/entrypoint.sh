#!/bin/sh
set -eu

BACKEND_PORT="${PORT:-3000}"
PROXY_PORT="${PROXY_PORT:-8080}"
HTTPS_PROXY_PORT="${HTTPS_PROXY_PORT:-8443}"
APP_DOMAIN="${APP_DOMAIN:-farmacia.local}"

export PORT="$BACKEND_PORT"
export PROXY_PORT="$PROXY_PORT"
export HTTPS_PROXY_PORT="$HTTPS_PROXY_PORT"
export APP_DOMAIN="$APP_DOMAIN"

mkdir -p /data/caddy/data /data/caddy/config

/app/server &
SERVER_PID=$!

cleanup() {
  trap - TERM INT
  if kill -0 "$SERVER_PID" 2>/dev/null; then
    kill -TERM "$SERVER_PID" 2>/dev/null || true
  fi
  if [ -n "${CADDY_PID:-}" ] && kill -0 "$CADDY_PID" 2>/dev/null; then
    kill -TERM "$CADDY_PID" 2>/dev/null || true
  fi
  wait "$SERVER_PID" 2>/dev/null || true
  if [ -n "${CADDY_PID:-}" ]; then
    wait "$CADDY_PID" 2>/dev/null || true
  fi
}

trap cleanup TERM INT

# Wait up to 15s for Go backend readiness before opening the proxy listener.
READY=0
i=0
while [ "$i" -lt 75 ]; do
  if ! kill -0 "$SERVER_PID" 2>/dev/null; then
    wait "$SERVER_PID"
    exit $?
  fi
  if wget -qO- "http://127.0.0.1:${BACKEND_PORT}/api/health" >/dev/null 2>&1; then
    READY=1
    break
  fi
  i=$((i + 1))
  sleep 0.2
done

if [ "$READY" -ne 1 ]; then
  echo "ERROR: Go backend did not become ready on 127.0.0.1:${BACKEND_PORT}" >&2
  cleanup
  exit 1
fi

caddy run --config /app/Caddyfile --adapter caddyfile &
CADDY_PID=$!

echo "Farmacia HLO LAN ready: http://${APP_DOMAIN} & https://${APP_DOMAIN} (CA cert: /certificado-ca.crt)"

# Exit as soon as either process terminates so Docker can restart the container cleanly.
while kill -0 "$SERVER_PID" 2>/dev/null && kill -0 "$CADDY_PID" 2>/dev/null; do
  sleep 1
done

STATUS=0
if ! kill -0 "$SERVER_PID" 2>/dev/null; then
  wait "$SERVER_PID" || STATUS=$?
elif ! kill -0 "$CADDY_PID" 2>/dev/null; then
  wait "$CADDY_PID" || STATUS=$?
fi

cleanup
exit "$STATUS"
