#!/bin/sh
# Create configuration exactly once. Never rotate the password of a running DB.
set -eu
cd "$(dirname "$0")/.."
mkdir -p certificates
if [ -e .env ]; then
    echo "Keeping existing .env"
    exit 0
fi
umask 077
password=$(od -An -N32 -tx1 /dev/urandom | tr -d ' \n')
[ "${#password}" = 64 ] || exit 1
tmp=$(mktemp .env.XXXXXX)
trap 'rm -f "$tmp"' EXIT
sed "s/^POSTGRES_PASSWORD=$/POSTGRES_PASSWORD=$password/" .env.example > "$tmp"
ln "$tmp" .env
echo "Created .env. Keep this file private and back up the master key separately."
