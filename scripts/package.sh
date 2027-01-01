#!/bin/sh
# Package only explicitly listed files. Local credentials and the runtime data
# directory must stay outside the archive even when building on an active host.
set -eu
cd "$(dirname "$0")/.."
go_cmd=${GO:-go}
test -f web/static/dist/index.html || { echo 'Run make build first' >&2; exit 1; }
version=$(bin/mailhelm version | awk '{print $2}')
case "$version" in *[!0-9.]*|'') echo 'Invalid version' >&2; exit 1 ;; esac
mkdir -p artifacts
stage=$(mktemp -d artifacts/.package.XXXXXX)
trap 'rm -rf "$stage"' EXIT
for arch in amd64 arm64; do
    name="mailhelm-$version-linux-$arch"
    root="$stage/$name"
    mkdir -p "$root/bin" "$root/scripts" "$root/third_party" "$root/examples/go" "$root/docs"
    CGO_ENABLED=0 GOOS=linux GOARCH=$arch "$go_cmd" build -trimpath -buildvcs=false -ldflags="-s -w" \
        -o "$root/bin/mailhelm" ./cmd/mailhelm
    cp THIRD_PARTY_NOTICES.md "$root/"
    cp -R third_party/licenses "$root/third_party/"
    cp scripts/database.sh scripts/demo.sh "$root/scripts/"
    cp examples/send.sh examples/send.py examples/send.mjs examples/send.php examples/smtp_send.py examples/receipt.py examples/Send.java "$root/examples/"
    cp examples/go/main.go "$root/examples/go/"
    cp BINARY.md "$root/README.md"
    cp docs/operations.md docs/api.md docs/openapi.yaml "$root/docs/"
    chmod -R u=rwX,go=rX "$root"
    # With the same Go, Node and dependency versions, independent builds can
    # compare archives without local file times, owners or directory order.
    (cd "$stage" && tar --sort=name --mtime="@${SOURCE_DATE_EPOCH:-0}" \
        --owner=0 --group=0 --numeric-owner -czf "$name.tar.gz" "$name" && \
        sha256sum "$name.tar.gz" >> SHA256SUMS)
done
mv "$stage"/*.tar.gz "$stage/SHA256SUMS" artifacts/
(cd artifacts && sha256sum -c SHA256SUMS)
