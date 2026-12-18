#!/usr/bin/env bash
# Runs every `<!-- example: e2e:NAME -->` example of the host identity docs
# exactly as written, against a binary built from this tree, and checks the
# outcome the docs describe.
#
#   ci/host-identity-e2e.sh
#
# Linux only. Needs Docker (containers for the machine-id, image, docker and
# dsyver cases), jq, curl, openssl and python3, and network for one package
# install (dbus in alpine) and the 0.23.0 release download. Without Docker it
# prints a SKIP line and exits 0: a SKIP is not a pass. The last line is
# "host-identity-e2e: ok (N examples)" only when every example ran and passed.
#
# How an example is read: the lines of its block that start with "$ " are the
# commands, run in order in one bash (so a variable one sets is seen by the
# next), and every other line is illustrative output that is not compared,
# except for the examples that say so below. A block with no "$ " line is run
# as a script (dockerfile-empty-machine-id is Dockerfile instructions). The
# commands run in a scratch directory holding syver.yaml, a spec with one
# passing check, with the tree's binary first on PATH as `syver`.
#
# What each example must show is checked by an oracle per name (see ex_*
# below); the docs page states the same outcome in prose. The examples that
# start containers use the images named in the oracle, and an image reference
# ghcr.io/krameff/syver[:tag] in a block is replaced by a throwaway image
# holding this tree's binary, since the published image predates the feature.
# Every container and image this script starts or builds is removed on exit.
# A process an example leaves running is stopped, and fails that example.
set -uo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "${ROOT}" || exit 1
# shellcheck source=ci/lib/doc-example.sh
. ci/lib/doc-example.sh

log() { echo "host-identity-e2e: $*"; }
FAILED=""; PASSED=0; RAN=" "
pass() {
  if [[ " ${LEFTOVER} " == *" $1 "* ]]; then
    fail "$1" "a process it started was still running after its commands ended; the script stopped it"
    return
  fi
  PASSED=$((PASSED + 1)); RAN="${RAN}$1 "; log "PASS $1"
}
fail() { FAILED="${FAILED} $1"; RAN="${RAN}$1 "; log "FAIL $1: $2"; }

if ! command -v docker >/dev/null 2>&1 || ! docker info >/dev/null 2>&1; then
  log "SKIP: no usable docker"
  exit 0
fi
for tool in jq curl openssl python3; do
  command -v "${tool}" >/dev/null 2>&1 || { log "FAIL: ${tool} is not installed"; exit 1; }
done

WORK="$(mktemp -d "${TMPDIR:-/tmp}/host-identity-e2e.XXXXXX")" || exit 1
TAG="host-identity-e2e-$$"
CONTAINERS=()

# Processes an example leaves running (a `syver serve ... &` with no kill) are
# found by an environment variable, not by name: every example runs with
# MARK in its environment, every process it starts inherits it, and
# /proc/PID/environ keeps it whatever the process is called, wherever it has
# chdir'd and whether or not bash still parents it. A command-line pattern
# misses a server started through PATH (it shows as plain `syver serve`), and
# would match other users' syver processes. MARK carries a random value made
# here, so no process this script did not start can carry it, and
# /proc/PID/environ is readable only for our own processes. Nothing else on
# the host is touched.
MARK="SYVER_HOST_IDENTITY_E2E=${TAG}-$(od -An -N8 -tx8 /dev/urandom | tr -d ' ')"
LEFTOVER=""

# marked_pids prints the PID of every live process carrying MARK.
marked_pids() {
  local p
  for p in /proc/[0-9]*; do
    # Braces, so 2>/dev/null also covers the < redirect bash applies first
    # (other users' environ files are unreadable).
    { tr '\0' '\n' <"${p}/environ"; } 2>/dev/null | grep -qxF "${MARK}" && echo "${p#/proc/}"
  done
}

# stop_marked NAME stops every process carrying MARK: TERM, then KILL after
# five seconds. If there was one, it logs each and adds NAME to LEFTOVER, so
# pass NAME becomes a failure: an example that starts a server must stop it.
stop_marked() {
  local name="$1" pids pid i
  pids="$(marked_pids)"
  [ -n "${pids}" ] || return 0
  for pid in ${pids}; do
    log "${name}: still running after the example: pid ${pid}: $({ tr '\0' ' ' <"/proc/${pid}/cmdline"; } 2>/dev/null)"
  done
  # shellcheck disable=SC2086 # one PID per word
  kill -TERM ${pids} 2>/dev/null
  for ((i = 0; i < 50; i++)); do
    [ -n "$(marked_pids)" ] || break
    sleep 0.1
  done
  pids="$(marked_pids)"
  # shellcheck disable=SC2086
  [ -z "${pids}" ] || kill -KILL ${pids} 2>/dev/null
  LEFTOVER="${LEFTOVER} ${name}"
  return 1
}

cleanup() {
  local c
  # An interrupted run may have left an example's process running.
  stop_marked cleanup
  for c in "${CONTAINERS[@]}"; do docker rm -f "${c}" >/dev/null 2>&1; done
  docker image rm -f "syver-${TAG}:local" "machineid-${TAG}:local" >/dev/null 2>&1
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

make -s release/syver-linux-amd64 >"${WORK}/build.log" 2>&1 || { cat "${WORK}/build.log"; log "FAIL: make release/syver-linux-amd64"; exit 1; }
mkdir -p "${WORK}/bin" "${WORK}/old"
cp release/syver-linux-amd64 "${WORK}/bin/syver"
BIN="${WORK}/bin/syver"

# The 0.23.0 release, for older-release: downloaded once into the cache and
# checked against the sha256 of syver-linux-amd64 in the release's signed
# syver_0.23.0_SHA256SUMS.
OLD_SHA256=edbb91530819832f599de09d581d72ba784d189f643cdc36768d741faa44a931
OLD_URL=https://github.com/krameff/syver/releases/download/v0.23.0/syver-linux-amd64
OLD="${CACHE}/syver-0.23.0-linux-amd64"
fetch_old() {
  if [ ! -x "${OLD}" ]; then
    mkdir -p "${CACHE}" || return 1
    curl -sSfL -o "${OLD}.part" "${OLD_URL}" || return 1
    echo "${OLD_SHA256}  ${OLD}.part" | sha256sum -c --quiet || { rm -f "${OLD}.part"; return 1; }
    chmod +x "${OLD}.part" && mv "${OLD}.part" "${OLD}" || return 1
  fi
  echo "${OLD_SHA256}  ${OLD}" | sha256sum -c --quiet || return 1
  cp "${OLD}" "${WORK}/old/syver"
}

# A throwaway image with this tree's binary where the release image has it.
build_image() {
  [ -n "${IMAGE_BUILT:-}" ] && return 0
  mkdir -p "${WORK}/image"
  cp "${BIN}" "${WORK}/image/syver"
  printf 'FROM alpine:3\nCOPY syver /usr/bin/syver\n' >"${WORK}/image/Dockerfile"
  docker build -q -t "syver-${TAG}:local" "${WORK}/image" >/dev/null || return 1
  IMAGE_BUILT=1
}

SPEC_BODY='matching:
  one-check:
    content: a
    matches: a
'

# newdir NAME makes a working directory for one example, holding syver.yaml.
newdir() {
  local d="${WORK}/dir-$1"
  rm -rf "${d}"; mkdir -p "${d}"
  printf '%s' "${SPEC_BODY}" >"${d}/syver.yaml"
  echo "${d}"
}

# block NAME writes the example to a file and prints its path.
block() {
  local page f="${WORK}/block-$1"
  page="$(page_of "$1")" || { echo "no page marks e2e:$1" >&2; return 1; }
  doc_example "${page}" "e2e:$1" >"${f}" || return 1
  echo "${f}"
}

# commands FILE prints the example's commands: its "$ " lines without the
# prompt, each with the lines after it that it needs to be complete (a quoted
# argument spanning lines, a trailing backslash); or the whole block if it has
# no "$ " line.
commands() {
  if ! grep -q '^\$ ' "$1"; then cat "$1"; return; fi
  local cur="" line
  while IFS= read -r line || [ -n "${line}" ]; do
    if [ -z "${cur}" ]; then
      [[ "${line}" == '$ '* ]] || continue
      cur="${line#\$ }"
    else
      cur="${cur}"$'\n'"${line}"
    fi
    if [[ "${cur}" != *\\ ]] && bash -n <<<"${cur}" 2>/dev/null; then
      printf '%s\n' "${cur}"; cur=""
    fi
  done <"$1"
  [ -z "${cur}" ] || printf '%s\n' "${cur}"
}

# run_block NAME DIR [PATHDIR]: runs the example's commands in DIR with PATHDIR
# (default: the tree's binary) first on PATH, the ghcr.io/krameff/syver image
# replaced. Output goes to ${WORK}/out-NAME, the exit status to RC.
run_block() {
  local name="$1" dir="$2" pathdir="${3:-${WORK}/bin}" b script
  if ! b="$(block "${name}" 2>"${WORK}/err-${name}")"; then
    : >"${WORK}/out-${name}"; RC=99; return
  fi
  script="${WORK}/script-${name}.sh"
  {
    echo 'cd "$1" || exit 99'
    commands "${b}" | sed -E "s#ghcr\\.io/krameff/syver(:[A-Za-z0-9._-]+)?([[:space:]]|\$)#syver-${TAG}:local\\2#g"
  } >"${script}"
  env -u SYVER_HOST_ID -u SYVER_LABELS -u SYVER_FMT -u SYVER_FMT_OPTIONS \
    PATH="${pathdir}:${ROOT}/extras/dsyver:${PATH}" SYVER_PATH="${BIN}" GOSS_PATH="${BIN}" "${MARK}" \
    bash "${script}" "${dir}" >"${WORK}/out-${name}" 2>"${WORK}/err-${name}"
  RC=$?
  stop_marked "${name}"
}

# host_json DIR [SYVER]: the json document `syver validate -f json` prints in
# DIR, from this host.
host_json() {
  (cd "$1" && "${2:-${BIN}}" validate -f json 2>/dev/null)
}

# json_docs FILE: every JSON object in FILE that starts a line, one per line,
# compact: the commands may print several, pretty or not, between other lines
# (a wrapper's progress, a log line).
json_docs() {
  python3 -I -c '
import json, sys
text = open(sys.argv[1], encoding="utf-8", errors="replace").read()
dec = json.JSONDecoder()
i = 0
while True:
    j = text.find("{", i)
    if j < 0:
        break
    if j > 0 and text[j - 1] != "\n":
        i = j + 1
        continue
    try:
        obj, end = dec.raw_decode(text, j)
    except ValueError:
        i = j + 1
        continue
    if isinstance(obj, dict):
        print(json.dumps(obj, separators=(",", ":")))
    i = end
' "$1"
}

# --- the examples -----------------------------------------------------------

# python-recipe, systemd-id128: the commands print one line, the id; it must
# equal host.id from `syver validate -f json` on this host, whose id-source
# must be machine-id.
ex_reproduce() {
  local name="$1" d want src got
  d="$(newdir "${name}")"
  src="$(host_json "${d}" | jq -r '.host["id-source"]')"
  want="$(host_json "${d}" | jq -r '.host.id')"
  [ "${src}" = machine-id ] || { fail "${name}" "this host's id-source is ${src}, not machine-id"; return; }
  run_block "${name}" "${d}"
  got="$(grep -v '^[[:space:]]*$' "${WORK}/out-${name}" | tail -1)"
  if [ "${RC}" -ne 0 ]; then fail "${name}" "exit ${RC}: $(head -3 "${WORK}/err-${name}")"
  elif [ "${got}" != "${want}" ]; then fail "${name}" "printed a ${#got}-character value that is not host.id"
  else pass "${name}"; fi
}

# in_container IMAGE SCRIPT: runs SCRIPT (bash, or sh where there is no bash)
# as root in a new container of IMAGE with the tree's binary at
# /usr/local/bin/syver and syver.yaml in /w.
in_container() {
  local img="$1" script="$2" name="c-${TAG}-${#CONTAINERS[@]}"
  CONTAINERS+=("${name}")
  printf '%s' "${SPEC_BODY}" >"${WORK}/c-spec.yaml"
  docker run --name "${name}" --security-opt label=disable \
    -v "${BIN}:/usr/local/bin/syver:ro" -v "${WORK}/c-spec.yaml:/w/syver.yaml:ro" -w /w \
    "${img}" sh -c "${script}"
  local rc=$?
  docker rm -f "${name}" >/dev/null 2>&1
  return "${rc}"
}

# regen-machine-id: in syver_rockylinux9 with a known machine-id, the id is
# derived from it (id-source machine-id); after the commands, still
# machine-id, and a different id.
ex_regen() {
  local name=regen-machine-id b cmds out before after
  b="$(block "${name}")" || { fail "${name}" "cannot read the example"; return; }
  cmds="$(commands "${b}")"
  out="$(in_container ghcr.io/krameff/syver_rockylinux9:latest "
echo 0123456789abcdef0123456789abcdef > /etc/machine-id
syver validate -f json | tr -d '\n'; echo
${cmds}
syver validate -f json | tr -d '\n'; echo" 2>"${WORK}/err-${name}")"
  before="$(sed -n 1p <<<"${out}" | jq -r '.host["id-source"] + " " + .host.id' 2>/dev/null)"
  after="$(tail -1 <<<"${out}" | jq -r '.host["id-source"] + " " + .host.id' 2>/dev/null)"
  if [[ "${before}" != "machine-id "* || "${after}" != "machine-id "* ]]; then
    fail "${name}" "id-source before/after: ${before%% *}/${after%% *}: $(tail -3 "${WORK}/err-${name}")"
  elif [ "${before}" = "${after}" ]; then fail "${name}" "the id did not change"
  else pass "${name}"; fi
}

# dockerfile-empty-machine-id: syver_jammy bakes a machine-id, so two
# containers share an id; the block's instructions, added to an image built
# FROM it, make the id the container's own host name instead.
ex_dockerfile() {
  local name=dockerfile-empty-machine-id b src1 id1 id2 src3
  b="$(block "${name}")" || { fail "${name}" "cannot read the example"; return; }
  src1="$(in_container ghcr.io/krameff/syver_jammy:latest 'syver validate -f json' 2>/dev/null | jq -r '.host["id-source"]')"
  id1="$(in_container ghcr.io/krameff/syver_jammy:latest 'syver validate -f json' 2>/dev/null | jq -r '.host.id')"
  id2="$(in_container ghcr.io/krameff/syver_jammy:latest 'syver validate -f json' 2>/dev/null | jq -r '.host.id')"
  if [ "${src1}" != machine-id ] || [ "${id1}" != "${id2}" ]; then
    fail "${name}" "syver_jammy no longer bakes a machine-id (id-source ${src1}); the example has nothing to fix"; return
  fi
  mkdir -p "${WORK}/mid-image"
  { echo "FROM ghcr.io/krameff/syver_jammy:latest"; grep -v '^FROM ' "${b}"; } >"${WORK}/mid-image/Dockerfile"
  if ! docker build -q -t "machineid-${TAG}:local" "${WORK}/mid-image" >/dev/null 2>"${WORK}/err-${name}"; then
    fail "${name}" "docker build: $(tail -3 "${WORK}/err-${name}")"; return
  fi
  src3="$(in_container "machineid-${TAG}:local" 'syver validate -f json' 2>/dev/null | jq -r '.host["id-source"]')"
  if [ "${src3}" != hostname ]; then fail "${name}" "id-source after the fix is ${src3}, want hostname"
  else pass "${name}"; fi
}

# docker-env, dsyver-opts: every JSON document printed has host.id equal to
# the value the commands set with SYVER_HOST_ID= or --host-id, and id-source
# override.
ex_override_in_container() {
  local name="$1" b d want n=0 bad=""
  if [ "${name}" = docker-env ]; then build_image || { fail "${name}" "cannot build the test image"; return; }; fi
  d="$(newdir "${name}")"
  b="$(block "${name}")" || { fail "${name}" "cannot read the example"; return; }
  want="$(commands "${b}" | sed -nE 's/.*(SYVER_HOST_ID=|--host-id[ =])"?([A-Za-z0-9._:@\/-]+).*/\2/p' | head -1)"
  [ -n "${want}" ] || { fail "${name}" "sets no SYVER_HOST_ID or --host-id"; return; }
  run_block "${name}" "${d}"
  while IFS= read -r doc; do
    n=$((n + 1))
    [ "$(jq -r '.host.id + " " + .host["id-source"]' <<<"${doc}")" = "${want} override" ] || bad=1
  done < <(json_docs "${WORK}/out-${name}")
  if [ "${RC}" -ne 0 ]; then fail "${name}" "exit ${RC}: $(tail -3 "${WORK}/err-${name}")"
  elif [ "${n}" -eq 0 ]; then fail "${name}" "printed no JSON document"
  elif [ -n "${bad}" ]; then fail "${name}" "a document's host.id is not ${want} with id-source override"
  else pass "${name}"; fi
}

# dbus-uuidgen: in alpine:3, as root, there is no machine-id and the DMI UUID
# is not read in a container, so the id is the host name; after the commands
# (which may install dbus), id-source is machine-id.
ex_dbus() {
  local name=dbus-uuidgen b cmds out before after
  b="$(block "${name}")" || { fail "${name}" "cannot read the example"; return; }
  cmds="$(commands "${b}")"
  out="$(in_container alpine:3 "
syver validate -f json | tr -d '\n'; echo
command -v dbus-uuidgen >/dev/null || apk add --no-cache -q dbus >/dev/null
${cmds}
syver validate -f json | tr -d '\n'; echo" 2>"${WORK}/err-${name}")"
  before="$(sed -n 1p <<<"${out}" | jq -r '.host["id-source"]' 2>/dev/null)"
  after="$(tail -1 <<<"${out}" | jq -r '.host["id-source"]' 2>/dev/null)"
  if [ "${before}" != hostname ] || [ "${after}" != machine-id ]; then
    fail "${name}" "id-source before/after: ${before}/${after}, want hostname/machine-id: $(tail -3 "${WORK}/err-${name}")"
  else pass "${name}"; fi
}

# host-id-flag, host-id-env: as docker-env, on this host.
# labels: every JSON document has labels exactly {"env":"prod","team":"web"}.
# exclude-host: every JSON document has no host and has run.
ex_json_check() {
  local name="$1" filter="$2" what="$3" d n=0 bad=""
  d="$(newdir "${name}")"
  run_block "${name}" "${d}"
  while IFS= read -r doc; do
    n=$((n + 1))
    [ "$(jq -r "${filter}" <<<"${doc}")" = true ] || bad=1
  done < <(json_docs "${WORK}/out-${name}")
  if [ "${RC}" -ne 0 ]; then fail "${name}" "exit ${RC}: $(tail -3 "${WORK}/err-${name}")"
  elif [ "${n}" -eq 0 ]; then fail "${name}" "printed no JSON document"
  elif [ -n "${bad}" ]; then fail "${name}" "a document does not have ${what}"
  else pass "${name}"; fi
}

# serve-include-host: the commands start `syver serve ... -o include_host`
# over TLS in the background, fetch /healthz with curl, and stop the server;
# the JSON printed has host and run blocks. A server still running after the
# commands is stopped by run_block and fails the example (see stop_marked).
ex_serve() {
  local name=serve-include-host d n=0 bad=""
  d="$(newdir "${name}")"
  run_block "${name}" "${d}"
  while IFS= read -r doc; do
    n=$((n + 1))
    [ "$(jq -r 'has("host") and has("run") and (.host.id | length > 0)' <<<"${doc}")" = true ] || bad=1
  done < <(json_docs "${WORK}/out-${name}")
  if [ "${RC}" -ne 0 ]; then fail "${name}" "exit ${RC}: $(tail -3 "${WORK}/err-${name}")"
  elif [ "${n}" -eq 0 ]; then fail "${name}" "printed no JSON document: $(tail -3 "${WORK}/err-${name}")"
  elif [ -n "${bad}" ]; then fail "${name}" "the response has no host or run block"
  else pass "${name}"; fi
}

# match EXPECTED ACTUAL: line by line; "..." matches any lines; a leading
# timestamp matches any timestamp, "Total Duration: Xs" any duration.
match() {
  awk -v ef="$1" -v af="$2" '
    function norm(s) {
      sub(/^[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]T[0-9][0-9]:[0-9][0-9]:[0-9][0-9]Z /, "<TS> ", s)
      sub(/^Total Duration: [0-9.]+s$/, "Total Duration: <D>", s)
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

# older-release: each command runs with the 0.23.0 release first on PATH, and
# its output (stdout and stderr) must match the lines the block shows after
# it, by match()'s rules. Exit statuses are not compared.
ex_older() {
  local name=older-release b d n=0 line i bad=""
  fetch_old || { fail "${name}" "cannot fetch the 0.23.0 release binary"; return; }
  b="$(block "${name}")" || { fail "${name}" "cannot read the example"; return; }
  d="$(newdir "${name}")"
  local out="${WORK}/older"; rm -rf "${out}"; mkdir -p "${out}"
  local script="${out}/run.sh"
  echo 'cd "$1" || exit 99' >"${script}"
  while IFS= read -r line || [ -n "${line}" ]; do
    if [[ "${line}" == '$ '* ]]; then
      n=$((n + 1)); : >"${out}/want.${n}"
      printf '{ %s\n} >"%s/got.%d" 2>&1\n' "${line#\$ }" "${out}" "${n}" >>"${script}"
    elif [ "${n}" -gt 0 ]; then
      printf '%s\n' "${line}" >>"${out}/want.${n}"
    fi
  done <"${b}"
  [ "${n}" -gt 0 ] || { fail "${name}" "no commands"; return; }
  env -u SYVER_HOST_ID -u SYVER_LABELS PATH="${WORK}/old:${PATH}" "${MARK}" bash "${script}" "${d}" >/dev/null 2>&1
  stop_marked "${name}"
  for ((i = 1; i <= n; i++)); do
    if ! match "${out}/want.${i}" "${out}/got.${i}"; then
      bad="${bad} ${i}"
      echo "--- ${name} command ${i}: want (docs) / got"
      diff "${out}/want.${i}" "${out}/got.${i}" | sed 's/^/    /'
    fi
  done
  if [ -n "${bad}" ]; then fail "${name}" "output differs for command(s)${bad}"; else pass "${name}"; fi
}

# debug-sources: the commands run `syver -L DEBUG validate ...`; the output
# carries the host identity summary line, and every "host identity:" line is
# either it or "<source> not used: <reason>".
ex_debug() {
  local name=debug-sources d
  d="$(newdir "${name}")"
  run_block "${name}" "${d}"
  cat "${WORK}/out-${name}" "${WORK}/err-${name}" >"${WORK}/all-${name}"
  if [ "${RC}" -eq 99 ]; then
    fail "${name}" "$(tail -1 "${WORK}/err-${name}")"
  elif ! grep -q '\[DEBUG\] host identity: id-source [a-z-]*, fingerprint signals \[' "${WORK}/all-${name}"; then
    fail "${name}" "no host identity summary line"
  elif grep '\[DEBUG\] host identity: ' "${WORK}/all-${name}" | grep -vqE 'host identity: (id-source [a-z-]+, fingerprint signals \[[a-z -]*\], container (true|false)|[a-z-]+ not used: [a-z0-9 ./;-]+)$'; then
    fail "${name}" "a host identity line has another form"
  else pass "${name}"; fi
}

# --- run --------------------------------------------------------------------

# Every example name this script runs. A docs example it does not know fails,
# and so does a name listed here that the run below never reaches.
# internal/doctest's TestDocExamplesAreOwned reads this list.
KNOWN="python-recipe systemd-id128 regen-machine-id dockerfile-empty-machine-id
docker-env dsyver-opts dbus-uuidgen host-id-flag host-id-env labels exclude-host
serve-include-host older-release debug-sources"

KNOWN_RE="$(tr -s ' \n' '|' <<<"${KNOWN}" | sed 's/|$//')"
for p in "${PAGES[@]}"; do
  for n in $(doc_example_names "${p}" e2e:); do
    n="${n#e2e:}"
    # Other scripts own their own prefixes.
    case "${n}" in fips-* | sig-* | mldsa-*) continue ;; esac
    grep -qxE "${KNOWN_RE}" <<<"${n}" || fail "${n}" "${p} marks an example this script does not run"
  done
done

ex_reproduce python-recipe
ex_reproduce systemd-id128
ex_regen
ex_dockerfile
ex_override_in_container docker-env
ex_override_in_container dsyver-opts
ex_dbus
ex_override_in_container host-id-flag
ex_override_in_container host-id-env
ex_json_check labels '.host.labels == {"env":"prod","team":"web"}' 'labels {"env":"prod","team":"web"}'
ex_json_check exclude-host '(has("host") | not) and has("run")' 'run without host'
ex_serve
ex_older
ex_debug

for n in ${KNOWN}; do
  [[ "${RAN}" == *" ${n} "* ]] || fail "${n}" "listed in KNOWN but never run"
done
if [ -n "${FAILED}" ]; then
  log "FAIL (${PASSED} passed; failed:${FAILED})"
  exit 1
fi
log "ok (${PASSED} examples)"
