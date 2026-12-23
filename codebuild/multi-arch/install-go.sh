#!/bin/sh
set -eu

INSTALL_GO_VERSION=1.27.5
case "${ARCH:-}" in
  amd64|arm64) ;;
  *)
    echo "ARCH must be amd64 or arm64" >&2
    exit 1
    ;;
esac

archive=$(mktemp)
trap 'rm -f "$archive"' EXIT HUP INT TERM
curl -fSL --retry 3 "https://go.dev/dl/go${INSTALL_GO_VERSION}.linux-${ARCH}.tar.gz" -o "$archive"
tar -tzf "$archive" >/dev/null
rm -rf /usr/local/go
tar -C /usr/local -xzf "$archive"
/usr/local/go/bin/go version
