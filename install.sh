#!/usr/bin/env bash
# hlw installer — installs the latest release binary for this platform.
#
# Usage:
#   curl -fsSL https://hlw.first-it-consulting.com/install.sh | bash
#   curl -fsSL https://hlw.first-it-consulting.com/install.sh | bash -s -- --dry-run
#   curl -fsSL https://hlw.first-it-consulting.com/install.sh | bash -s -- --help
#
# Environment:
#   HLW_PREFIX    Install prefix. Defaults to ~/.local/bin if unset and that
#                 directory exists, otherwise /usr/local/bin. Set to a path you
#                 can write to (no sudo) for a user-only install.
#   HLW_VERSION   Pin a specific version (default: latest release tag).
#   HLW_BIN       Destination binary name (default: hlw).

set -euo pipefail

show_help() {
  cat <<'EOF'
hlw installer — fetch and verify the latest hlw release binary.

Usage:
  curl -fsSL https://hlw.first-it-consulting.com/install.sh | bash -s -- [OPTIONS]

Options:
  --dry-run        Resolve version + platform, download and verify the asset,
                   but do not copy anything into place.
  --prefix=DIR     Install into DIR (default: $HLW_PREFIX, or ~/.local/bin if it
                   exists, otherwise /usr/local/bin).
  --version=VER    Install a specific version (default: latest release tag).

Set HLW_VERSION to pin, or export HLW_PREFIX=/usr/local/bin for a system install.
EOF
}

# --- parse args --------------------------------------------------------------
while [ $# -gt 0 ]; do
  case "$1" in
    --dry-run) DRY_RUN=1; shift ;;
    -h|--help) show_help; exit 0 ;;
    --prefix=*) HLW_PREFIX="${1#*=}"; shift ;;
    --version=*) HLW_VERSION="${1#*=}"; shift ;;
    *) echo "hlw: unknown argument '$1' (see --help)" >&2; exit 2 ;;
  esac
done

log()  { printf 'hlw: %s\n' "$*" >&2; }
warn() { printf 'hlw: warning: %s\n' "$*" >&2; }

require() {
  local cmd="$1"
  command -v "$cmd" >/dev/null 2>&1 || { echo "hlw: required tool '$cmd' not found on PATH" >&2; exit 1; }
}

# --- preflight --------------------------------------------------------------
for t in curl tar; do require "$t"; done

# Older macOS versions have shasum but no sha256sum.
if command -v sha256sum >/dev/null 2>&1; then
  sha256() { sha256sum "$1" | awk '{print $1}'; }
else
  require shasum
  sha256() { shasum -a 256 "$1" | awk '{print $1}'; }
fi

case "$(uname -s)" in
  Darwin) OS=darwin ;;
  Linux)  OS=linux ;;
  *) echo "hlw: unsupported platform '$(uname -s)' (expected darwin or linux)" >&2; exit 1 ;;
esac

case "$(uname -m)" in
  arm64|aarch64) ARCH=arm64 ;;
  x86_64)        ARCH=amd64 ;;
  *) echo "hlw: unsupported architecture '$(uname -m)' (expected arm64, aarch64 or x86_64)" >&2; exit 1 ;;
esac

# --- resolve version --------------------------------------------------------
if [ -z "${HLW_VERSION:-}" ]; then
  HLW_VERSION="$(curl -fsSL --proto '=https' --tlsv1.2 \
    "https://api.github.com/repos/first-it-consulting/hlw/releases/latest" \
    | grep -oE '"tag_name":[[:space:]]*"[^"]+"' \
    | head -1 \
    | sed 's/.*"tag_name":[[:space:]]*"\([^"]*\)".*/\1/' | sed 's/^v//')"
fi

if [ -z "${HLW_VERSION:-}" ]; then
  echo "hlw: could not determine latest release version" >&2; exit 1
fi

ASSET="hlw-${HLW_VERSION}-${OS}-${ARCH}.tar.gz"
BASE_URL="https://github.com/first-it-consulting/hlw/releases/download/v${HLW_VERSION}"
CHECKSUM_URL="${BASE_URL}/checksums.txt"

# --- dry run (download + verify only) --------------------------------------
if [ "${DRY_RUN:-0}" = "1" ]; then
  log "dry-run: hlw ${HLW_VERSION} for ${OS}/${ARCH}"
  TMP="$(mktemp -d)"
  trap 'rm -rf "$TMP"' EXIT
  curl -fsSL --proto '=https' --tlsv1.2 "$CHECKSUM_URL" -o "$TMP/checksums.txt"
  curl -fsSL --proto '=https' --tlsv1.2 "${BASE_URL}/${ASSET}" -o "$TMP/${ASSET}"
  expected="$(grep " ${ASSET}\$" "$TMP/checksums.txt" | awk '{print $1}')"
  actual="$(sha256 "$TMP/${ASSET}")"
  if [ "${expected:-}" != "$actual" ]; then
    echo "hlw: checksum mismatch (got $actual, expected $expected)" >&2; exit 1
  fi
  log "verified checksum for ${ASSET}"
  exit 0
fi

# --- destination ------------------------------------------------------------
HLW_PREFIX="${HLW_PREFIX:-}"
if [ -z "$HLW_PREFIX" ]; then
  if [ -d "${HOME:-}/.local/bin" ] && [ -w "${HOME:-}/.local/bin" ]; then
    HLW_PREFIX="${HOME:-}/.local/bin"
  else
    HLW_PREFIX="/usr/local/bin"
  fi
fi

# --- install ----------------------------------------------------------------
log "installing hlw ${HLW_VERSION} for ${OS}/${ARCH}"
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

curl -fsSL --proto '=https' --tlsv1.2 "${BASE_URL}/${ASSET}" -o "$TMP/${ASSET}"
curl -fsSL --proto '=https' --tlsv1.2 "$CHECKSUM_URL" -o "$TMP/checksums.txt"

expected="$(grep " ${ASSET}\$" "$TMP/checksums.txt" | awk '{print $1}')"
actual="$(sha256 "$TMP/${ASSET}")"
if [ "${expected:-}" != "$actual" ]; then
  echo "hlw: checksum mismatch (got $actual, expected $expected)" >&2; exit 1
fi
log "verified checksum for ${ASSET}"

DEST="${HLW_PREFIX}/hlw"
if ! mkdir -p "$HLW_PREFIX" >/dev/null 2>&1 || [ ! -w "$HLW_PREFIX" ]; then
  echo "hlw: cannot write to $HLW_PREFIX without sudo; retry with:" >&2
  echo "    curl ... | HLW_PREFIX=\"\$HOME/.local/bin\" bash   # or another writable folder" >&2
  exit 1
fi

tar -xzf "$TMP/${ASSET}" -C "$TMP"
install -m 0755 "$TMP/hlw" "$DEST"
chmod +x "$DEST"

log "installed hlw to $DEST"
if ! command -v hlw >/dev/null 2>&1; then
  warn "hlw not on PATH yet. Add $HLW_PREFIX to your PATH, e.g.:"
  warn "    export PATH=\"\$PATH:$HLW_PREFIX\""
fi

# --- agent integrations -------------------------------------------------------
# When an agent hlw can launch is installed, set up the pieces it needs so
# "hlw launch <harness>" works without manual configuration. Every step is
# idempotent, backs up a changed file, and can be skipped with
# HLW_NO_AGENT_SETUP=1. Nothing here touches shell startup files.
setup_agents() {
  local assets="$1"

  if [ "${HLW_NO_AGENT_SETUP:-0}" = "1" ]; then
    log "HLW_NO_AGENT_SETUP=1; skipping agent integrations"
    return 0
  fi

  # pi: dynamic mlx-serve provider extension. pi resolves --model provider/id
  # against its own registry, so the extension registers whatever the
  # mlx-serve endpoint serves at startup.
  if command -v pi >/dev/null 2>&1; then
    install_asset "$assets/pi/hlw-mlx-serve.ts" "${HOME:-}/.pi/agent/extensions/hlw-mlx-serve.ts" "pi extension"
  fi

  # opencode: same idea as a plugin; its config hook registers the provider.
  if command -v opencode >/dev/null 2>&1; then
    install_asset "$assets/opencode/hlw-mlx-serve.ts" "${HOME:-}/.config/opencode/plugin/hlw-mlx-serve.ts" "opencode plugin"
  fi
}

# install_asset SRC DEST LABEL — copy SRC to DEST unless identical; back up a
# changed existing file.
install_asset() {
  local src="$1" dest="$2" label="$3"
  [ -f "$src" ] || return 0
  mkdir -p "$(dirname "$dest")"
  if [ -f "$dest" ] && cmp -s "$src" "$dest"; then
    log "$label already up to date"
    return 0
  fi
  if [ -f "$dest" ]; then
    cp "$dest" "$dest.bak-$(date +%s)"
  fi
  install -m 0644 "$src" "$dest"
  log "installed $label to $dest"
}

setup_agents "$TMP/assets"
