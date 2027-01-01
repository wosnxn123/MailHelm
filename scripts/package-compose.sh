#!/bin/sh
# Keep this allowlist independent of local .env, volumes and certificates.
set -eu
cd "$(dirname "$0")/.."
version=$(awk '$1 == "const" && $2 == "Version" {gsub(/"/, "", $4); print $4}' internal/core/core.go)
printf '%s\n' "$version" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+$'
grep -Fq "ghcr.io/wosnxn123/mailhelm:$version}" compose.yaml
mkdir -p artifacts
stage=$(mktemp -d artifacts/.compose.XXXXXX)
trap 'rm -rf "$stage"' EXIT
root="$stage/mailhelm"
name="mailhelm-$version-compose.tar.gz"
mkdir -p "$root/scripts" "$root/certificates" "$root/docs" "$root/examples/go"
cp compose.yaml .env.example "$root/"
cp scripts/init.sh scripts/deploy.sh scripts/database.sh "$root/scripts/"
cp examples/send.sh examples/send.py examples/send.mjs examples/send.php examples/smtp_send.py examples/receipt.py examples/Send.java "$root/examples/"
cp examples/go/main.go "$root/examples/go/"
cp docs/operations.md docs/api.md docs/openapi.yaml "$root/docs/"
cp DOCKER.md "$root/README.md"
chmod -R u=rwX,go=rX "$root"
(cd "$stage" && tar --sort=name --mtime="@${SOURCE_DATE_EPOCH:-0}" \
    --owner=0 --group=0 --numeric-owner -czf "$name" mailhelm)
mv "$stage/$name" artifacts/
(cd artifacts && sha256sum "$name")
