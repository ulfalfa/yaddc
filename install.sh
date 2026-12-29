#!/bin/sh
# Installs the latest yaddc release (macOS, Apple Silicon).
#   curl -fsSL https://raw.githubusercontent.com/ulfalfa/yaddc/main/install.sh | sh
# Optional env: YADDC_VERSION (e.g. v0.1.0), INSTALL_DIR (default: ~/.local/bin)
set -eu

repo="ulfalfa/yaddc"

fail() {
  echo "install.sh: $1" >&2
  exit 1
}

[ "$(uname -s)" = "Darwin" ] || fail "macOS only: yaddc uses the IOAVService API"
[ "$(uname -m)" = "arm64" ] || fail "Apple Silicon only: Intel Macs are not supported"

install_dir="${INSTALL_DIR:-$HOME/.local/bin}"

version="${YADDC_VERSION:-}"
if [ -z "$version" ]; then
  # /releases/latest redirects to /releases/tag/<version>
  latest_url=$(curl -fsSL -o /dev/null -w '%{url_effective}' "https://github.com/${repo}/releases/latest") \
    || fail "cannot reach GitHub: check your network connection"
  version="${latest_url##*/}"
  case "$version" in
    v[0-9]*) ;;
    *) fail "no release found at ${latest_url}: publish one first or set YADDC_VERSION" ;;
  esac
fi

file="yaddc_${version}_darwin_arm64.tar.gz"
base="https://github.com/${repo}/releases/download/${version}"

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

echo "Downloading yaddc ${version}"
curl -fsSL -o "${tmp}/${file}" "${base}/${file}" \
  || fail "download of ${base}/${file} failed: check that version ${version} exists"
curl -fsSL -o "${tmp}/checksums.txt" "${base}/checksums.txt" \
  || fail "download of ${base}/checksums.txt failed"

(cd "$tmp" && grep " ${file}\$" checksums.txt | shasum -a 256 -c -) \
  || fail "checksum mismatch for ${file}: do not install, retry or report an issue"

tar -xzf "${tmp}/${file}" -C "$tmp" yaddc
mkdir -p "$install_dir" || fail "cannot create ${install_dir}: set INSTALL_DIR to a writable directory"
install -m 0755 "${tmp}/yaddc" "${install_dir}/yaddc" \
  || fail "cannot write to ${install_dir}: set INSTALL_DIR to a writable directory"

echo "Installed ${install_dir}/yaddc ($("${install_dir}/yaddc" --version))"
case ":${PATH}:" in
  *":${install_dir}:"*) ;;
  *) echo "Note: ${install_dir} is not in your PATH" ;;
esac
