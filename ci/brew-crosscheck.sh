#!/usr/bin/env bash
# Cross-checks Syver's Homebrew backend against the host's own brew, on macOS.
#
#   ci/brew-crosscheck.sh <syver binary> [<brew>]
#
# Syver reads Homebrew's directories and never runs brew; this script is the
# other side. It asks brew what is installed (read-only: --prefix, --cellar,
# --caskroom, list), writes specs from the answers and runs them with the
# given syver, which must detect Homebrew by itself (no --package):
#
#   1. every formula and cask brew lists is installed, with exactly the
#      versions brew lists; a name brew does not know is not installed. A name
#      that is both a formula and a cask is checked as formula/<name> and
#      cask/<name>;
#   2. one formula with a single version Syver can order: ">= <installed>"
#      and ">= 0.1" pass, "> <installed>" and "< 0.1" fail;
#   3. every link in $(brew --prefix)/opt whose name has no Cellar rack (an
#      alias or a former name) is an error naming the formula.
#
# It fails when any count differs. It changes nothing on the host: specs and
# output go to a temporary directory that is removed on exit.
set -euo pipefail

if [[ $# -lt 1 || $# -gt 2 ]]; then
  echo "usage: $0 <syver binary> [<brew>]" >&2
  exit 2
fi
SYVER="$(cd "$(dirname "$1")" && pwd)/$(basename "$1")"
BREW="${2:-$(command -v brew || true)}"
if [[ -z "${BREW}" ]]; then
  for b in /opt/homebrew/bin/brew /usr/local/bin/brew; do
    [[ -x "${b}" ]] && BREW="${b}" && break
  done
fi
if [[ ! -x "${SYVER}" ]]; then
  echo "FAIL: ${SYVER} is not an executable" >&2
  exit 1
fi
if [[ -z "${BREW}" || ! -x "${BREW}" ]]; then
  echo "FAIL: no brew found; pass its path as the second argument" >&2
  exit 1
fi
export HOMEBREW_NO_AUTO_UPDATE=1 HOMEBREW_NO_ENV_HINTS=1 HOMEBREW_NO_INSTALL_CLEANUP=1
export SYVER_USE_ALPHA=1

WORK="$(mktemp -d)"
trap 'rm -rf "${WORK}"' EXIT
fails=0
fail() {
  echo "FAIL: $*"
  fails=$((fails + 1))
}

# A version Syver orders: digits and dots, then an optional _<revision>.
orderable() { [[ "$1" =~ ^[0-9]+(\.[0-9]+)*(_[0-9]+)?$ ]]; }

# Names and versions go into YAML double-quoted; refuse anything that would
# need escaping rather than escape it.
q() {
  if [[ "$1" == *'"'* || "$1" == *\\* ]]; then
    echo "FAIL: cannot quote ${1}" >&2
    exit 1
  fi
  printf '"%s"' "$1"
}

PREFIX="$("${BREW}" --prefix)"
CELLAR="$("${BREW}" --cellar)"
CASKROOM="$("${BREW}" --caskroom)"
echo "== syver: ${SYVER}"
"${SYVER}" --version
echo "== brew: ${BREW}"
"${BREW}" --version
echo "brew --prefix: ${PREFIX}"
echo "brew --cellar: ${CELLAR}"
echo "brew --caskroom: ${CASKROOM}"
for d in "${CELLAR}" "${PREFIX}/opt" "${CASKROOM}"; do
  echo "== ls -la ${d}"
  ls -la "${d}" 2>&1 | head -n 40 || true
done
receipt="$(find "${CELLAR}" -mindepth 3 -maxdepth 3 -name INSTALL_RECEIPT.json -print -quit 2>/dev/null || true)"
if [[ -n "${receipt}" ]]; then
  echo "== stat of one receipt"
  stat "${receipt}"
fi
for name in openssl python3; do
  echo "== brew list --versions ${name}"
  "${BREW}" list --versions "${name}" 2>&1 || true
done

"${BREW}" list --formula --versions >"${WORK}/formulae"
"${BREW}" list --cask --versions >"${WORK}/casks" 2>/dev/null || true
nformulae=$(wc -l <"${WORK}/formulae" | tr -d ' ')
ncasks=$(wc -l <"${WORK}/casks" | tr -d ' ')
echo "== ${nformulae} formulae and ${ncasks} casks installed"

# Which installed versions Syver can order.
for kind in formulae casks; do
  total=0
  unorderable=0
  while read -r -a fields; do
    for v in "${fields[@]:1}"; do
      total=$((total + 1))
      orderable "${v}" || unorderable=$((unorderable + 1))
    done
  done <"${WORK}/${kind}"
  echo "${kind}: ${unorderable} of ${total} installed versions are not digits and dots with an optional _revision"
done

cut -d' ' -f1 "${WORK}/formulae" | sort >"${WORK}/formula-names"
cut -d' ' -f1 "${WORK}/casks" | sort >"${WORK}/cask-names"
comm -12 "${WORK}/formula-names" "${WORK}/cask-names" >"${WORK}/both"

# 1. Everything brew lists, with exactly its versions.
spec="${WORK}/installed.yaml"
echo "package:" >"${spec}"
rows=0
add_rows() {
  local selector="$1" file="$2" name v key fields
  while read -r -a fields; do
    [[ "${#fields[@]}" -gt 0 ]] || continue
    name="${fields[0]}"
    key="${name}"
    if grep -qxF "${name}" "${WORK}/both"; then
      key="${selector}/${name}"
    fi
    {
      echo "  $(q "${key}"):"
      echo "    installed: true"
      echo "    versions:"
      echo "      consist-of:"
      for v in "${fields[@]:1}"; do
        echo "      - $(q "${v}")"
      done
    } >>"${spec}"
    rows=$((rows + 2))
  done <"${file}"
}
add_rows formula "${WORK}/formulae"
add_rows cask "${WORK}/casks"
cat >>"${spec}" <<'EOF'
  "syver-crosscheck-no-such-formula":
    installed: false
EOF
rows=$((rows + 1))

# 2. Constraints on one formula with a single version Syver can order.
pick=""
pickv=""
while read -r -a fields; do
  if [[ "${#fields[@]}" -eq 2 ]] && orderable "${fields[1]}" && ! grep -qxF "${fields[0]}" "${WORK}/both"; then
    pick="${fields[0]}"
    pickv="${fields[1]}"
    break
  fi
done <"${WORK}/formulae"
failspec="${WORK}/constraints-fail.yaml"
if [[ -n "${pick}" ]]; then
  echo "== version-constraint on ${pick} ${pickv}"
  for c in ">= ${pickv}" ">= 0.1"; do
    {
      echo "  $(q "xc-pass ${c}"):"
      echo "    name: $(q "${pick}")"
      echo "    installed: true"
      echo "    versions:"
      echo "      version-constraint: $(q "${c}")"
    } >>"${spec}"
    rows=$((rows + 2))
  done
  echo "package:" >"${failspec}"
  for c in "> ${pickv}" "< 0.1"; do
    {
      echo "  $(q "xc-fail ${c}"):"
      echo "    name: $(q "${pick}")"
      echo "    installed: true"
      echo "    versions:"
      echo "      version-constraint: $(q "${c}")"
    } >>"${failspec}"
  done
else
  echo "== no formula with a single version Syver can order; constraint rows skipped"
fi

# 3. Aliases and former names: opt/ links with no rack of their own.
aliasspec="${WORK}/aliases.yaml"
echo "package:" >"${aliasspec}"
aliases=0
for link in "${PREFIX}"/opt/*; do
  [[ -L "${link}" ]] || continue
  name="$(basename "${link}")"
  [[ -d "${CELLAR}/${name}" ]] && continue
  echo "alias: ${name} -> $(readlink "${link}")"
  {
    echo "  $(q "${name}"):"
    echo "    installed: true"
  } >>"${aliasspec}"
  aliases=$((aliases + 1))
done
echo "== ${aliases} aliases or former names in ${PREFIX}/opt"

# run <spec> <label>: validate with the detected package manager; the output
# is kept in ${WORK}/<label>.out and printed.
run() {
  echo "== syver validate ${2}"
  "${SYVER}" -g "$1" validate --no-color >"${WORK}/${2}.out" 2>&1 || true
  cat "${WORK}/${2}.out"
}
count_line() { grep -E '^Count: ' "${WORK}/${1}.out" || true; }

run "${spec}" installed
want="Count: ${rows}, Failed: 0, Skipped: 0"
[[ "$(count_line installed)" == "${want}" ]] || fail "installed: got '$(count_line installed)', want '${want}'"

if [[ -n "${pick}" ]]; then
  run "${failspec}" constraints-fail
  want="Count: 4, Failed: 2, Skipped: 0"
  [[ "$(count_line constraints-fail)" == "${want}" ]] || fail "constraints-fail: got '$(count_line constraints-fail)', want '${want}'"
fi

if [[ "${aliases}" -gt 0 ]]; then
  run "${aliasspec}" aliases
  want="Count: ${aliases}, Failed: ${aliases}, Skipped: 0"
  [[ "$(count_line aliases)" == "${want}" ]] || fail "aliases: got '$(count_line aliases)', want '${want}'"
  got=$(grep -c 'is a Homebrew alias or former name of' "${WORK}/aliases.out" || true)
  [[ "${got}" -eq "${aliases}" ]] || fail "aliases: ${got} alias errors, want ${aliases}"
fi

if [[ "${fails}" -gt 0 ]]; then
  echo "brew-crosscheck: ${fails} failed"
  exit 1
fi
echo "brew-crosscheck: OK (${rows} checks from brew's own list, ${aliases} aliases)"
