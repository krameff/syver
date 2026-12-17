#!/usr/bin/env bash
# Checks the release signatures the way users check them: the ML-DSA signer
# from this tree (internal/cmd/mldsasign) signs with throwaway keys, and the
# OpenSSL on PATH verifies with the commands docs/installation.md gives, read
# from the page. Every `<!-- example: e2e:mldsa-* -->` and `e2e:sig-*` example
# in README.md and docs/ is run here.
#
#   ci/mldsa-interop.sh
#
#   SYVER_MLDSA_DOCKER=1   also run the docs' container line in debian:trixie,
#                          and the older-OpenSSL examples in debian:bookworm
#                          (needs Docker and network)
#   SYVER_DOC_RELEASES=1   also run the gpg examples against the published
#                          releases they name, and the release download and
#                          sha256sum errors (needs network and gpg). The
#                          ML-DSA example's release counts as pending until it
#                          is published.
#
# Fails, never skips, when the OpenSSL on PATH cannot verify ML-DSA-87. A
# signature that should be rejected must fail with OpenSSL's own reason,
# "Signature Verification Failure", not merely exit non-zero: "Can't open"
# (a missing file) or "Can't set parameter" (an unknown option) fails the
# script. The last line is "mldsa-interop: all N checks passed", followed by
# what was not run and what is pending, if anything.
#
# Keys and scratch live in a directory under $TMPDIR, outside the repository,
# removed on exit. Never a real key: every key here is made by OpenSSL for
# this run.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "${ROOT}"
# shellcheck source=ci/lib/doc-example.sh
. ci/lib/doc-example.sh

DOC=docs/installation.md
REPO_PEM=krameff-syver-key-mldsa.pem
RECIPE_PREFIX='openssl pkeyutl -verify -pubin -inkey krameff-syver-key-mldsa.pem -rawin '
CONTAINER_PREFIX='docker run --rm -e SYVER_VER="$SYVER_VER" '
# OpenSSL 3.0, for the older-OpenSSL examples. Re-measure the digest with
# `docker pull debian:bookworm` and `docker image inspect --format
# '{{index .RepoDigests 0}}' debian:bookworm` when bumping it.
OLD_OPENSSL_IMAGE="debian:bookworm@sha256:1d04200c2ece1d4d75a2a6f8e11ebce7d86a2ae28b34bb2c9cbb3ee9f4953e75"
RELEASES_URL="https://github.com/krameff/syver/releases/download"

# Every example this script runs. A docs example it does not know fails, and
# so does a name listed here that the run never reaches. internal/doctest's
# TestDocExamplesAreOwned reads this list.
KNOWN="mldsa-verify mldsa-fingerprint mldsa-openssl-check mldsa-openssl30 mldsa-container
mldsa-errors sig-rsa sig-readme-rsa sig-ed25519 sig-errors"

CHECKS=0
NOTRUN=""
PENDING=""
log() { echo "mldsa-interop: $*"; }
ok() { CHECKS=$((CHECKS + 1)); log "ok   $*"; }
# die prints to stderr, so a failure inside $(...) is still shown.
die() { log "FAIL $*" >&2; exit 1; }
TMP="$(mktemp -d "${TMPDIR:-/tmp}/mldsa-interop.XXXXXX")"
# The examples read so far, one name per line: block runs in a subshell, so a
# file rather than a variable.
RAN="${TMP}/ran"
: >"${RAN}"
ran() { echo "$1" >>"${RAN}"; }
notrun() { NOTRUN="${NOTRUN:+${NOTRUN}, }$1"; ran "$1"; }
PULLED=""
cleanup() {
  local img
  for img in ${PULLED}; do docker rmi "${img}" >/dev/null 2>&1 || true; done
  rm -rf "${TMP}"
}
trap cleanup EXIT
# A command that stops the script under set -e says where.
trap 'log "FAIL: line ${LINENO} exited $?" >&2' ERR

# Outputs gathered for the troubleshooting tables.
OBSERVED_MLDSA="${TMP}/observed-mldsa"
OBSERVED_SIG="${TMP}/observed-sig"
: >"${OBSERVED_MLDSA}"
: >"${OBSERVED_SIG}"

# page_of NAME prints the page that marks e2e:NAME.
page_of() {
  local p
  for p in README.md docs/*.md; do
    if doc_example_names "${p}" "e2e:$1" | grep -qx "e2e:$1"; then echo "${p}"; return 0; fi
  done
  return 1
}

# block NAME writes the example to a file and prints its path.
block() {
  local page f="${TMP}/block-$1"
  page="$(page_of "$1")" || die "no page marks e2e:$1"
  doc_example "${page}" "e2e:$1" >"${f}" || die "cannot read e2e:$1 from ${page}"
  ran "$1"
  echo "${f}"
}

# block_version FILE prints the version a block sets with SYVER_VER=.
block_version() {
  sed -n 's/^SYVER_VER=\(v[0-9][^ ]*\).*/\1/p' "$1" | sed -n 1p
}

# run_block FILE DIR [VAR=VALUE...]: runs a bash example in DIR, stopping at
# the first command that fails, and prints its output and stderr.
run_block() {
  local f="$1" dir="$2"; shift 2
  (cd "${dir}" && env "$@" bash -e "${f}" 2>&1)
}

# expect_rejected LABEL COMMAND...: the command must fail and say why the way
# OpenSSL rejects a signature: "Signature Verification Failure", and neither
# "Can't open" (a missing file) nor "Can't set parameter" (an unknown option).
expect_rejected() {
  local label="$1" out rc=0
  shift
  out="$("$@" 2>&1)" || rc=$?
  printf '%s\n' "${out}" >>"${OBSERVED_MLDSA}"
  [ "${rc}" -ne 0 ] || die "${label}: verified, want it rejected"
  if ! grep -q 'Signature Verification Failure' <<<"${out}"; then
    die "${label}: exit ${rc} without \"Signature Verification Failure\": ${out}"
  fi
  if grep -q -e "Can't open" -e "Can't set parameter" <<<"${out}"; then
    die "${label}: failed for another reason: ${out}"
  fi
  ok "${label}: rejected with Signature Verification Failure"
}

# doc_line PREFIX: the one line of the docs page starting with PREFIX.
doc_line() {
  local lines n
  lines="$(tr -d '\r' <"${DOC}" | awk -v p="$1" 'index($0, p) == 1')"
  n="$(grep -c . <<<"${lines}" || true)"
  [ "${n}" -eq 1 ] || die "${DOC} has ${n} lines starting \"$1\", want exactly one"
  echo "${lines}"
}

# match EXPECTED ACTUAL: each expected line equals the actual line, in order,
# except that a line "..." matches any number of lines.
match() {
  awk -v ef="$1" -v af="$2" '
    function m(i, j,   k) {
      if (i > ne) return j > na
      if (E[i] == "...") {
        for (k = j; k <= na + 1; k++) if (m(i + 1, k)) return 1
        return 0
      }
      if (j > na || E[i] != A[j]) return 0
      return m(i + 1, j + 1)
    }
    BEGIN {
      while ((getline l < ef) > 0) E[++ne] = l
      while ((getline l < af) > 0) A[++na] = l
      while (ne > 0 && E[ne] == "") ne--
      while (na > 0 && A[na] == "") na--
      exit !m(1, 1)
    }'
}

# table_texts FILE: the texts quoted in the first column of a troubleshooting
# table, one per line (every `...` span in that column).
table_texts() {
  awk -F'|' 'NR > 2 { print $2 }' "$1" | grep -o '`[^`]*`' | tr -d '`'
}

# text_seen TEXT FILE: whether a line of FILE shows TEXT, where <...> in TEXT
# stands for any text.
text_seen() {
  local re
  re="$(printf '%s' "$1" | sed -e 's/[][\.*^$/+?(){}|]/\\&/g' -e 's/<[^>]*>/.*/g')"
  grep -qE -- "${re}" "$2"
}

# docker_image IMAGE: pulls IMAGE if it is not present, and removes it on
# exit if it was pulled here.
docker_image() {
  if ! docker image inspect "$1" >/dev/null 2>&1; then
    docker pull -q "$1" >/dev/null || die "cannot pull $1"
    PULLED="${PULLED} $1"
  fi
}

# --- 1. what runs ---------------------------------------------------------
log "openssl: $(openssl version)"
log "go: $(go version)"
dirty="$(git status --porcelain 2>/dev/null | wc -l | tr -d ' ')"
log "tree: $(git rev-parse HEAD 2>/dev/null || echo unknown), ${dirty} changed files"

# --- 2. this OpenSSL can verify ML-DSA-87 ---------------------------------
b="$(block mldsa-openssl-check)"
out="$(run_block "${b}" "${TMP}" || true)"
if ! grep -q -i 'ML-DSA-87' <<<"${out}"; then
  die "this OpenSSL cannot verify ML-DSA; use OpenSSL 3.5 or later ($(openssl version))"
fi
ok "mldsa-openssl-check: $(openssl version) lists ML-DSA-87"

# --- 3. the signer from this tree -------------------------------------------
go build -o "${TMP}/bin/mldsasign" ./internal/cmd/mldsasign || die "cannot build internal/cmd/mldsasign"
SIGNER="${TMP}/bin/mldsasign"
ok "built internal/cmd/mldsasign"

# --- 4. two throwaway keys, by OpenSSL ----------------------------------------
K="${TMP}/keys"
mkdir -p "${K}"
for k in k1 k2; do
  (umask 077 && openssl genpkey -algorithm ML-DSA-87 -provparam ml-dsa.output_formats=seed-only -out "${K}/${k}.key")
  openssl pkey -in "${K}/${k}.key" -pubout -out "${K}/${k}.pub.pem"
done
ok "OpenSSL made two seed-only ML-DSA-87 keys"

# --- 5. the signer signs --------------------------------------------------------
A="${TMP}/a"
mkdir -p "${A}"
printf 'release asset\n' >"${A}/dsyver"
(cd "${A}" && sha256sum dsyver >syver_0.0.0_SHA256SUMS)
printf 'another file\n' >"${A}/other.txt"
cp "${K}/k1.pub.pem" "${A}/${REPO_PEM}"
"${SIGNER}" sign -o "${A}/syver_0.0.0_SHA256SUMS.mldsa.sig" "${A}/syver_0.0.0_SHA256SUMS" <"${K}/k1.key" ||
  die "mldsasign could not sign syver_0.0.0_SHA256SUMS"
"${SIGNER}" sign -o "${A}/other.txt.mldsa.sig" "${A}/other.txt" <"${K}/k1.key" || die "mldsasign could not sign other.txt"
ok "mldsasign signed two files"

# --- 6. the docs' recipe verifies it ------------------------------------------
recipe="$(doc_line "${RECIPE_PREFIX}")"
out="$(cd "${A}" && SYVER_VER=v0.0.0 bash -c "${recipe}" 2>&1)" || die "the docs' recipe rejects the signer's signature: ${out}"
grep -qx 'Signature Verified Successfully' <<<"${out}" || die "the docs' recipe printed: ${out}"
ok "the docs' recipe verifies the signer's signature"

# --- 6b. the whole ML-DSA example, as written ---------------------------------
b="$(block mldsa-verify)"
ver="$(block_version "${b}")"
[ -n "${ver}" ] || die "e2e:mldsa-verify sets no SYVER_VER"
B="${TMP}/b"
mkdir -p "${B}"
printf 'release asset\n' >"${B}/dsyver"
cp "${K}/k1.pub.pem" "${B}/${REPO_PEM}"
(cd "${B}" && sha256sum dsyver "${REPO_PEM}" >"syver_${ver#v}_SHA256SUMS")
"${SIGNER}" sign -o "${B}/syver_${ver#v}_SHA256SUMS.mldsa.sig" "${B}/syver_${ver#v}_SHA256SUMS" <"${K}/k1.key" ||
  die "mldsasign could not sign syver_${ver#v}_SHA256SUMS"
out="$(run_block "${b}" "${B}")" || die "e2e:mldsa-verify failed: ${out}"
grep -qx 'Signature Verified Successfully' <<<"${out}" || die "e2e:mldsa-verify printed: ${out}"
grep -qx "${REPO_PEM}: OK" <<<"${out}" || die "e2e:mldsa-verify: no \"${REPO_PEM}: OK\": ${out}"
ok "mldsa-verify, as written, for ${ver}: Signature Verified Successfully and ${REPO_PEM}: OK"
# The recipe in a shell where SYVER_VER is not set.
rc=0
out="$(cd "${B}" && env -u SYVER_VER bash -c "${recipe}" 2>&1)" || rc=$?
printf '%s\n' "${out}" >>"${OBSERVED_MLDSA}"
[ "${rc}" -ne 0 ] && grep -q "Can't open \"syver__SHA256SUMS\"" <<<"${out}" || die "the recipe without SYVER_VER: rc ${rc}: ${out}"
ok "the recipe without SYVER_VER: Can't open \"syver__SHA256SUMS\""

# --- 7. what must be rejected -------------------------------------------------
S="syver_0.0.0_SHA256SUMS"
cp "${A}/${S}" "${TMP}/tampered"
printf 'x' >>"${TMP}/tampered"
: >"${TMP}/empty.sig"
openssl pkeyutl -sign -rawin -inkey "${K}/k1.key" -in "${A}/${S}" -pkeyopt context-string:x -out "${TMP}/context.sig"
expect_rejected "tampered file" \
  openssl pkeyutl -verify -pubin -inkey "${A}/${REPO_PEM}" -rawin -in "${TMP}/tampered" -sigfile "${A}/${S}.mldsa.sig"
expect_rejected "another ML-DSA-87 key" \
  openssl pkeyutl -verify -pubin -inkey "${K}/k2.pub.pem" -rawin -in "${A}/${S}" -sigfile "${A}/${S}.mldsa.sig"
expect_rejected "another file's signature" \
  openssl pkeyutl -verify -pubin -inkey "${A}/${REPO_PEM}" -rawin -in "${A}/${S}" -sigfile "${A}/other.txt.mldsa.sig"
expect_rejected "an empty signature" \
  openssl pkeyutl -verify -pubin -inkey "${A}/${REPO_PEM}" -rawin -in "${A}/${S}" -sigfile "${TMP}/empty.sig"
expect_rejected "a signature made with a context" \
  openssl pkeyutl -verify -pubin -inkey "${A}/${REPO_PEM}" -rawin -in "${A}/${S}" -sigfile "${TMP}/context.sig"

# --- 8. the repository's key is ML-DSA-87 -------------------------------------
first="$(openssl pkey -pubin -in "${REPO_PEM}" -noout -text | sed -n 1p)"
[ "${first}" = "ML-DSA-87 Public-Key:" ] || die "${REPO_PEM}: OpenSSL reads \"${first}\", want \"ML-DSA-87 Public-Key:\""
ok "${REPO_PEM}: ML-DSA-87 Public-Key:"

# --- 9. the published fingerprint is the repository key's ----------------------
EMPTY_SHA256="$(printf '' | sha256sum | cut -d' ' -f1)"
published="$(tr -d '\r' <"${DOC}" | grep -oE '[0-9a-f]{64}' | grep -vx "${EMPTY_SHA256}" | sort -u)"
[ "$(grep -c . <<<"${published}")" -eq 1 ] || die "${DOC} names $(grep -c . <<<"${published}") ML-DSA fingerprints, want one: ${published}"
b="$(block mldsa-fingerprint)"
F="${TMP}/f"
mkdir -p "${F}"
cp "${REPO_PEM}" "${F}/"
out="$(run_block "${b}" "${F}")" || die "e2e:mldsa-fingerprint failed: ${out}"
[ "${out}" = "${published}  -" ] || die "e2e:mldsa-fingerprint printed \"${out}\"; ${DOC} publishes ${published}"
ok "mldsa-fingerprint on ${REPO_PEM}: ${published}, as published"

# --- 10. the container line, and 10b. older OpenSSL -------------------------
container_line="$(doc_line "${CONTAINER_PREFIX}")"
b30="$(block mldsa-openssl30)"
if [ "${SYVER_MLDSA_DOCKER:-}" = 1 ]; then
  b="$(block mldsa-container)"
  grep -qxF "${container_line}" "${b}" || die "the line starting \"${CONTAINER_PREFIX}\" is not in e2e:mldsa-container"
  [ "$(block_version "${b}")" = "${ver}" ] || die "e2e:mldsa-container sets SYVER_VER $(block_version "${b}"), e2e:mldsa-verify ${ver}"
  docker_image debian:trixie
  out="$(run_block "${b}" "${B}")" || die "e2e:mldsa-container failed: ${out}"
  grep -qx 'Signature Verified Successfully' <<<"${out}" || die "e2e:mldsa-container printed: ${out}"
  ok "mldsa-container, as written: Signature Verified Successfully"

  # Each "$ " line of the console example runs in OpenSSL 3.0, in the
  # directory of 6b; its output must be the example's, "..." aside.
  C="${TMP}/c"
  mkdir -p "${C}"
  cp "${B}/${REPO_PEM}" "${B}/syver_${ver#v}_SHA256SUMS" "${B}/syver_${ver#v}_SHA256SUMS.mldsa.sig" "${C}/"
  n=0
  : >"${C}/run.sh"
  while IFS= read -r line || [ -n "${line}" ]; do
    if [[ "${line}" == '$ '* ]]; then
      n=$((n + 1))
      : >"${TMP}/want30.${n}"
      printf 'echo "@@@ %d"\n{ %s\n} 2>&1\n' "${n}" "${line#\$ }" >>"${C}/run.sh"
    elif [ "${n}" -eq 0 ]; then
      die "e2e:mldsa-openssl30: output before the first command"
    else
      printf '%s\n' "${line}" >>"${TMP}/want30.${n}"
    fi
  done <"${b30}"
  docker_image "${OLD_OPENSSL_IMAGE}"
  docker run --rm -e DEBIAN_FRONTEND=noninteractive --security-opt label=disable \
    -v "${C}:/w:ro" -w /w "${OLD_OPENSSL_IMAGE}" \
    sh -c 'apt-get update -qq >/dev/null && apt-get install -y -qq openssl >/dev/null 2>&1 && openssl version >&2 && sh /w/run.sh' \
    >"${TMP}/got30" 2>"${TMP}/got30.err" || true
  log "older OpenSSL: $(cat "${TMP}/got30.err")"
  cat "${TMP}/got30" >>"${OBSERVED_MLDSA}"
  for ((i = 1; i <= n; i++)); do
    awk -v n="${i}" '/^@@@ [0-9]+$/ { cur = $2; next } cur == n' "${TMP}/got30" >"${TMP}/got30.${i}"
    if ! match "${TMP}/want30.${i}" "${TMP}/got30.${i}"; then
      echo "--- e2e:mldsa-openssl30 command ${i}: want (docs) / got"
      diff "${TMP}/want30.${i}" "${TMP}/got30.${i}" | sed 's/^/    /' || true
      die "e2e:mldsa-openssl30: command ${i}'s output differs from the docs"
    fi
  done
  grep -qx "${EMPTY_SHA256}  -" "${TMP}/got30" || die "e2e:mldsa-openssl30: the fingerprint command did not print the SHA-256 of no input"
  ok "mldsa-openssl30, ${n} commands in ${OLD_OPENSSL_IMAGE%@*}: output as documented"
else
  notrun mldsa-container
  notrun mldsa-openssl30
fi

# --- the ML-DSA troubleshooting table ---------------------------------------
b="$(block mldsa-errors)"
while IFS= read -r text; do
  [ -n "${text}" ] || continue
  if text_seen "${text}" "${OBSERVED_MLDSA}"; then
    ok "mldsa-errors: \"${text}\" is what OpenSSL printed"
  elif [ "${SYVER_MLDSA_DOCKER:-}" != 1 ] && grep -qF -- "${text}" "${b30}"; then
    log "not run: mldsa-errors \"${text}\" (older OpenSSL, needs SYVER_MLDSA_DOCKER=1)"
  else
    die "mldsa-errors: \"${text}\" is not in any output OpenSSL printed here"
  fi
done < <(table_texts "${b}")

# --- 12. the gpg examples, against the releases they name --------------------
# fetch_release VER DIR FILE...: downloads release files into DIR.
fetch_release() {
  local ver="$1" dir="$2" f
  shift 2
  for f in "$@"; do
    curl -fsSL -o "${dir}/${f}" "${RELEASES_URL}/${ver}/${f}" 2>>"${dir}/curl.err" || return 1
  done
}
# fetch_listed VER DIR: downloads the smallest kind of file the checksum file
# in DIR lists, so sha256sum has something to check.
fetch_listed() {
  local ver="$1" dir="$2" f
  for f in dsyver krameff-syver-key-rsa.asc syver-linux-amd64.spdx.json; do
    if awk -v f="${f}" '$2 == f { found = 1 } END { exit !found }' "${dir}/syver_${ver#v}_SHA256SUMS"; then
      fetch_release "${ver}" "${dir}" "${f}"
      return
    fi
  done
  return 1
}
# with_gnupghome COMMAND...: runs COMMAND with a new, empty GNUPGHOME.
with_gnupghome() {
  local g rc=0
  g="$(mktemp -d "${TMP}/g.XXXXXX")"
  (export GNUPGHOME="${g}" && "$@") || rc=$?
  GNUPGHOME="${g}" gpgconf --kill all >/dev/null 2>&1 || true
  return "${rc}"
}
# run_gpg_example NAME: runs a gpg example as written, in a directory holding
# its release's checksum file, signature and one listed file.
run_gpg_example() {
  local name="$1" b v sig d out
  b="$(block "${name}")"
  v="$(block_version "${b}")"
  [ -n "${v}" ] || die "e2e:${name} sets no SYVER_VER"
  sig="$(grep -oE 'SHA256SUMS(\.rsa)?\.sig' "${b}" | sed -n 1p)"
  [ -n "${sig}" ] || die "e2e:${name} verifies no .sig or .rsa.sig"
  d="${TMP}/${name}"
  mkdir -p "${d}"
  fetch_release "${v}" "${d}" "syver_${v#v}_SHA256SUMS" "syver_${v#v}_${sig}" && fetch_listed "${v}" "${d}" ||
    die "e2e:${name}: cannot download release ${v}'s files: $(cat "${d}/curl.err" 2>/dev/null)"
  out="$(with_gnupghome run_block "${b}" "${d}" 2>&1)" || die "e2e:${name} failed: ${out}"
  grep -q 'Good signature from "Krameff Solutions Limited' <<<"${out}" || die "e2e:${name}: no good signature: ${out}"
  grep -qE ': OK$' <<<"${out}" || die "e2e:${name}: no \": OK\" line: ${out}"
  ok "${name}, as written, for ${v}: good signature and : OK"
  LAST_DIR="${d}"
  LAST_VER="${v}"
}

if [ "${SYVER_DOC_RELEASES:-}" = 1 ]; then
  command -v gpg >/dev/null || die "SYVER_DOC_RELEASES=1 needs gpg"
  run_gpg_example sig-readme-rsa
  run_gpg_example sig-ed25519
  ed_ver="${LAST_VER}"
  run_gpg_example sig-rsa
  rsa_dir="${LAST_DIR}"
  rsa_ver="${LAST_VER}"
  sums="syver_${rsa_ver#v}_SHA256SUMS"

  # The ML-DSA example against its release, once that is published.
  b="$(block mldsa-verify)"
  M="${TMP}/mldsa-release"
  mkdir -p "${M}"
  if ! curl -fsSI -o /dev/null "${RELEASES_URL}/${ver}/syver_${ver#v}_SHA256SUMS" 2>/dev/null; then
    PENDING="${PENDING:+${PENDING}, }mldsa-verify names ${ver}, not yet published"
    log "pending: mldsa-verify names ${ver}, not yet published"
  else
    fetch_release "${ver}" "${M}" "syver_${ver#v}_SHA256SUMS" "syver_${ver#v}_SHA256SUMS.mldsa.sig" "${REPO_PEM}" &&
      fetch_listed "${ver}" "${M}" || die "mldsa-verify: cannot download release ${ver}'s files"
    cmp -s "${M}/${REPO_PEM}" "${REPO_PEM}" || die "release ${ver}'s ${REPO_PEM} differs from the repository's"
    out="$(run_block "${b}" "${M}")" || die "mldsa-verify against release ${ver} failed: ${out}"
    grep -qx 'Signature Verified Successfully' <<<"${out}" && grep -qE ': OK$' <<<"${out}" ||
      die "mldsa-verify against release ${ver} printed: ${out}"
    ok "mldsa-verify, as written, against release ${ver}"
  fi

  # The troubleshooting texts, as gpg, curl and sha256sum print them.
  E="${TMP}/errors"
  mkdir -p "${E}"
  cp "${rsa_dir}/${sums}" "${rsa_dir}/${sums}.rsa.sig" "${E}/"
  { cat "${E}/${sums}"; printf 'x'; } >"${E}/${sums}.tampered"
  gpg_err() {
    curl -fsSL https://raw.githubusercontent.com/krameff/syver/main/krameff-syver-key.asc | gpg --import 2>&1
    gpg --verify "${E}/${sums}.rsa.sig" "${E}/${sums}" 2>&1 || true
  }
  gpg_bad() {
    curl -fsSL https://raw.githubusercontent.com/krameff/syver/main/krameff-syver-key-rsa.asc | gpg --import 2>&1
    gpg --verify "${E}/${sums}.rsa.sig" "${E}/${sums}.tampered" 2>&1 || true
  }
  with_gnupghome gpg_err >>"${OBSERVED_SIG}"
  with_gnupghome gpg_bad >>"${OBSERVED_SIG}"
  (cd "${E}" && curl -fL -o x.mldsa.sig "${RELEASES_URL}/${ed_ver}/syver_${ed_ver#v}_SHA256SUMS.mldsa.sig" 2>&1 || true) >>"${OBSERVED_SIG}"
  cp "${rsa_dir}"/* "${E}/" 2>/dev/null || true
  listed="$(cd "${rsa_dir}" && for f in *; do awk -v f="${f}" '$2 == f { print f }' "${sums}"; done | grep -v SHA256SUMS | sed -n 1p)"
  [ -n "${listed}" ] || die "sig-errors: no listed file in ${rsa_dir}"
  printf 'changed\n' >"${E}/${listed}"
  (cd "${E}" && sha256sum --ignore-missing -c "${sums}" 2>&1 || true) >>"${OBSERVED_SIG}"
  rm -f "${E}/${listed}"
  (cd "${E}" && sha256sum --ignore-missing -c "${sums}" 2>&1 || true) >>"${OBSERVED_SIG}"
  b="$(block sig-errors)"
  while IFS= read -r text; do
    [ -n "${text}" ] || continue
    text_seen "${text}" "${OBSERVED_SIG}" || die "sig-errors: \"${text}\" is not in what gpg, curl or sha256sum printed"
    ok "sig-errors: \"${text}\" is what was printed"
  done < <(table_texts "${b}")
else
  notrun sig-rsa
  notrun sig-readme-rsa
  notrun sig-ed25519
  notrun sig-errors
fi

# --- every example, and only these -------------------------------------------
for p in README.md docs/*.md; do
  for n in $(doc_example_names "${p}" e2e:mldsa-) $(doc_example_names "${p}" e2e:sig-); do
    tr -s ' \n' '\n' <<<"${KNOWN}" | grep -qx -- "${n#e2e:}" || die "${p} marks ${n}, which this script does not run"
  done
done
for n in ${KNOWN}; do
  grep -qx -- "${n}" "${RAN}" || die "${n} is listed in KNOWN but never run"
done

msg="all ${CHECKS} checks passed"
[ -z "${NOTRUN}" ] || msg="${msg}; not run: ${NOTRUN}"
[ -z "${PENDING}" ] || msg="${msg}; pending: ${PENDING}"
log "${msg}"
