#!/usr/bin/env bash
# Captures the package managers' own answers into the oracle tables beside
# this script. Nothing here runs Syver: every answer comes from the tool's
# CLI in a container, so the tables can check Syver rather than agree with it.
#
#   system/testdata/vercmp/capture.sh          # needs Docker and the images below
#
# Inputs (edit these, then re-run):
#   pairs.tsv     manager<TAB>a<TAB>b      pairs to order
#   operands.tsv  manager<TAB>version      versions to validate (dpkg, apk)
# Outputs:
#   <manager>.tsv       a<TAB>b<TAB>result  result is -1, 0 or 1 (a older, same,
#                       newer) or "error" (the tool refuses the pair). A pair is
#                       written only when every image of that manager gives the
#                       same answer; a disagreement is written as a comment.
#   <manager>-valid.tsv version<TAB>verdict, one verdict column per image.
#
# Every container runs with --network none. Images that are not present are
# pulled, and removed again afterwards.
set -euo pipefail
cd "$(dirname "$0")"
DOCKER=${DOCKER_BIN:-docker}

RPM_IMAGES="ghcr.io/krameff/syver_rockylinux9 ghcr.io/krameff/syver_almalinux10 fedora:latest"
DPKG_IMAGES="debian:13 ghcr.io/krameff/syver_jammy"
APK_IMAGES="alpine:3 ghcr.io/krameff/syver_alpine3"
PACMAN_IMAGES="ghcr.io/krameff/syver_arch"

pulled=()
cleanup() { for i in "${pulled[@]}"; do $DOCKER rmi "$i" >/dev/null || true; done; }
trap cleanup EXIT
ensure() {
  if ! $DOCKER image inspect "$1" >/dev/null 2>&1; then
    $DOCKER pull -q "$1" >/dev/null
    pulled+=("$1")
  fi
}
# run_in IMAGE SCRIPT: runs SCRIPT with sh in IMAGE, stdin passed through.
run_in() { ensure "$1"; $DOCKER run --rm -i --network none "$1" sh -c "$2"; }

# Each script reads "a<TAB>b" lines and prints "a<TAB>b<TAB>result".
read_pairs='T=$(printf "\t"); while IFS="$T" read -r a b; do'
RPM_ORDER="$read_pairs"' r=$(rpm --eval "%{lua: print(rpm.vercmp(\"$a\", \"$b\"))}"); printf "%s\t%s\t%s\n" "$a" "$b" "$r"; done'
DPKG_ORDER="$read_pairs"' r=error
  if e=$(dpkg --compare-versions "$a" lt "$b" 2>&1); then [ -z "$e" ] && r=-1
  elif [ $? -eq 1 ] && [ -z "$e" ]; then
    if e=$(dpkg --compare-versions "$a" gt "$b" 2>&1); then [ -z "$e" ] && r=1
    elif [ $? -eq 1 ] && [ -z "$e" ]; then r=0; fi
  fi
  printf "%s\t%s\t%s\n" "$a" "$b" "$r"; done'
APK_ORDER="$read_pairs"' o=$(apk version -t "$a" "$b" 2>/dev/null); rc=$?
  case "$rc:$o" in "0:<") r=-1;; "0:=") r=0;; "0:>") r=1;; *) r=error;; esac
  printf "%s\t%s\t%s\n" "$a" "$b" "$r"; done'
PACMAN_ORDER="$read_pairs"' o=$(vercmp "$a" "$b"); if [ "$o" -lt 0 ]; then r=-1; elif [ "$o" -gt 0 ]; then r=1; else r=0; fi
  printf "%s\t%s\t%s\n" "$a" "$b" "$r"; done'

# Each script reads one version per line and prints "version<TAB>valid|invalid".
DPKG_VALID='while IFS= read -r v; do if dpkg --validate-version "$v" >/dev/null 2>&1; then r=valid; else r=invalid; fi; printf "%s\t%s\n" "$v" "$r"; done'
APK_VALID='while IFS= read -r v; do if apk version -c "$v" >/dev/null 2>&1; then r=valid; else r=invalid; fi; printf "%s\t%s\n" "$v" "$r"; done'

VERSION_CMD='rpm --version 2>/dev/null; dpkg --version 2>/dev/null | head -1; apk --version 2>/dev/null; pacman --version 2>/dev/null | grep -o "Pacman v[0-9.]*"; true'

today=$(date -u +%F)

# order MANAGER SCRIPT IMAGES...
order() {
  local m="$1" script="$2"; shift 2
  local tmp i n=0 out="$m.tsv"
  tmp=$(mktemp -d)
  awk -F'\t' -v m="$m" '$1 == m {print $2 "\t" $3}' pairs.tsv >"$tmp/pairs"
  {
    echo "# $m ordering, captured $today with the tool's own CLI by capture.sh, one"
    echo "# container per image, --network none. Columns: a, b, result (-1 a is older,"
    echo "# 0 the same, 1 newer, error the tool refuses the pair). Only pairs every"
    echo "# image below answers alike are rows; any other is a 'differs' comment."
    for i in "$@"; do
      echo "# image: $i: $(run_in "$i" "$VERSION_CMD" </dev/null | head -1)"
      run_in "$i" "$script" <"$tmp/pairs" >"$tmp/$n"
      n=$((n + 1))
    done
    paste "$tmp"/[0-9]* | awk -F'\t' -v n="$n" '{
      r = $3; same = 1; all = $3
      for (k = 1; k < n; k++) { c = $(3 * k + 3); all = all " " c; if (c != r) same = 0 }
      if (same) print $1 "\t" $2 "\t" r; else print "# differs: " $1 "\t" $2 "\t" all
    }'
  } >"$out"
  rm -rf "$tmp"
  echo "wrote $out" >&2
}

# valid MANAGER SCRIPT IMAGES...
valid() {
  local m="$1" script="$2"; shift 2
  local tmp i n=0 out="$m-valid.tsv" heads=""
  tmp=$(mktemp -d)
  awk -F'\t' -v m="$m" '$1 == m {print $2}' operands.tsv >"$tmp/ops"
  {
    echo "# $m operand validity, captured $today with the tool's own validator by"
    echo "# capture.sh (dpkg --validate-version; apk version -c), --network none."
    echo "# Columns: version, then one verdict per image in this order:"
    for i in "$@"; do
      echo "# image: $i: $(run_in "$i" "$VERSION_CMD" </dev/null | head -1)"
      run_in "$i" "$script" <"$tmp/ops" >"$tmp/$n"
      n=$((n + 1))
    done
    paste "$tmp"/[0-9]* | awk -F'\t' -v n="$n" '{
      line = $1; for (k = 0; k < n; k++) line = line "\t" $(2 * k + 2); print line
    }'
  } >"$out"
  rm -rf "$tmp"
  echo "wrote $out" >&2
}

# shellcheck disable=SC2086
order rpm "$RPM_ORDER" $RPM_IMAGES
# shellcheck disable=SC2086
order dpkg "$DPKG_ORDER" $DPKG_IMAGES
# shellcheck disable=SC2086
order apk "$APK_ORDER" $APK_IMAGES
# shellcheck disable=SC2086
order pacman "$PACMAN_ORDER" $PACMAN_IMAGES
# shellcheck disable=SC2086
valid dpkg "$DPKG_VALID" $DPKG_IMAGES
# shellcheck disable=SC2086
valid apk "$APK_VALID" $APK_IMAGES
