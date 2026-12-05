#!/usr/bin/env bash
# © 2024–2026 ĀYŌDÈ: Organization for the Advancement of Youth through Opportunities in Digital Education.
# SPDX-License-Identifier: MIT
#
# Licensed under the MIT License. See LICENSE in the repository root.
# https://ayode.institute
#
# install.sh checks the prerequisites, validates the repository, builds oribi and
# installs the executable and its license. It mounts nothing, starts nothing and
# reads no registry.

set -o errexit
set -o nounset
set -o pipefail

readonly REQUIRED_GO_MAJOR=1
readonly REQUIRED_GO_MINOR=27
readonly REQUIRED_GO_PATCH=4

readonly INSTALL_ROOT="${ORIBI_INSTALL_ROOT:-${HOME}/.local}"
readonly BIN_DIR="${ORIBI_BIN_DIR:-${INSTALL_ROOT}/bin}"
readonly SHARE_DIR="${INSTALL_ROOT}/share/oribi"

CHECK_ONLY=0
DRY_RUN=0

usage() {
  cat <<'USAGE'
Usage: ./install.sh [--check] [--dry-run]

  --check    report prerequisites and exit; change nothing
  --dry-run  describe the installation and exit; change nothing

Environment:
  ORIBI_INSTALL_ROOT  installation prefix (default: ~/.local)
  ORIBI_BIN_DIR       executable directory (default: <prefix>/bin)
USAGE
}

while [ "$#" -gt 0 ]; do
  case "$1" in
    --check)   CHECK_ONLY=1 ;;
    --dry-run) DRY_RUN=1 ;;
    -h|--help) usage; exit 0 ;;
    *) echo "install.sh: unknown argument $1" >&2; usage >&2; exit 2 ;;
  esac
  shift
done

repository_root="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

# go_version_ok reports whether the installed Go satisfies the go.mod floor.
go_version_ok() {
  local version major minor patch
  version="$(go env GOVERSION 2>/dev/null | sed 's/^go//; s/[^0-9.].*$//')"
  [ -n "${version}" ] || return 1
  major="${version%%.*}"
  version="${version#*.}"
  minor="${version%%.*}"
  version="${version#*.}"
  patch="${version%%.*}"
  patch="${patch:-0}"
  if [ "${major}" -ne "${REQUIRED_GO_MAJOR}" ]; then
    if [ "${major}" -gt "${REQUIRED_GO_MAJOR}" ]; then return 0; fi
    return 1
  fi
  if [ "${minor}" -ne "${REQUIRED_GO_MINOR}" ]; then
    if [ "${minor}" -gt "${REQUIRED_GO_MINOR}" ]; then return 0; fi
    return 1
  fi
  if [ "${patch}" -ge "${REQUIRED_GO_PATCH}" ]; then return 0; fi
  return 1
}

check_prerequisites() {
  local failed=0
  if ! command -v go >/dev/null 2>&1; then
    echo "MISSING  go (${REQUIRED_GO_MAJOR}.${REQUIRED_GO_MINOR}.${REQUIRED_GO_PATCH} or newer)" >&2
    failed=1
  elif ! go_version_ok; then
    echo "TOO OLD  $(go env GOVERSION) < ${REQUIRED_GO_MAJOR}.${REQUIRED_GO_MINOR}.${REQUIRED_GO_PATCH}" >&2
    failed=1
  else
    echo "ok       $(go env GOVERSION)"
  fi
  for tool in git make; do
    if command -v "${tool}" >/dev/null 2>&1; then
      echo "ok       ${tool}"
    else
      echo "MISSING  ${tool}" >&2
      failed=1
    fi
  done
  echo "ok       no other prerequisite: oribi needs no FUSE, credential or network access"
  return "${failed}"
}

describe() {
  echo "prefix      ${INSTALL_ROOT}"
  echo "executable  ${BIN_DIR}/oribi"
  echo "license     ${SHARE_DIR}/LICENSE"
  echo "source      ${repository_root}"
}

if [ "${CHECK_ONLY}" -eq 1 ]; then
  check_prerequisites
  exit $?
fi

if [ "${DRY_RUN}" -eq 1 ]; then
  check_prerequisites || true
  echo
  echo "would install:"
  describe
  exit 0
fi

check_prerequisites

cd "${repository_root}"

echo "==> validating"
make check

echo "==> building"
revision="$(git describe --tags --always --dirty 2>/dev/null || echo devel)"
mkdir -p "${repository_root}/bin"
go build -trimpath -ldflags "-X main.version=${revision}" \
  -o "${repository_root}/bin/oribi" ./cmd/oribi

echo "==> installing"
mkdir -p "${BIN_DIR}" "${SHARE_DIR}"
install -m 0755 "${repository_root}/bin/oribi" "${BIN_DIR}/oribi"
install -m 0644 "${repository_root}/LICENSE" "${SHARE_DIR}/LICENSE"
install -m 0644 "${repository_root}/THIRD-PARTY-NOTICES.txt" "${SHARE_DIR}/THIRD-PARTY-NOTICES.txt"

echo
echo "installed oribi ${revision}"
describe
echo
echo "Add ${BIN_DIR} to PATH if it is not already there, then:"
echo "  oribi live --root /path/to/registry"
