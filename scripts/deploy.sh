#!/bin/sh
# Install a pinned MailHelm image without executing anything from .env.
set -eu
cd "$(dirname "$0")/.."

usage() {
    echo "Usage: $0 [--from-release] [--image-only]"
    echo "  --from-release  Download the matching Docker archive from GitHub Releases."
    echo "  --image-only    Prepare the MailHelm image without starting any services."
}
fail() {
    echo "$*" >&2
    exit 1
}
release=0
image_only=0
for option in "$@"; do
    case "$option" in
        --from-release) release=1 ;;
        --image-only) image_only=1 ;;
        -h|--help) usage; exit 0 ;;
        *) usage >&2; exit 2 ;;
    esac
done

compose() {
    docker compose -f compose.yaml "$@"
}
download() {
    curl -fLsS --proto '=https' --proto-redir '=https' --retry 3 --connect-timeout 15 \
        -o "$tmp/$1" "$base/$1"
}
load_release() {
    # Compose also lists dependencies with `config --images mailhelm`.
    images=$(compose config --images mailhelm)
    image=$(printf '%s\n' "$images" | awk '/^ghcr\.io\/wosnxn123\/mailhelm:[0-9]+\.[0-9]+\.[0-9]+$/ {print}')
    [ -n "$image" ] || fail "GitHub fallback requires a pinned ghcr.io/wosnxn123/mailhelm:X.Y.Z image."
    version=${image##*:}
    platform=${DOCKER_DEFAULT_PLATFORM:-$(docker version --format '{{.Server.Os}}/{{.Server.Arch}}')}
    case "$platform" in
        linux/amd64|linux/x86_64) arch=amd64 ;;
        linux/arm64|linux/arm64/v8|linux/aarch64) arch=arm64 ;;
        *) fail "No MailHelm release archive for $platform" ;;
    esac
    command -v curl >/dev/null || fail "Install curl to download GitHub release archives."
    archive="mailhelm-$version-docker-linux-$arch.tar.gz"
    base="https://github.com/wosnxn123/MailHelm/releases/download/v$version"
    tmp=$(mktemp -d)
    trap 'rm -rf "$tmp"' EXIT
    echo "Downloading $archive from GitHub Releases"
    download SHA256SUMS
    expected=$(awk -v f="$archive" '$2 == f { print $1 }' "$tmp/SHA256SUMS")
    [ "${#expected}" -eq 64 ] || fail "Missing or ambiguous checksum for $archive"
    download "$archive"
    if command -v sha256sum >/dev/null; then
        actual=$(sha256sum <"$tmp/$archive")
    elif command -v shasum >/dev/null; then
        actual=$(shasum -a 256 <"$tmp/$archive")
    else
        fail "Install sha256sum or shasum to verify $archive"
    fi
    [ "${actual%% *}" = "$expected" ] || fail "SHA-256 mismatch for $archive. Image was not imported."
    echo "Verified SHA-256 for $archive"
    docker image load --input "$tmp/$archive"
    loaded=$(docker image inspect --format '{{.Os}}/{{.Architecture}}' "$image")
    [ "$loaded" = "linux/$arch" ] || fail "Unexpected platform for $image ($loaded)"
}

docker compose version >/dev/null
./scripts/init.sh
compose config --quiet
if [ "$release" = 1 ]; then
    load_release
elif ! compose pull --policy missing mailhelm; then
    echo "Registry pull failed. Checking for a matching GitHub release." >&2
    load_release
fi
if [ "$image_only" = 0 ]; then
    compose up -d --wait
    echo "MailHelm is healthy. HTTP endpoint on this host:"
    compose port mailhelm 8080
    echo "First setup only, read the token on a trusted terminal with:"
    echo "  docker compose exec mailhelm cat /var/lib/mailhelm/setup.token"
fi
