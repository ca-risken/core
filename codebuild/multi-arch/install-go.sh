#!/bin/sh
set -eu

INSTALL_GO_VERSION=1.27.5
GOENV_COMMIT=b37cb854b2bd68fc64123439227ea33ee95cebc0
case "${ARCH:-}" in
  arm64)
    checksum=6646f0fca41f88090aef3ebbfc2b93a80b33c329f16f8a140302809eea0ebbdb
    archive=$(mktemp)
    trap 'rm -f "$archive"' EXIT
    trap 'exit 1' HUP INT TERM
    curl -fSL --proto '=https' --proto-redir '=https' --tlsv1.2 --retry 3 "https://go.dev/dl/go${INSTALL_GO_VERSION}.linux-arm64.tar.gz" -o "$archive"
    printf '%s  %s\n' "$checksum" "$archive" | sha256sum -c -
    tar -tzf "$archive" >/dev/null
    rm -rf /usr/local/go
    tar -C /usr/local -xzf "$archive"
    ;;
  amd64)
    goenv_root=$(goenv root)
    git -C "$goenv_root" fetch --depth 1 origin "$GOENV_COMMIT"
    git -C "$goenv_root" checkout --detach "$GOENV_COMMIT"
    goenv install "${INSTALL_GO_VERSION}"
    goenv global "${INSTALL_GO_VERSION}"
    ;;
  *)
    echo "ARCH must be amd64 or arm64" >&2
    exit 1
    ;;
esac
