#!/usr/bin/env bash
# The Go Cryptographic Module the -fips binaries are built with, and the one
# place it is pinned. Sourced, never run: ci/release-build.sh reads it for a
# -fips platform spec, the release workflow passes SYVER_GOFIPS140 to
# goreleaser's binaries-fips build, and internal/repotest/fips_release_test.go
# fails PR CI when the toolchain can no longer build it.
#
# SYVER_GOFIPS140 is the GOFIPS140 value for those builds: an explicit module
# version, never the `certified` or `inprocess` alias, which change with the
# Go toolchain. It must name a version the toolchain ships in
# $(go env GOROOT)/lib/fips140/; the Go toolchain removes a module version
# once a newer one holds a CMVP certificate, and the build then fails.
#
# SYVER_GOFIPS140_MIN_GO is the oldest Go release that carries that module
# version's final iteration, the one the certificate covers. Earlier Go
# releases ship an earlier iteration under the same version name, so a build
# with one of them links a different module. Both values come from
# https://go.dev/doc/security/fips140; change them together.
SYVER_GOFIPS140=v1.26.0
SYVER_GOFIPS140_MIN_GO=go1.27.5

# fips140_go_at_least CURRENT MINIMUM succeeds when the Go version CURRENT
# (as `go env GOVERSION` prints it, e.g. go1.27.5 or go1.28rc1) is at or above
# MINIMUM. A release candidate or beta of go1.X sorts below go1.X.0. A version
# it cannot read, such as a development toolchain's "devel go1.28-...", is
# treated as below, as go/version.Compare treats an invalid version.
fips140_go_at_least() {
  local cur min
  cur=$(fips140_go_key "$1") || return 1
  min=$(fips140_go_key "$2") || return 1
  [ "$(printf '%s\n%s\n' "$cur" "$min" | LC_ALL=C sort | head -n 1)" = "$min" ]
}

# fips140_go_key VERSION prints a key that sorts like the Go version, or fails
# for a version it cannot read: major, minor and patch as six-digit fields,
# then 1 for a release or 0 plus the pre-release (rc/beta) number.
fips140_go_key() {
  local v="${1%%[ +-]*}" pre="" stage=1 major minor patch=0
  case "$v" in go1.*) v="${v#go}" ;; *) return 1 ;; esac
  case "$v" in
    *rc*)   pre="${v##*rc}";   v="${v%rc*}";   stage=0 ;;
    *beta*) pre="${v##*beta}"; v="${v%beta*}"; stage=0 ;;
  esac
  major="${v%%.*}"; v="${v#*.}"
  minor="${v%%.*}"
  case "$v" in *.*) patch="${v#*.}" ;; esac
  case "$major$minor$patch$pre" in *[!0-9]*) return 1 ;; esac
  [ -n "$major" ] && [ -n "$minor" ] || return 1
  printf '%06d.%06d.%06d.%d.%06d\n' "$major" "$minor" "$patch" "$stage" "${pre:-0}"
}
