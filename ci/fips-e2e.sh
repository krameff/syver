#!/usr/bin/env bash
# Runs every `<!-- example: e2e:fips-* -->` example in README.md and docs/
# exactly as written, against an ordinary and a -fips binary built from this
# tree with ci/release-build.sh, and checks the documented outcome.
#
#   ci/fips-e2e.sh                   every example
#   ci/fips-e2e.sh --release vX.Y.Z  after the tag: fips-download and
#                                    fips-go-version-m against the published
#                                    release instead of local builds
#
# Linux only. Needs network (a release download, the Go module proxy, a
# container image) and fails without it; without Docker it skips
# fips-container and prints no ok line. The last line is
# "fips-e2e: ok (N examples)" only when every example ran and passed.
#
# A console example is a list of commands, each a line starting "$ ", with
# the lines after it, up to the next command, as its expected output (stdout
# and stderr together). The commands run in order in one bash, so a variable
# set by one is seen by the next. Each expected line must equal the actual
# one, except that:
#   * a line "..." matches any number of lines, none included;
#   * "syver version X" matches any version (local builds are not releases);
#   * a leading timestamp, 2026-12-14T22:48:09Z or 2026/12/14 22:48:09,
#     matches any timestamp, and "Total Duration: Xs" any duration.
# Trailing blank lines are ignored. Every command must exit 0 unless the
# example's entry below gives its exit statuses. A YAML spec example is
# validated, and its outcome checked against an oracle named below; where the
# docs show the spec's output, that is the first code block after the spec,
# and it is run as a console example with the spec saved under the name the
# docs give.
#
# fips-install runs `sudo install ... /usr/local/bin/syver` through two
# stand-ins: `sudo` runs its arguments as the same user, and `install` writes
# under the scratch directory instead of /usr/local/bin, which is then first
# on PATH. Nothing outside the scratch directory is changed.
#
# Scratch goes in a directory under $TMPDIR, removed on exit. The release
# binaries an example needs are kept in $SYVER_E2E_CACHE (default
# ~/.cache/syver-e2e), checked against the release's checksum file.
set -uo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "${ROOT}" || exit 1
# shellcheck source=ci/lib/doc-example.sh
. ci/lib/doc-example.sh
# shellcheck source=ci/lib/fips140.sh
. ci/lib/fips140.sh

RELEASE=""
case "${1:-}" in
  --release) RELEASE="${2:?--release needs a tag, e.g. v0.24.0}" ;;
  "") ;;
  *) echo "usage: $0 [--release vX.Y.Z]" >&2; exit 2 ;;
esac

log() { echo "fips-e2e: $*"; }
FAILED=""; SKIPPED=""; PASSED=0; RAN=" "
pass() { PASSED=$((PASSED + 1)); RAN="${RAN}$1 "; log "PASS $1"; }
fail() { FAILED="${FAILED} $1"; RAN="${RAN}$1 "; log "FAIL $1: $2"; }
skip() { SKIPPED="${SKIPPED} $1"; RAN="${RAN}$1 "; log "SKIP $1: $2"; }

WORK="$(mktemp -d "${TMPDIR:-/tmp}/fips-e2e.XXXXXX")" || exit 1
PULLED=""
cleanup() {
  [ -n "${PULLED}" ] && docker rmi "${PULLED}" >/dev/null 2>&1
  rm -rf "${WORK}"
}
trap cleanup EXIT
CACHE="${SYVER_E2E_CACHE:-${XDG_CACHE_HOME:-${HOME}/.cache}/syver-e2e}"

PAGES=(README.md docs/*.md)
# page_of NAME prints the page that marks e2e:NAME.
page_of() {
  local p
  for p in "${PAGES[@]}"; do
    if doc_example_names "${p}" "e2e:$1" | grep -qx "e2e:$1"; then echo "${p}"; return 0; fi
  done
  return 1
}

# --- the binaries -----------------------------------------------------------

# The documented release, from the download example: local builds are stamped
# with it and named as the release names them.
DL_PAGE="$(page_of fips-download)" || { echo "fips-e2e: no e2e:fips-download example" >&2; exit 1; }
DOC_VER="$(doc_example "${DL_PAGE}" e2e:fips-download | sed -n 's/^\$ SYVER_VER=\(v[0-9][^ ]*\).*/\1/p')"
[ -n "${DOC_VER}" ] || { echo "fips-e2e: e2e:fips-download sets no SYVER_VER" >&2; exit 1; }

BIN="${WORK}/bin"
PLAIN="${BIN}/syver-linux-amd64"
FIPS="${BIN}/syver-linux-amd64-fips"
SUMS="syver_${DOC_VER#v}_SHA256SUMS"
if [ -z "${RELEASE}" ]; then
  for spec in linux-amd64 linux-amd64-fips; do
    if ! ./ci/release-build.sh -p "${spec}" -v "${DOC_VER#v}" -o "${BIN}" >"${WORK}/build-${spec}.log" 2>&1; then
      cat "${WORK}/build-${spec}.log"
      log "FAIL: ci/release-build.sh -p ${spec}"; exit 1
    fi
  done
  (cd "${BIN}" && sha256sum syver-linux-amd64 syver-linux-amd64-fips >"${SUMS}") || exit 1
  # A directory per binary holding it as `syver`, to put first on PATH.
  mkdir -p "${WORK}/path-plain" "${WORK}/path-fips"
  ln -s "${PLAIN}" "${WORK}/path-plain/syver"
  ln -s "${FIPS}" "${WORK}/path-fips/syver"
fi

# --- running and comparing --------------------------------------------------

# match EXPECTED ACTUAL: the rules in the header.
match() {
  awk -v ef="$1" -v af="$2" '
    function norm(s) {
      sub(/^[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][0-9]Z /, "<TS> ", s)
      sub(/^[0-9][0-9][0-9][0-9]\/[0-9][0-9]\/[0-9][0-9] [0-9][0-9]:[0-9][0-9]:[0-9][0-9] /, "<TS> ", s)
      sub(/^Total Duration: [0-9.]+s$/, "Total Duration: <D>", s)
      if (s ~ /^syver version [^ ]+$/) s = "syver version <V>"
      return s
    }
    function m(i, j,   k) {
      if (i > ne) return j > na
      if (E[i] == "...") {
        for (k = j; k <= na + 1; k++) if (m(i + 1, k)) return 1
        return 0
      }
      if (j > na || norm(E[i]) != norm(A[j])) return 0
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

# run_console NAME BLOCKFILE DIR PATHDIR RCS [HOOKFILE]: runs a console
# example in DIR with PATHDIR first on PATH, and compares each command's
# output and exit status. RCS lists the expected exit statuses in order
# (missing ones are 0). HOOKFILE, if given, defines `hook N`, run before
# command N in the same shell; it sets up what the docs describe in prose.
run_console() {
  local name="$1" block="$2" dir="$3" pathdir="$4" rcs="$5" hook="${6:-}"
  local out="${WORK}/out-${name}" script n=0 line i bad=""
  local -a want_rc=()
  read -r -a want_rc <<<"${rcs}"
  rm -rf "${out}"; mkdir -p "${out}"
  script="${out}/run.sh"
  {
    echo 'cd "$1" || exit 99'
    echo 'hook() { :; }'
    [ -n "${hook}" ] && echo ". '${hook}'"
  } >"${script}"
  while IFS= read -r line || [ -n "${line}" ]; do
    if [[ "${line}" == '$ '* ]]; then
      n=$((n + 1))
      : >"${out}/want.${n}"
      printf 'hook %d\n{ %s\n} >"%s/got.%d" 2>&1; echo $? >"%s/rc.%d"\n' \
        "${n}" "${line#\$ }" "${out}" "${n}" "${out}" "${n}" >>"${script}"
    elif [ "${n}" -eq 0 ]; then
      fail "${name}" "output before the first command: ${line}"; return
    else
      printf '%s\n' "${line}" >>"${out}/want.${n}"
    fi
  done <"${block}"
  [ "${n}" -gt 0 ] || { fail "${name}" "no commands"; return; }
  env -u GODEBUG -u GOFIPS140 -u SYVER_USE_ALPHA -u GOSS_USE_ALPHA \
    PATH="${pathdir:+${pathdir}:}${PATH}" bash "${script}" "${dir}" >"${out}/script.log" 2>&1
  for ((i = 1; i <= n; i++)); do
    local got_rc want="${want_rc[$((i - 1))]:-0}"
    got_rc="$(cat "${out}/rc.${i}" 2>/dev/null || echo none)"
    if [ "${got_rc}" != "${want}" ]; then
      bad="${bad}; command ${i} exited ${got_rc}, want ${want}"
    fi
    if ! match "${out}/want.${i}" "${out}/got.${i}"; then
      bad="${bad}; command ${i} output differs"
      echo "--- ${name} command ${i}: want (docs) / got"
      diff "${out}/want.${i}" "${out}/got.${i}" | sed 's/^/    /'
    fi
  done
  if [ -n "${bad}" ]; then fail "${name}" "${bad#; }"; else pass "${name}"; fi
}

# block NAME [next]: writes the example (or, with "next", the block after it)
# to a file and prints its path.
block() {
  local name="$1" page f
  page="$(page_of "${name}")" || { echo "no page marks e2e:${name}" >&2; return 1; }
  f="${WORK}/block-${name}${2:+-$2}"
  if [ "${2:-}" = next ]; then
    doc_example_next "${page}" "e2e:${name}" >"${f}" || return 1
  else
    doc_example "${page}" "e2e:${name}" >"${f}" || return 1
  fi
  echo "${f}"
}

# newdir NAME makes an empty working directory for one example.
newdir() { local d="${WORK}/dir-$1"; rm -rf "${d}"; mkdir -p "${d}"; echo "${d}"; }

# validate_rc PATHDIR DIR SPEC [ENV...]: the exit status of `syver -g SPEC
# validate` in DIR with PATHDIR's syver.
validate_rc() {
  local pathdir="$1" dir="$2" spec="$3"; shift 3
  (cd "${dir}" && env -u GODEBUG -u GOFIPS140 PATH="${pathdir}:${PATH}" "$@" syver -g "${spec}" validate >"${spec}.log" 2>&1)
  echo $?
}

# release_bin VER: the published linux-amd64 binary of release VER (x.y.z),
# downloaded once into the cache and checked against the release's checksum
# file; prints its path.
release_bin() {
  local ver="$1" f="${CACHE}/syver-$1-linux-amd64" rel="https://github.com/krameff/syver/releases/download/v$1"
  if [ ! -x "${f}" ]; then
    mkdir -p "${CACHE}" || return 1
    curl -sSfL -o "${f}.part" "${rel}/syver-linux-amd64" || return 1
    curl -sSfL -o "${CACHE}/syver_${ver}_SHA256SUMS" "${rel}/syver_${ver}_SHA256SUMS" || return 1
    awk -v f="${f}.part" '$2=="syver-linux-amd64"{print $1"  "f}' "${CACHE}/syver_${ver}_SHA256SUMS" | sha256sum -c >/dev/null || return 1
    chmod +x "${f}.part" && mv "${f}.part" "${f}" || return 1
  fi
  echo "${f}"
}

# A stand-in for curl that serves the release URLs from the local builds, so
# fips-download runs before the release exists. Only what the example uses:
# -o FILE or -O, and a URL.
make_curl_shim() {
  mkdir -p "${WORK}/shim"
  cat >"${WORK}/shim/curl" <<SHIM
#!/usr/bin/env bash
out=""; url=""; o=""
while [ \$# -gt 0 ]; do
  case "\$1" in
    -o) out="\$2"; shift ;;
    http*://*) url="\$1" ;;
    -*O*) o=1 ;;
  esac
  shift
done
[ -n "\${out}" ] || out="\${url##*/}"
src="${BIN}/\${url##*/}"
if [ ! -f "\${src}" ]; then echo "curl: (22) The requested URL returned error: 404" >&2; exit 22; fi
cp "\${src}" "\${out}"
SHIM
  chmod +x "${WORK}/shim/curl"
}

# --- the examples -----------------------------------------------------------

# download, then go version -m on what was downloaded.
ex_download() {
  local d b pathdir=""
  d="$(newdir download)"
  if [ -z "${RELEASE}" ]; then make_curl_shim; pathdir="${WORK}/shim"; fi
  b="$(block fips-download)" || { fail fips-download "cannot read the example"; return; }
  if [ -n "${RELEASE}" ]; then
    sed -i "s/^\$ SYVER_VER=v[^ ]*/\$ SYVER_VER=${RELEASE}/" "${b}"
  fi
  run_console fips-download "${b}" "${d}" "${pathdir}" ""
  b="$(block fips-go-version-m)" || { fail fips-go-version-m "cannot read the example"; return; }
  run_console fips-go-version-m "${b}" "${d}" "" ""
  make_install_shim
  b="$(block fips-install)" || { fail fips-install "cannot read the example"; return; }
  run_console fips-install "${b}" "${d}" "${WORK}/ishim:${WORK}/root/usr/local/bin" ""
}

# Stand-ins for `sudo` and `install`, for fips-install (see the header).
make_install_shim() {
  mkdir -p "${WORK}/ishim" "${WORK}/root/usr/local/bin"
  printf '#!/usr/bin/env bash\nexec "$@"\n' >"${WORK}/ishim/sudo"
  cat >"${WORK}/ishim/install" <<SHIM
#!/usr/bin/env bash
args=()
for a in "\$@"; do
  case "\${a}" in /usr/local/bin/*) a="${WORK}/root\${a}" ;; esac
  args+=("\${a}")
done
exec "$(command -v install)" "\${args[@]}"
SHIM
  chmod +x "${WORK}/ishim/sudo" "${WORK}/ishim/install"
}

ex_plain_console() { # NAME RCS: in an empty directory, the ordinary binary as syver
  local d b
  d="$(newdir "$1")"
  b="$(block "$1")" || { fail "$1" "cannot read the example"; return; }
  run_console "$1" "${b}" "${d}" "${WORK}/path-plain" "${2:-}"
}

ex_fips_console() { # NAME: the -fips binary in the directory under its release name
  local d b
  d="$(newdir "$1")"
  cp "${FIPS}" "${d}/"
  b="$(block "$1")" || { fail "$1" "cannot read the example"; return; }
  run_console "$1" "${b}" "${d}" "${WORK}/path-plain" ""
}

# cell TEXT: a table cell without its backticks and surrounding spaces.
cell() { printf '%s' "$1" | tr -d '`' | sed 's/^ *//; s/ *$//'; }

# Every row of the table, against the real binaries: line 3 exactly, and Go's
# self-test lines on stderr only for fips140=debug.
ex_state_table() {
  local b row bin dbg want got err bad="" n=0
  b="$(block fips-state-table)" || { fail fips-state-table "cannot read the example"; return; }
  while IFS='|' read -r _ c_bin c_dbg c_line _; do
    c_bin="$(cell "${c_bin}")"; c_dbg="$(cell "${c_dbg}")"; c_line="$(cell "${c_line}")"
    case "${c_bin}" in
      ordinary) bin="${PLAIN}" ;;
      -fips) bin="${FIPS}" ;;
      *) continue ;; # the header and separator rows
    esac
    case "${c_dbg}" in
      unset) dbg="" ;;
      fips140=*) dbg="${c_dbg}" ;;
      *) bad="${bad}; row ${c_bin}/${c_dbg}: cannot read GODEBUG"; continue ;;
    esac
    n=$((n + 1))
    got="$(env -u GODEBUG ${dbg:+GODEBUG=${dbg}} "${bin}" --version 2>"${WORK}/state-stderr" | sed -n 3p)"
    err="$(cat "${WORK}/state-stderr")"
    if [ "${got}" != "${c_line}" ]; then
      bad="${bad}; ${c_bin} GODEBUG=${c_dbg}: line 3 is '${got}', the table says '${c_line}'"
    fi
    if [ "${c_dbg}" = fips140=debug ]; then
      grep -q '^FIPS 140-3 self-test passed: ' <<<"${err}" || bad="${bad}; ${c_bin} ${c_dbg}: no self-test lines on stderr"
    elif [ -n "${err}" ]; then
      bad="${bad}; ${c_bin} GODEBUG=${c_dbg}: unexpected stderr: ${err}"
    fi
  done <"${b}"
  [ "${n}" -gt 0 ] || bad="${bad}; no rows"
  if [ -n "${bad}" ]; then fail fips-state-table "${bad#; }"; else pass fips-state-table; fi
}

# The fleet check passes for the -fips binary, and fails for the ordinary one
# and for the -fips one with fips140=off, fips140= or fips140=only, as the
# page says.
ex_command_check() {
  local d b r1 r2 r3 r4 r5
  d="$(newdir command-check)"
  b="$(block fips-command-check)" || { fail fips-command-check "cannot read the example"; return; }
  cp "${b}" "${d}/syver.yaml"
  r1="$(validate_rc "${WORK}/path-fips" "${d}" syver.yaml)"
  r2="$(validate_rc "${WORK}/path-plain" "${d}" syver.yaml)"
  r3="$(validate_rc "${WORK}/path-fips" "${d}" syver.yaml GODEBUG=fips140=off)"
  r4="$(validate_rc "${WORK}/path-fips" "${d}" syver.yaml GODEBUG=fips140=)"
  r5="$(validate_rc "${WORK}/path-fips" "${d}" syver.yaml GODEBUG=fips140=only)"
  if [ "${r1}" = 0 ] && [ "${r2}" = 1 ] && [ "${r3}" = 1 ] && [ "${r4}" = 1 ] && [ "${r5}" = 1 ]; then
    pass fips-command-check
  else
    fail fips-command-check "-fips exited ${r1} (want 0), ordinary ${r2} (want 1), -fips with fips140=off ${r3}, fips140= ${r4}, fips140=only ${r5} (want 1 each)"
  fi
}

# The host check passes exactly when the kernel says FIPS mode is on.
ex_host_check() {
  local name="$1" d b r want=1
  d="$(newdir "${name}")"
  b="$(block "${name}")" || { fail "${name}" "cannot read the example"; return; }
  cp "${b}" "${d}/syver.yaml"
  [ "$(cat /proc/sys/crypto/fips_enabled 2>/dev/null)" = 1 ] && want=0
  r="$(validate_rc "${WORK}/path-plain" "${d}" syver.yaml)"
  if [ "${r}" = "${want}" ]; then
    pass "${name}"
  else
    fail "${name}" "validate exited ${r}; /proc/sys/crypto/fips_enabled is '$(cat /proc/sys/crypto/fips_enabled 2>/dev/null)', so want ${want}"
  fi
}

# A spec example and the output the docs show for it.
ex_spec_run() { # NAME SPECFILE RCS
  local d spec out
  d="$(newdir "$1")"
  spec="$(block "$1")" || { fail "$1" "cannot read the spec"; return; }
  out="$(block "$1" next)" || { fail "$1" "cannot read the output after the spec"; return; }
  cp "${spec}" "${d}/$2"
  run_console "$1" "${out}" "${d}" "${WORK}/path-plain" "$3"
}

# A copy of this tree's files (tracked and new, not ignored), for the
# self-build examples.
src_copy() {
  if [ ! -d "${WORK}/src" ]; then
    mkdir -p "${WORK}/src"
    git ls-files -z -co --exclude-standard | tar --null -T - -cf - | tar -xf - -C "${WORK}/src" || return 1
  fi
  echo "${WORK}/src"
}

ex_self_build() { # NAME RCS
  local d b
  d="$(src_copy)" || { fail "$1" "cannot copy the tree"; return; }
  b="$(block "$1")" || { fail "$1" "cannot read the example"; return; }
  run_console "$1" "${b}" "${d}" "" "${2:-}"
}

# The goreleaser build in installation.md, in a clone of this tree with its
# working files over it: it succeeds without SYVER_GOFIPS140 and writes the
# ordinary binary where the page says.
ex_goreleaser_build() {
  local d b
  if ! command -v goreleaser >/dev/null 2>&1; then
    skip fips-goreleaser-build "no goreleaser on PATH"; return
  fi
  d="${WORK}/goreleaser-clone"
  git clone -q --no-hardlinks "${ROOT}" "${d}" || { fail fips-goreleaser-build "git clone failed"; return; }
  git ls-files -z -co --exclude-standard | tar --null -T - -cf - | tar -xf - -C "${d}" || { fail fips-goreleaser-build "cannot copy the tree"; return; }
  b="$(block fips-goreleaser-build)" || { fail fips-goreleaser-build "cannot read the example"; return; }
  if (cd "${d}" && env -u SYVER_GOFIPS140 bash "${b}") >"${WORK}/goreleaser-build.log" 2>&1 &&
    compgen -G "${d}/dist/binaries_$(go env GOOS)_$(go env GOARCH)*/syver" >/dev/null; then
    pass fips-goreleaser-build
  else
    tail -5 "${WORK}/goreleaser-build.log"
    fail fips-goreleaser-build "the build failed or wrote no dist/binaries_<os>_<arch>*/syver"
  fi
}

ex_older_checkout() {
  local d b
  d="$(newdir older-checkout)"
  if ! git archive v0.23.0 | tar -x -C "${d}"; then
    fail fips-older-checkout "git archive v0.23.0 failed (is the tag fetched?)"; return
  fi
  b="$(block fips-older-checkout)" || { fail fips-older-checkout "cannot read the example"; return; }
  run_console fips-older-checkout "${b}" "${d}" "" ""
}

ex_older_release() {
  local d b old spec
  d="$(newdir older-release)"
  old="$(release_bin 0.21.0)" || { fail fips-older-release "cannot download and check the 0.21.0 release binary"; return; }
  cp "${old}" "${d}/syver-linux-amd64"
  spec="$(block fips-only-md5)" && cp "${spec}" "${d}/syver.yaml" || { fail fips-older-release "no md5 spec"; return; }
  spec="$(block fips-only-template)" && cp "${spec}" "${d}/checksums.yaml" || { fail fips-older-release "no template spec"; return; }
  : >"${d}/empty.txt"
  mkdir -p "${d}/gobin"
  b="$(block fips-older-release)" || { fail fips-older-release "cannot read the example"; return; }
  export GOBIN="${d}/gobin"
  run_console fips-older-release "${b}" "${d}" "${d}/gobin" "0 1 0 0 0"
  unset GOBIN
}

ex_sha256sum_errors() {
  local d b
  d="$(newdir sha256sum-errors)"
  b="$(block fips-sha256sum-errors)" || { fail fips-sha256sum-errors "cannot read the example"; return; }
  # The example names the checksum file of the documented release.
  cp "${BIN}/${SUMS}" "${d}/$(sed -n '1s/.* -c \([^ ]*\).*/\1/p' "${b}")"
  cat >"${WORK}/hook-sha256sum" <<HOOK
hook() {
  case "\$1" in
    1) rm -f syver-linux-amd64 syver-linux-amd64-fips; cp "${FIPS}" syver ;;
    2) rm -f syver; head -c 1000000 "${FIPS}" >syver-linux-amd64-fips ;;
  esac
}
HOOK
  run_console fips-sha256sum-errors "${b}" "${d}" "" "1 1" "${WORK}/hook-sha256sum"
}

ex_container() {
  local d b img="ghcr.io/krameff/syver:latest" cu
  if ! command -v docker >/dev/null 2>&1 || ! docker info >/dev/null 2>&1; then
    skip fips-container "no usable docker"; return
  fi
  if ! docker image inspect "${img}" >/dev/null 2>&1; then
    cu=$(df --output=pcent /var/lib/containerd 2>/dev/null | tail -1 | tr -dc 0-9)
    if [ "${cu:-0}" -ge 85 ]; then
      fail fips-container "/var/lib/containerd at ${cu}%: not pulling ${img}"; return
    fi
    docker pull -q "${img}" >/dev/null || { fail fips-container "docker pull ${img} failed"; return; }
    PULLED="${img}"
  fi
  d="$(newdir container)"
  b="$(block fips-container)" || { fail fips-container "cannot read the example"; return; }
  run_console fips-container "${b}" "${d}" "" ""
}

# --- run --------------------------------------------------------------------

# Every example name this script runs. A docs example it does not know fails,
# and so does a name listed here that the run below never reaches.
# internal/doctest's TestDocExamplesAreOwned reads this list.
KNOWN="fips-download fips-go-version-m fips-install fips-version-plain fips-readme-version
fips-mode-on fips-godebug-invalid fips-version-fips fips-debug fips-state-table
fips-command-check fips-host-check fips-readme-host-check fips-only-md5
fips-only-template fips-self-build fips-self-build-errors fips-older-checkout
fips-older-release fips-sha256sum-errors fips-container fips-goreleaser-build"

ex_download
if [ -z "${RELEASE}" ]; then
  for p in "${PAGES[@]}"; do
    for n in $(doc_example_names "${p}" e2e:fips-); do
      tr -s ' \n' '\n' <<<"${KNOWN}" | grep -qx -- "${n#e2e:}" || fail "${n#e2e:}" "${p} marks an example this script does not run"
    done
  done
  ex_plain_console fips-version-plain
  ex_plain_console fips-readme-version
  ex_plain_console fips-mode-on
  ex_plain_console fips-godebug-invalid 2
  ex_fips_console fips-version-fips
  ex_fips_console fips-debug
  ex_state_table
  ex_command_check
  ex_host_check fips-host-check
  ex_host_check fips-readme-host-check
  ex_spec_run fips-only-md5 syver.yaml "0 1"
  ex_spec_run fips-only-template checksums.yaml "0 78"
  ex_self_build fips-self-build
  ex_self_build fips-self-build-errors "0 0 2 1"
  ex_older_checkout
  ex_older_release
  ex_sha256sum_errors
  ex_container
  ex_goreleaser_build
  for n in ${KNOWN}; do
    [[ "${RAN}" == *" ${n} "* ]] || fail "${n}" "listed in KNOWN but never run"
  done
fi

if [ -n "${FAILED}" ]; then
  log "FAIL:${FAILED}${SKIPPED:+ (skipped:${SKIPPED})}"; exit 1
elif [ -n "${SKIPPED}" ]; then
  log "SKIP:${SKIPPED} (${PASSED} passed; no ok line)"; exit 0
fi
log "ok (${PASSED} examples)"
