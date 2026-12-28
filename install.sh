#!/usr/bin/env bash
set -euo pipefail

REPO="${MAGNETAR_REPO:-wmentor/go-magnetar}"
API_BASE="${MAGNETAR_GITHUB_API:-https://api.github.com}"
DOWNLOAD_BASE="${MAGNETAR_DOWNLOAD_BASE:-https://github.com/${REPO}/releases/download}"
VERSION=""
BIN_DIR="${MAGNETAR_BIN_DIR:-${HOME}/.local/bin}"
TMP_DIR=""

usage() {
  cat <<'EOF'
Install go-magnetar (AI-powered development environment).

Usage:
  install.sh [--version <tag>] [--bin-dir <dir>] [--help]

Options:
  --version <tag>  Release tag to install (defaults to latest GitHub release)
  --bin-dir <dir>  Destination directory for the `go-magnetar` binary (default: ~/.local/bin)
  -h, --help       Show this help text

Environment variables:
  MAGNETAR_REPO            GitHub repository (default: wmentor/go-magnetar)
  MAGNETAR_GITHUB_API      GitHub API base URL (default: https://api.github.com)
  MAGNETAR_DOWNLOAD_BASE   Download base URL (default: https://github.com/<repo>/releases/download)
  MAGNETAR_BIN_DIR         Installation directory (default: ~/.local/bin)

Examples:
  curl -fsSL https://raw.githubusercontent.com/wmentor/go-magnetar/master/install.sh | bash
  curl -fsSL https://raw.githubusercontent.com/wmentor/go-magnetar/master/install.sh | bash -s -- --version v1.0.0
  curl -fsSL https://raw.githubusercontent.com/wmentor/go-magnetar/master/install.sh | bash -s -- --bin-dir /usr/local/bin
EOF
}

die() {
  printf 'go-magnetar install: %s\n' "$*" >&2
  exit 1
}

need_cmd() {
  command -v "$1" >/dev/null 2>&1 || die "missing required command: $1"
}

detect_target() {
  local os arch
  os="$(uname -s)"
  arch="$(uname -m)"
  case "${os}:${arch}" in
    Darwin:arm64|Darwin:aarch64) printf 'darwin_arm64' ;;
    Darwin:x86_64|Darwin:amd64)  printf 'darwin_amd64' ;;
    Linux:x86_64|Linux:amd64)    printf 'linux_amd64' ;;
    Linux:aarch64|Linux:arm64)   printf 'linux_arm64' ;;
    *) die "unsupported platform: ${os}/${arch}" ;;
  esac
}

resolve_latest_version() {
  local json tag
  json="$(curl -fsSL -H "Accept: application/vnd.github+json" "${API_BASE}/repos/${REPO}/releases/latest")" \
    || die "failed to query latest release from ${API_BASE}/repos/${REPO}/releases/latest"
  tag="$(printf '%s' "$json" | sed -nE 's/.*"tag_name"[[:space:]]*:[[:space:]]*"([^"]+)".*/\1/p' | head -n 1)"
  [ -n "$tag" ] || die "could not determine latest release tag"
  printf '%s' "$tag"
}

sha256_file() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$1" | awk '{ print $1 }'
  elif command -v shasum >/dev/null 2>&1; then
    shasum -a 256 "$1" | awk '{ print $1 }'
  else
    die "missing sha256sum or shasum for checksum verification"
  fi
}

main() {
  while [ "$#" -gt 0 ]; do
    case "$1" in
      --version)
        [ "$#" -ge 2 ] || die "--version requires an argument"
        VERSION="$2"
        shift 2
        ;;
      --bin-dir)
        [ "$#" -ge 2 ] || die "--bin-dir requires an argument"
        BIN_DIR="$2"
        shift 2
        ;;
      -h|--help)
        usage
        exit 0
        ;;
      *)
        die "unknown argument: $1 (try --help)"
        ;;
    esac
  done

  need_cmd curl
  need_cmd tar

  local target archive expected actual
  target="$(detect_target)"
  if [ -z "$VERSION" ]; then
    VERSION="$(resolve_latest_version)"
  fi

  # goreleaser format: go-magnetar_{Version}_{Os}_{Arch}.tar.gz
  archive="go-magnetar_${VERSION#v}_${target}.tar.gz"
  TMP_DIR="$(mktemp -d)"
  trap 'rm -rf "${TMP_DIR:-}"' EXIT

  printf 'Downloading %s (%s)...\n' "$archive" "$VERSION"
  curl -fsSL "${DOWNLOAD_BASE}/${VERSION}/${archive}" -o "${TMP_DIR}/${archive}" \
    || die "failed to download ${DOWNLOAD_BASE}/${VERSION}/${archive}"
  curl -fsSL "${DOWNLOAD_BASE}/${VERSION}/checksums.txt" -o "${TMP_DIR}/checksums.txt" \
    || die "failed to download checksums.txt"

  expected="$(awk -v f="$archive" '$2 == f || $2 == ("*" f) { print $1; exit }' "${TMP_DIR}/checksums.txt")"
  [ -n "$expected" ] || die "checksum for ${archive} not found in checksums.txt"

  actual="$(sha256_file "${TMP_DIR}/${archive}")"
  if [ "$expected" != "$actual" ]; then
    die "checksum mismatch for ${archive} (expected ${expected}, got ${actual})"
  fi

  tar -xzf "${TMP_DIR}/${archive}" -C "${TMP_DIR}"
  [ -f "${TMP_DIR}/go-magnetar" ] || die "archive did not contain go-magnetar binary"

  mkdir -p "${BIN_DIR}"
  install -m 0755 "${TMP_DIR}/go-magnetar" "${BIN_DIR}/go-magnetar"

  # Remove macOS quarantine attribute if present
  if [ "$(uname -s)" = "Darwin" ]; then
    xattr -d com.apple.quarantine "${BIN_DIR}/go-magnetar" 2>/dev/null || true
  fi

  local installed_ver
  installed_ver="$("${BIN_DIR}/go-magnetar" --version 2>/dev/null || printf 'go-magnetar %s' "$VERSION")"
  printf 'Installed %s to %s/go-magnetar\n' "${installed_ver}" "${BIN_DIR}"
  case ":${PATH}:" in
    *":${BIN_DIR}:"*) ;;
    *)
      printf 'Note: %s is not on your PATH. Add:\n  export PATH="%s:$PATH"\n' "${BIN_DIR}" "${BIN_DIR}"
      ;;
  esac
  printf '\n'

  # Offer to run setup if stdin is a terminal
  if [ -t 0 ]; then
    local magnetar_cmd="go-magnetar"
    case ":${PATH}:" in
      *":${BIN_DIR}:"*) ;;
      *) magnetar_cmd="${BIN_DIR}/go-magnetar" ;;
    esac

    printf 'Would you like to configure go-magnetar now? [Y/n] '
    read -r answer
    case "${answer}" in
      [yY]|[yY][eE][sS]|"")
        printf '\n'
        exec "${magnetar_cmd}" --setup
        ;;
      *)
        printf 'You can configure go-magnetar later by running: go-magnetar --setup\n'
        ;;
    esac
  else
    printf 'Run "go-magnetar --setup" to configure your LLM provider.\n'
  fi
}

main ${1+"$@"}
