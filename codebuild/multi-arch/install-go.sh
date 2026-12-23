#!/bin/sh
set -eu

INSTALL_GO_VERSION=1.27.5
case "${ARCH:-}" in
  amd64) checksum=174b28eaedab04ef98bf14ee72d24122d14f66fcde618c76028b61d9f88fff91 ;;
  arm64) checksum=6646f0fca41f88090aef3ebbfc2b93a80b33c329f16f8a140302809eea0ebbdb ;;
  *)
    echo "ARCH must be amd64 or arm64" >&2
    exit 1
    ;;
esac

archive=$(mktemp)
trap 'rm -f "$archive"' EXIT
trap 'exit 1' HUP INT TERM
curl -fSL --proto '=https' --proto-redir '=https' --tlsv1.2 --retry 3 "https://go.dev/dl/go${INSTALL_GO_VERSION}.linux-${ARCH}.tar.gz" -o "$archive"
printf '%s  %s\n' "$checksum" "$archive" | sha256sum -c -
tar -tzf "$archive" >/dev/null
rm -rf /usr/local/go
tar -C /usr/local -xzf "$archive"
/usr/local/go/bin/go version
