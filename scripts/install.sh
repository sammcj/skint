#!/usr/bin/env bash
# Installs the skint binary from a GitHub release, verifying its SHA-256
# checksum. Falls back to building from source when no release binary exists
# for the platform or the download fails.
#
# Environment:
#   VERSION      release tag to install (default: latest), e.g. v1.4.0
#   INSTALL_DIR  install directory (default: $SKINT_BIN or ~/.local/bin)
set -euo pipefail

readonly REPO="sammcj/skint"
readonly VERSION="${VERSION:-latest}"
# Release binaries CI publishes; keep in sync with build-and-release.yml.
readonly SUPPORTED_PLATFORMS="linux-amd64 linux-arm64 darwin-arm64"

info() { printf '> %s\n' "${*}"; }
warn() { printf 'warning: %s\n' "${*}" >&2; }
die() {
    printf 'error: %s\n' "${*}" >&2
    exit 1
}

tmp_dir=$(mktemp -d "${TMPDIR:-/tmp}/skint-install.XXXXXX")
trap 'rm -rf "${tmp_dir}"' EXIT

detect_platform() {
    local os arch
    os=$(uname -s | tr '[:upper:]' '[:lower:]')
    arch=$(uname -m)
    case "${arch}" in
        x86_64 | amd64) arch="amd64" ;;
        arm64 | aarch64) arch="arm64" ;;
    esac
    printf '%s-%s\n' "${os}" "${arch}"
}

# Resolves "latest" to a tag for a source build. Release downloads use the
# /releases/latest/download redirect instead, which isn't rate limited like the
# API. Empty output means build the default branch.
source_tag() {
    if [[ "${1}" != "latest" ]]; then
        printf '%s' "${1}"
        return
    fi
    curl -fsSL "https://api.github.com/repos/${REPO}/releases/latest" |
        sed -nE 's/.*"tag_name": *"([^"]+)".*/\1/p' | head -n 1 || true
}

sha256() {
    if command -v sha256sum >/dev/null 2>&1; then
        sha256sum "${1}" | awk '{print $1}'
    else
        shasum -a 256 "${1}" | awk '{print $1}'
    fi
}

# Returns non-zero when the release can't be downloaded, so the caller can
# build from source. A checksum mismatch is fatal instead.
download_and_install() {
    local tag="${1}" asset="skint-${2}" bin_dir="${3}"
    local base="https://github.com/${REPO}/releases/download/${tag}"
    if [[ "${tag}" == "latest" ]]; then
        base="https://github.com/${REPO}/releases/latest/download"
    fi

    info "Downloading ${asset} ${tag}"
    curl -fsSL "${base}/${asset}" -o "${tmp_dir}/${asset}" || return 1
    curl -fsSL "${base}/SHA256SUMS" -o "${tmp_dir}/SHA256SUMS" || return 1

    local expected actual
    expected=$(awk -v f="${asset}" '$2 == f || $2 == "*" f {print $1}' "${tmp_dir}/SHA256SUMS")
    [[ -n "${expected}" ]] || die "${asset} is not listed in the release's SHA256SUMS"
    actual=$(sha256 "${tmp_dir}/${asset}")
    [[ "${actual}" == "${expected}" ]] || die "checksum mismatch for ${asset}: expected ${expected}, got ${actual}"
    info "Checksum verified"

    mkdir -p "${bin_dir}"
    chmod 0755 "${tmp_dir}/${asset}"
    mv -f "${tmp_dir}/${asset}" "${bin_dir}/skint"
}

build_from_source() {
    local tag="${1}" bin_dir="${2}"
    local src="${tmp_dir}/src"

    command -v git >/dev/null 2>&1 || die "git is required to build from source"
    command -v go >/dev/null 2>&1 || die "Go is required to build from source: https://go.dev/dl/"

    info "Building ${tag:-the default branch} from source"
    if [[ -n "${tag}" ]]; then
        git clone --quiet --depth 1 --branch "${tag}" "https://github.com/${REPO}.git" "${src}"
    else
        git clone --quiet --depth 1 "https://github.com/${REPO}.git" "${src}"
    fi

    # No Go version check: go build fetches the toolchain go.mod asks for
    mkdir -p "${bin_dir}"
    go build -C "${src}" -ldflags "-s -w -X main.version=${tag#v}" -o "${bin_dir}/skint" .
}

check_path() {
    local bin_dir="${1}"
    [[ ":${PATH}:" == *":${bin_dir}:"* ]] && return
    warn "${bin_dir} is not in your PATH. Add it to your shell profile:"
    printf "  export PATH=\"%s:\$PATH\"\n" "${bin_dir}"
}

main() {
    cat <<'EOF'
     _    _       _
 ___| | _(_)_ __ | |_
/ __| |/ / | '_ \| __|
\__ \   <| | | | | |_
|___/_|\_\_|_| |_|\__|

EOF

    local platform bin_dir tag
    platform=$(detect_platform)
    bin_dir="${INSTALL_DIR:-${SKINT_BIN:-${HOME}/.local/bin}}"

    tag="${VERSION}"
    if [[ "${tag}" != "latest" && "${tag}" != v* ]]; then
        tag="v${tag}"
    fi
    info "Platform: ${platform}, version: ${tag}, install directory: ${bin_dir}"

    if [[ " ${SUPPORTED_PLATFORMS} " != *" ${platform} "* ]]; then
        warn "no release binary for ${platform} (available: ${SUPPORTED_PLATFORMS})"
        build_from_source "$(source_tag "${tag}")" "${bin_dir}"
    elif ! download_and_install "${tag}" "${platform}" "${bin_dir}"; then
        warn "release download failed"
        build_from_source "$(source_tag "${tag}")" "${bin_dir}"
    fi

    info "Installed $("${bin_dir}/skint" --version 2>/dev/null || printf 'skint')"
    check_path "${bin_dir}"
    printf '\nRun skint to configure a provider, or skint --help for all commands.\n'
}

main
