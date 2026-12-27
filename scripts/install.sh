#!/usr/bin/env sh
set -e

REPO="maco144/aaasp-cli"
INSTALL_DIR="/usr/local/bin"
BINARY="aaasp"

# Detect OS
OS="$(uname -s | tr '[:upper:]' '[:lower:]')"
case "$OS" in
  linux)  OS="linux" ;;
  darwin) OS="darwin" ;;
  *)
    echo "Unsupported OS: $OS"
    exit 1
    ;;
esac

# Detect arch
ARCH="$(uname -m)"
case "$ARCH" in
  x86_64 | amd64) ARCH="amd64" ;;
  arm64 | aarch64) ARCH="arm64" ;;
  *)
    echo "Unsupported architecture: $ARCH"
    exit 1
    ;;
esac

# Resolve version (latest release if not set)
VERSION="${AAASP_CLI_VERSION:-}"
ASSET="aaasp_${OS}_${ARCH}"

# Resolve "latest" to one tag, so the binary and checksums.txt match
if [ -z "$VERSION" ]; then
  LATEST_URL="$(curl -fsSLI -o /dev/null -w '%{url_effective}' "https://github.com/$REPO/releases/latest")"
  VERSION="${LATEST_URL##*/tag/v}"
  if [ -z "$VERSION" ] || [ "$VERSION" = "$LATEST_URL" ]; then
    echo "Could not find the latest release"
    exit 1
  fi
fi
BASE_URL="https://github.com/$REPO/releases/download/v$VERSION"

echo "Installing aaasp CLI $VERSION ($OS/$ARCH)..."

TMP_DIR="$(mktemp -d)"
trap 'rm -rf "$TMP_DIR"' EXIT
trap 'exit 1' INT TERM HUP
TMP="$TMP_DIR/$ASSET"
curl -fsSL "$BASE_URL/$ASSET" -o "$TMP"
if ! curl -fsSL "$BASE_URL/checksums.txt" -o "$TMP_DIR/checksums.txt"; then
  echo "Could not download checksums.txt for v$VERSION; not installing"
  exit 1
fi

# Verify the SHA-256 against the release's checksums.txt
EXPECTED="$(awk -v f="$ASSET" '$2 == f { print $1 }' "$TMP_DIR/checksums.txt")"
if [ -z "$EXPECTED" ]; then
  echo "No checksum for $ASSET in checksums.txt; not installing"
  exit 1
fi
if command -v sha256sum >/dev/null 2>&1; then
  ACTUAL="$(sha256sum "$TMP" | awk '{ print $1 }')"
elif command -v shasum >/dev/null 2>&1; then
  ACTUAL="$(shasum -a 256 "$TMP" | awk '{ print $1 }')"
else
  echo "Need sha256sum or shasum to verify the download; not installing"
  exit 1
fi
if [ "$ACTUAL" != "$EXPECTED" ]; then
  echo "Checksum mismatch for $ASSET; not installing"
  echo "  expected: $EXPECTED"
  echo "  got:      $ACTUAL"
  exit 1
fi
chmod +x "$TMP"

# Install (use sudo if needed)
if [ -w "$INSTALL_DIR" ]; then
  mv "$TMP" "$INSTALL_DIR/$BINARY"
else
  echo "Requesting sudo to install to $INSTALL_DIR"
  sudo mv "$TMP" "$INSTALL_DIR/$BINARY"
fi

echo ""
echo "aaasp installed to $INSTALL_DIR/$BINARY"
echo ""
echo "Get started:"
echo "  export AAASP_API_KEY=your_key_here"
echo "  aaasp whoami"
