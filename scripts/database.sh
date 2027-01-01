#!/bin/sh
# Use the local PostgreSQL client when PGDATABASE is defined, otherwise use
# the database service in this checkout. Do not expose the URL in process args.
set -eu
umask 077
mode=${MAILHELM_BACKUP_MODE:-}
if [ -z "$mode" ]; then
    if [ -n "${PGDATABASE:-}" ]; then mode=native; else mode=compose; fi
fi
case "$mode" in
    native)
        : "${PGDATABASE:?Set PGDATABASE and the standard PostgreSQL connection variables}"
        export PGDATABASE
        ;;
    compose)
        root=$(CDPATH="" cd -- "$(dirname -- "$0")/.." && pwd)
        ;;
    *) echo "MAILHELM_BACKUP_MODE must be native or compose" >&2; exit 2 ;;
esac
db() {
    if [ "$mode" = compose ]; then
        docker compose --project-directory "$root" -f "$root/compose.yaml" exec -T \
            -e PGUSER=mailhelm -e PGDATABASE=mailhelm db "$@"
    else
        "$@"
    fi
}
fail() {
    echo "$*" >&2
    exit 1
}
[ "$#" -eq 2 ] || fail "Usage: $0 backup|restore PATH.dump"
archive=$2
case "$archive" in -*) archive=./$archive ;; esac
case "$1" in
    backup)
        [ ! -e "$archive" ] || fail "Backup file already exists"
        [ "$(db psql -XAtq -v ON_ERROR_STOP=1 -c 'SELECT schema_version FROM public.instance WHERE singleton')" = 1 ] || fail "Uninitialized or incompatible MailHelm database"
        tmp=$(mktemp "$archive.XXXXXX")
        trap 'rm -f "$tmp"' EXIT
        db pg_dump -Fc --schema=public --no-owner --no-privileges --exclude-table-data=public.sessions >"$tmp"
        db pg_restore --list <"$tmp" >/dev/null
        ln "$tmp" "$archive"
        echo "Backup created at $archive. Keep the original master.key in separate secure storage."
        ;;
    restore)
        [ -r "$archive" ] || fail "Cannot read backup file"
        objects=$(db psql -XAtq -v ON_ERROR_STOP=1 -c "SELECT count(*) FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace WHERE n.nspname NOT LIKE 'pg_%' AND n.nspname <> 'information_schema' AND c.relkind IN ('r','v','m','S','f','p')")
        [ "$objects" = 0 ] || fail "Restore requires a new empty database"
        db pg_restore --list <"$archive" | grep -q 'TABLE public instance ' || fail "Expected a MailHelm public schema archive"
        # Convert the dump to SQL before applying it. A truncated stream must
        # never be committed. The application must remain stopped during restore.
        tmp=$(mktemp)
        trap 'rm -f "$tmp"' EXIT
        # Filter the restore, too. PostgreSQL already creates public in a new database.
        db pg_restore --schema=public --no-owner --no-privileges --exit-on-error --file=- <"$archive" >"$tmp"
        cat >>"$tmp" <<'SQL'

DELETE FROM public.sessions;
DO $check$
BEGIN
    IF NOT EXISTS (SELECT FROM public.instance WHERE singleton AND schema_version = 1) THEN
        RAISE EXCEPTION 'Incompatible MailHelm backup';
    END IF;
END
$check$;
SQL
        db psql -Xq -v ON_ERROR_STOP=1 -1 -f - <"$tmp"
        echo "Restored database. Install the original master key before starting MailHelm."
        ;;
    *) fail "Usage: $0 backup|restore PATH.dump" ;;
esac
