#!/usr/bin/env bash
# One-liner installer for gitr (git-randomizer).
#
#   curl -fsSL https://raw.githubusercontent.com/Andr0id88/git-randomizer/main/install.sh | bash
#
# Environment overrides:
#   GITR_VERSION       release tag to install, e.g. v1.2.3 (default: latest)
#   GITR_INSTALL_DIR   where to put the binary (default: $HOME/.local/bin)
#   GITR_USE_SUDO=1    allow sudo when GITR_INSTALL_DIR is not writable
#   GITR_DOWNLOAD_BASE base URL for release assets (mirrors and testing)

set -euo pipefail

REPO="Andr0id88/git-randomizer"
BINARY_NAME="gitr"
GITR_VERSION="${GITR_VERSION:-}"
GITR_INSTALL_DIR="${GITR_INSTALL_DIR:-$HOME/.local/bin}"
GITR_USE_SUDO="${GITR_USE_SUDO:-0}"
GITR_DOWNLOAD_BASE="${GITR_DOWNLOAD_BASE:-https://github.com/${REPO}/releases/download}"

say() { printf '%s\n' "$*"; }
die() { printf 'Error: %s\n' "$*" >&2; exit 1; }

need() { command -v "$1" >/dev/null 2>&1 || die "'$1' is required but not installed."; }
need curl
need uname
need mktemp

detect_platform() {
    local os arch
    case "$(uname -s)" in
        Linux*)  os=linux ;;
        Darwin*) os=darwin ;;
        *) die "Unsupported OS: $(uname -s). Windows users: grab gitr-windows-amd64.exe from the releases page." ;;
    esac
    case "$(uname -m)" in
        x86_64 | amd64)  arch=amd64 ;;
        aarch64 | arm64) arch=arm64 ;;
        *) die "Unsupported architecture: $(uname -m)" ;;
    esac
    printf '%s-%s\n' "$os" "$arch"
}

# Resolve the latest tag by following the /releases/latest redirect.
# No GitHub API call, no jq, no grep -P, no rate limits.
latest_tag() {
    local url tag
    url="$(curl -fsSLI -o /dev/null -w '%{url_effective}' "https://github.com/${REPO}/releases/latest")" \
        || die "Could not reach GitHub to find the latest release."
    tag="${url##*/}"
    case "$tag" in
        v*) printf '%s\n' "$tag" ;;
        *) die "Could not determine the latest release (got '$url')." ;;
    esac
}

sha256_of() {
    if command -v sha256sum >/dev/null 2>&1; then
        sha256sum "$1" | awk '{print $1}'
    elif command -v shasum >/dev/null 2>&1; then
        shasum -a 256 "$1" | awk '{print $1}'
    else
        die "Need sha256sum or shasum to verify the download."
    fi
}

PLATFORM="$(detect_platform)"
ASSET="${BINARY_NAME}-${PLATFORM}"
say "Detected platform: ${PLATFORM}"

if [ -z "$GITR_VERSION" ]; then
    GITR_VERSION="$(latest_tag)"
    say "Latest release: ${GITR_VERSION}"
else
    say "Requested release: ${GITR_VERSION}"
fi

TMP_DIR="$(mktemp -d)"
trap 'rm -rf -- "$TMP_DIR"' EXIT

BASE_URL="${GITR_DOWNLOAD_BASE}/${GITR_VERSION}"
say "Downloading ${BASE_URL}/${ASSET}"
curl -fsSL -o "${TMP_DIR}/${ASSET}" "${BASE_URL}/${ASSET}" \
    || die "Download failed. Does release ${GITR_VERSION} have an asset named ${ASSET}?"
curl -fsSL -o "${TMP_DIR}/checksums.txt" "${BASE_URL}/checksums.txt" \
    || die "Could not download checksums.txt for ${GITR_VERSION}; refusing to install an unverified binary."

EXPECTED="$(awk -v f="$ASSET" '{ n = $2; sub(/^\*/, "", n); if (n == f) { print $1; exit } }' "${TMP_DIR}/checksums.txt")"
[ -n "$EXPECTED" ] || die "checksums.txt has no entry for ${ASSET}."
ACTUAL="$(sha256_of "${TMP_DIR}/${ASSET}")"
if [ "$EXPECTED" != "$ACTUAL" ]; then
    die "Checksum mismatch for ${ASSET}: expected ${EXPECTED}, got ${ACTUAL}. Not installing."
fi
say "Checksum OK (${ACTUAL})"

chmod +x "${TMP_DIR}/${ASSET}"
TARGET="${GITR_INSTALL_DIR}/${BINARY_NAME}"

install_plain() {
    mkdir -p "$GITR_INSTALL_DIR" 2>/dev/null || return 1
    [ -w "$GITR_INSTALL_DIR" ] || return 1
    # Write to a temp name and rename, so a running gitr is never half-overwritten.
    cat "${TMP_DIR}/${ASSET}" > "${TARGET}.tmp.$$" || return 1
    chmod 0755 "${TARGET}.tmp.$$"
    command mv -f "${TARGET}.tmp.$$" "$TARGET"
}

if install_plain; then
    :
elif [ "$GITR_USE_SUDO" = "1" ] && command -v sudo >/dev/null 2>&1; then
    say "${GITR_INSTALL_DIR} is not writable; using sudo as requested (GITR_USE_SUDO=1)."
    sudo mkdir -p "$GITR_INSTALL_DIR"
    sudo install -m 0755 "${TMP_DIR}/${ASSET}" "$TARGET"
else
    rm -f "${TARGET}.tmp.$$" 2>/dev/null || true
    say "" >&2
    say "Cannot write to ${GITR_INSTALL_DIR}." >&2
    say "Pick a directory you own:" >&2
    say "  curl -fsSL https://raw.githubusercontent.com/${REPO}/main/install.sh | GITR_INSTALL_DIR=\"\$HOME/bin\" bash" >&2
    say "or explicitly allow sudo:" >&2
    say "  curl -fsSL https://raw.githubusercontent.com/${REPO}/main/install.sh | GITR_INSTALL_DIR=/usr/local/bin GITR_USE_SUDO=1 bash" >&2
    exit 1
fi

say ""
say "${BINARY_NAME} ${GITR_VERSION} installed to ${TARGET}"

case ":${PATH}:" in
    *":${GITR_INSTALL_DIR}:"*)
        say "Run 'hash -r' (bash) or 'rehash' (zsh) if your shell cannot find it yet." ;;
    *)
        say ""
        say "Heads up: ${GITR_INSTALL_DIR} is not in your PATH. Add this to your shell config:"
        say ""
        say "  export PATH=\"${GITR_INSTALL_DIR}:\$PATH\""
        ;;
esac

say ""
say "Installation complete. Your commit messages will never be boring again."
