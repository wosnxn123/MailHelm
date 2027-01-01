#!/bin/sh
# Live credentials and the live database are never used by the sandbox.
set -eu
cd "$(dirname "$0")/.."
unset MAILHELM_SETUP_TOKEN MAILHELM_MASTER_KEY MAILHELM_TLS_CERT MAILHELM_TLS_KEY MAILHELM_SMTP_CA
unset MAILHELM_SECURE_COOKIES MAILHELM_METRICS_TOKEN MAILHELM_ALLOW_PLAIN_LOCAL
export MAILHELM_HTTP_ADDR=127.0.0.1:8081 MAILHELM_DEMO=1
binary=./bin/mailhelm
[ -x "$binary" ] || { echo "Run make build first." >&2; exit 1; }

if [ -n "${MAILHELM_DEMO_URL:-}" ]; then
    export DATABASE_URL="$MAILHELM_DEMO_URL" MAILHELM_DATA_DIR="${MAILHELM_DEMO_DIR:-.web-state/demo}"
    echo 'Opening a sandbox with your dedicated demo database at http://127.0.0.1:8081'
    exec "$binary"
fi

command -v docker >/dev/null || { echo 'Provide MAILHELM_DEMO_URL or install Docker.' >&2; exit 2; }
umask 077
tmp=$(mktemp -d)
container=
pid=
cleanup() {
    if [ -n "$pid" ]; then
        kill -TERM "$pid" 2>/dev/null || true
        wait "$pid" 2>/dev/null || true
    fi
    if [ -n "$container" ]; then docker stop "$container" >/dev/null || true; fi
    rm -rf "$tmp"
}
trap cleanup EXIT
trap 'exit 0' INT TERM HUP
POSTGRES_PASSWORD=$(od -An -N32 -tx1 /dev/urandom | tr -d ' \n')
[ "${#POSTGRES_PASSWORD}" -eq 64 ] || exit 1
export POSTGRES_PASSWORD
container=$(docker run --rm -d -e POSTGRES_PASSWORD -e POSTGRES_USER=mailhelm -e POSTGRES_DB=mailhelm_demo \
    -p 127.0.0.1::5432 postgres:17-bookworm)
port=$(docker port "$container" 5432/tcp | sed -n 's/^127\.0\.0\.1://p')
[ -n "$port" ] || exit 1
tries=0
until docker exec "$container" pg_isready -q -h 127.0.0.1 -U mailhelm -d mailhelm_demo; do
    tries=$((tries+1))
    [ "$tries" -lt 60 ] || { echo 'Sandbox database did not become ready.' >&2; exit 1; }
    sleep 1
done
export DATABASE_URL="postgresql://mailhelm:$POSTGRES_PASSWORD@127.0.0.1:$port/mailhelm_demo?sslmode=disable"
unset POSTGRES_PASSWORD
export MAILHELM_DATA_DIR="$tmp"
echo 'Open http://127.0.0.1:8081. Ctrl-C stops the sandbox and removes its temporary database.'
"$binary" &
pid=$!
wait "$pid"
pid=
