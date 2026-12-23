#!/bin/sh
set -eu

INSTALL_GO_VERSION=1.27.5
case "${ARCH:-}" in
  arm64)
    curl -fOL "https://go.dev/dl/go${INSTALL_GO_VERSION}.linux-arm64.tar.gz"
    rm -rf /usr/local/go
    tar -C /usr/local -xzf "go${INSTALL_GO_VERSION}.linux-arm64.tar.gz"
    ;;
  amd64)
    git -C "$(goenv root)" pull --ff-only
    goenv install "${INSTALL_GO_VERSION}"
    goenv global "${INSTALL_GO_VERSION}"
    ;;
  *)
    echo "ARCH must be amd64 or arm64" >&2
    exit 1
    ;;
esac
