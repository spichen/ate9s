#!/bin/sh
set -eu

REPO="spichen/ate9s"
BINARY="ate9s"
INSTALL_DIR="${INSTALL_DIR:-/usr/local/bin}"

detect_os() {
  case "$(uname -s)" in
    Darwin) echo "darwin" ;;
    Linux)  echo "linux" ;;
    *)
      echo "Unsupported OS: $(uname -s)" >&2
      exit 1
      ;;
  esac
}

detect_arch() {
  case "$(uname -m)" in
    x86_64|amd64)  echo "amd64" ;;
    arm64|aarch64) echo "arm64" ;;
    *)
      echo "Unsupported architecture: $(uname -m)" >&2
      exit 1
      ;;
  esac
}

latest_version() {
  curl -fsSL "https://api.github.com/repos/${REPO}/releases/latest" \
    | sed -n 's/.*"tag_name"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' \
    | head -n 1
}

verify_checksum() {
  archive_path="$1"
  checksums_path="$2"
  archive_name="$(basename "$archive_path")"
  expected="$(awk -v f="$archive_name" '$2 == f { print $1 }' "$checksums_path")"
  if [ -z "$expected" ]; then
    echo "Warning: checksum entry for ${archive_name} not found, skipping verification" >&2
    return 0
  fi

  if command -v sha256sum >/dev/null 2>&1; then
    actual="$(sha256sum "$archive_path" | awk '{ print $1 }')"
  elif command -v shasum >/dev/null 2>&1; then
    actual="$(shasum -a 256 "$archive_path" | awk '{ print $1 }')"
  else
    echo "Warning: neither sha256sum nor shasum found, skipping verification" >&2
    return 0
  fi

  if [ "$expected" != "$actual" ]; then
    echo "Checksum mismatch for ${archive_name}: expected ${expected}, got ${actual}" >&2
    exit 1
  fi
}

main() {
  OS="$(detect_os)"
  ARCH="$(detect_arch)"
  VERSION="${VERSION:-$(latest_version)}"
  if [ -z "$VERSION" ]; then
    echo "Failed to determine latest release version for ${REPO}" >&2
    exit 1
  fi

  VER_NUM="${VERSION#v}"
  ARCHIVE="${BINARY}_${VER_NUM}_${OS}_${ARCH}.tar.gz"
  BASE_URL="https://github.com/${REPO}/releases/download/${VERSION}"

  TMP_DIR="$(mktemp -d)"
  trap 'rm -rf "$TMP_DIR"' EXIT

  echo "Downloading ${BINARY} ${VERSION} (${OS}/${ARCH})..."
  curl -fsSL "${BASE_URL}/${ARCHIVE}" -o "${TMP_DIR}/${ARCHIVE}"
  curl -fsSL "${BASE_URL}/checksums.txt" -o "${TMP_DIR}/checksums.txt"

  verify_checksum "${TMP_DIR}/${ARCHIVE}" "${TMP_DIR}/checksums.txt"

  tar -C "$TMP_DIR" -xzf "${TMP_DIR}/${ARCHIVE}" "$BINARY"
  chmod +x "${TMP_DIR}/${BINARY}"

  if [ ! -d "$INSTALL_DIR" ]; then
    mkdir -p "$INSTALL_DIR" 2>/dev/null || sudo mkdir -p "$INSTALL_DIR"
  fi

  if [ -w "$INSTALL_DIR" ]; then
    mv "${TMP_DIR}/${BINARY}" "${INSTALL_DIR}/${BINARY}"
  else
    echo "Installing to ${INSTALL_DIR} (requires sudo)..."
    sudo mv "${TMP_DIR}/${BINARY}" "${INSTALL_DIR}/${BINARY}"
  fi

  echo "Installed $("${INSTALL_DIR}/${BINARY}" --version) to ${INSTALL_DIR}/${BINARY}"
}

main "$@"
