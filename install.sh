#!/bin/sh

{
set -e

# SYVER_* is the primary name; the GOSS_* equivalent stays supported so
# existing pinned invocations keep working. `${VAR:-fallback}` treats an
# exported-but-empty value as unset, so a blank SYVER_VER falls through to a
# real GOSS_VER rather than shadowing it -- the same rule the binary and the
# wrapper scripts follow.
SYVER_VER="${SYVER_VER:-${GOSS_VER:-}}"
SYVER_DST="${SYVER_DST:-${GOSS_DST:-/usr/local/bin}}"

# Whether the version was chosen by the user rather than by the latest-release
# redirect. Only a version the user named may be one of the unsigned releases
# from before v0.20.0: see pre_signing_release.
pinned=0
[ -n "$SYVER_VER" ] && pinned=1

# Every request is HTTPS only, redirects included.
if [ -z "$SYVER_VER" ]; then
    LATEST_URL="https://github.com/krameff/syver/releases/latest"
    LATEST_EFFECTIVE=$(curl --proto '=https' --proto-redir '=https' -fsSL -o /dev/null "$LATEST_URL" -w '%{url_effective}') || LATEST_EFFECTIVE=""
    SYVER_VER=${LATEST_EFFECTIVE##*/}
fi
if [ -z "$SYVER_VER" ]; then
    echo "ERROR: Could not automatically detect latest version, set SYVER_VER env var and re-run"
    exit 1
fi
INSTALL_LOC="${SYVER_DST%/}/syver"
DSYVER_INSTALL_LOC="${SYVER_DST%/}/dsyver"
DGOSS_INSTALL_LOC="${SYVER_DST%/}/dgoss"

# Every download lands in a private directory inside SYVER_DST, and nothing
# is moved into place until the binary and both wrappers are complete and
# verified, so a failed download or check leaves SYVER_DST as it was, and no
# truncated file or HTML error page ever lands where the binary should be.
# The three final moves are not atomic as a set: an interrupt or a failed
# move during them can leave some files new and some old. Creating the
# directory doubles as the writability check, and the trap removes it
# however the script exits.
TMP_DIR=""
GPG_DIR=""
cleanup() {
    if [ -n "$GPG_DIR" ]; then
        # gpg starts an agent for the key ring the signature check makes in
        # GPG_DIR. Stop it, and remove the socket directory it may have made
        # under /run/user, so nothing outlives the install.
        if command -v gpgconf >/dev/null 2>&1; then
            gpgconf --homedir "$GPG_DIR" --kill all >/dev/null 2>&1 || true
            gpgconf --homedir "$GPG_DIR" --remove-socketdir >/dev/null 2>&1 || true
        fi
        rm -rf "$GPG_DIR"
    fi
    if [ -n "$TMP_DIR" ]; then
        rm -rf "$TMP_DIR"
    fi
}
trap cleanup EXIT
trap 'cleanup; exit 1' HUP INT TERM
TMP_DIR=$(mktemp -d "${SYVER_DST%/}/.syver-install.XXXXXX" 2>/dev/null) || {
    TMP_DIR=""
    echo "ERROR: Cannot write to $SYVER_DST set SYVER_DST elsewhere or use sudo"
    exit 1
}

# download URL FILE: -f turns an HTTP error (a mistyped SYVER_VER is a 404)
# into a failure instead of saving the error page.
download() {
    echo "Downloading $1"
    curl --proto '=https' --proto-redir '=https' -fsSL "$1" -o "$2" || {
        echo "ERROR: Download failed: $1" >&2
        exit 1
    }
}

# sha256 FILE prints the file's SHA-256: sha256sum on Linux, shasum on macOS.
sha256() {
    if command -v sha256sum >/dev/null 2>&1; then
        sha256sum "$1" | awk '{ print $1 }'
    elif command -v shasum >/dev/null 2>&1; then
        shasum -a 256 "$1" | awk '{ print $1 }'
    else
        return 1
    fi
}

# The release signing key: krameff-syver-key-rsa.asc at the root of the
# repository, which signs each release's SHA256SUMS in a .rsa.sig file from
# v0.20.0 on. It is embedded here, not downloaded, because a key fetched from
# the same place as the files it checks would vouch for whatever that place
# served. A signature counts only when gpg reports it valid and made by the
# key whose primary fingerprint is pinned below.
#
# The key expires on 2029-11-10. gpg still accepts a signature from it after
# that (it reports EXPKEYSIG and VALIDSIG and exits 0), so releases signed
# before then keep installing. Rotating or extending the key means replacing
# the block below and this fingerprint together, from the new
# krameff-syver-key-rsa.asc.
release_key_fpr='AC1C7F6FEC28F09F8DCF352DDBEADDD13E62F866'
release_key() {
    cat <<'SYVER_RELEASE_KEY'
-----BEGIN PGP PUBLIC KEY BLOCK-----

mQINBGr0YiYBEAC5m25PMyJqBkAk4og6MUlqkwfBn6sM6dh7chnpeiSV2bRPW9Bk
FSYOY8CbVZeQ8xdMm3fCcSgDF6fv25bYmllq0fvJGvipILLNbgqSPU6hEyqVlHk9
l2sr04oRBj49Eje9+Gc1RyJpI3/3D7Xb4X4LGTEyxc8emAQVosXsOf2DYCWxrxQp
THSfbXXXUfriRyEZFNSbU5pTXENA5lIXufBEUDtKYIPkBGmBYj5gW5CdotEA02tE
7a4FGn6SVJQK+z/vGVWva6KeZHlJdCguoAej/eF9goJpxgyXuCpOzJOUJXEG730k
gaNTfJJwkjq3R/JouAATkvfD9G3Xlo29ITwBW2IXcGgBUoB9+oGHszhcEend8NGZ
SzOS7n0YKfON4dEpjawXgcnRe3I6R42RlRWtfYXhYSzNN1QTowuTNC0jTiK9agfk
2JoLiEuW+8730Czk8c5BDwyC0qbnI0WLz2q0Qkvq/v+txG24XLX3NHo/DZfgMgmp
KaHyvxdh5/YIDaTeTCPJ9/n3eKcV9gkJAAl1SxDgHA+o7CdL9wlS+kCQugt7wocD
pTnvl5SUSRDnvZ9KhAPX4JRBpEacXvk2u1RtHgppL4OrN/9qfZpUULeihzMSfNuK
3WqVMPseXPhfwnpyWs+7z6SH9tM7mRKT5uuLO26QEPedQYTfHaUsyDVEfQARAQAB
tEhLcmFtZWZmIFNvbHV0aW9ucyBMaW1pdGVkIC0gU3l2ZXIgU2lnbmluZyBLZXkg
KFJTQSkgPGdpdGh1YkBrcmFtZWZmLmNvbT6JAlcEEwEKAEEWIQSsHH9v7Cjwn43P
NS3b6t3RPmL4ZgUCavRiJgIbAwUJBaOagAULCQgHAgIiAgYVCgkICwIEFgIDAQIe
BwIXgAAKCRDb6t3RPmL4ZrG2D/9hmWksurjjz3SWvJUIw4a3/76DzrMmt0FFhbuX
bp0/1TokBW887k14Ue3SnNqf01B7EV4sREAojkmeIGEcayWb9C70LNecqmI0l380
oktF+QwdUdps3vDk0wmTI+0yGOlvBXwG4pWTxazn+D1dD1e98q5je37oHF7scR5/
LPdH2eNTu8z2fk0OCMMZO1w1DJORp+AYRg6T6ezL2wumg7Z44dN7lKaJjc2oS3pa
ZcGvZ4q7PzoaAhkiGJ1t2g/lnXsEI3VQIX7HmKA6bNlaqVv+aOABqj3BpnfwBW7a
UxTfoJ6+4NWwwtS06hL7oRpQTrJ1mBjaSsVWixHlnYV6UGIDlOkHve2wws9Va05k
mz07wR+lhU016ZGrZiTekOaRRSVQstdc2QsVWEfgPGSRyOLBQY2YQC2ULfAe3Ivn
qwr9g0kFD7UEsvRydkBbaxVfTyjC7f53PSJhF1HE63SlaNfAl2ERlQDDINv3jxD0
FbEjTZOrXieGU8ha5zRwZNN1DEBwpdpT8jvgpjO3SGPONZBL0zitF0KJVzqoFolF
5mKUzZFQwJJW7exD8kBcQeZ3lkfh/F+FbLaVWO7wMzeEtXjkPGEmQXAnJB/J9Ilp
vldqIXl41oJFRSdoSy9R7ShcsgNUDJLlsZt5MijQuAthAyAWgmSRoTuhf3fitHPa
Fy9ppoh1BBAWCgAdFiEEUVTObk+HEth7nIcNzAcQedToT3cFAmr0emwACgkQzAcQ
edToT3cYrQEA9t3eS2O3TCYcj0FkpPNPTRrTq0Jn+U5XD9tXSYgDQ30BAPQ11zpg
eq0oC1PzQH3B43WUTgoNNlLVo5PZ74Z0LPMJ
=Uij6
-----END PGP PUBLIC KEY BLOCK-----
SYVER_RELEASE_KEY
}

# The releases published before releases were signed: v0.20.0 was the first
# with a .rsa.sig. The list is closed, because those releases are frozen.
pre_signing_releases='v0.7.0 v0.8.0 v0.9.0 v0.9.1 v0.9.2 v0.9.3 v0.9.4 v0.10.0
v0.11.0 v0.11.1 v0.11.2 v0.12.0 v0.12.1 v0.12.2 v0.13.0 v0.14.0 v0.15.0 v0.15.1
v0.15.2 v0.15.3 v0.16.0 v0.16.1'

# pre_signing_release VERSION succeeds when VERSION is exactly one of
# pre_signing_releases. Every other version, including any tag a release
# could be given later, must be signed.
pre_signing_release() {
    case "$1" in
        '' | *[!0-9A-Za-z.-]*) return 1 ;;
    esac
    for r in $pre_signing_releases; do
        [ "$1" = "$r" ] && return 0
    done
    return 1
}

# dsyver and dgoss as published in each release before v0.23.0, whose
# SHA256SUMS does not list them: tag, dsyver SHA-256, dgoss SHA-256.
# Generated from the signed release tags (git show <tag>:extras/dsyver/<name>)
# and checked against each release's assets and published .sha256 files.
# Closed, because those releases are frozen. Releases from v0.23.0 list both in SHA256SUMS.
pre_sums_wrappers='v0.7.0 bc73326d53309499eb9351dea754caa27fed42b39be078efe82795d47fb13f5b a29e66d2bbc2e69f9a9a322c9fcce91cbae834f9d956e43db1d1c8fb7babed00
v0.8.0 bc73326d53309499eb9351dea754caa27fed42b39be078efe82795d47fb13f5b a29e66d2bbc2e69f9a9a322c9fcce91cbae834f9d956e43db1d1c8fb7babed00
v0.9.0 bc73326d53309499eb9351dea754caa27fed42b39be078efe82795d47fb13f5b a29e66d2bbc2e69f9a9a322c9fcce91cbae834f9d956e43db1d1c8fb7babed00
v0.9.1 bc73326d53309499eb9351dea754caa27fed42b39be078efe82795d47fb13f5b a29e66d2bbc2e69f9a9a322c9fcce91cbae834f9d956e43db1d1c8fb7babed00
v0.9.2 bc73326d53309499eb9351dea754caa27fed42b39be078efe82795d47fb13f5b a29e66d2bbc2e69f9a9a322c9fcce91cbae834f9d956e43db1d1c8fb7babed00
v0.9.3 bc73326d53309499eb9351dea754caa27fed42b39be078efe82795d47fb13f5b a29e66d2bbc2e69f9a9a322c9fcce91cbae834f9d956e43db1d1c8fb7babed00
v0.9.4 bc73326d53309499eb9351dea754caa27fed42b39be078efe82795d47fb13f5b a29e66d2bbc2e69f9a9a322c9fcce91cbae834f9d956e43db1d1c8fb7babed00
v0.10.0 bc73326d53309499eb9351dea754caa27fed42b39be078efe82795d47fb13f5b a29e66d2bbc2e69f9a9a322c9fcce91cbae834f9d956e43db1d1c8fb7babed00
v0.11.0 bc73326d53309499eb9351dea754caa27fed42b39be078efe82795d47fb13f5b a29e66d2bbc2e69f9a9a322c9fcce91cbae834f9d956e43db1d1c8fb7babed00
v0.11.1 bc73326d53309499eb9351dea754caa27fed42b39be078efe82795d47fb13f5b a29e66d2bbc2e69f9a9a322c9fcce91cbae834f9d956e43db1d1c8fb7babed00
v0.11.2 bc73326d53309499eb9351dea754caa27fed42b39be078efe82795d47fb13f5b a29e66d2bbc2e69f9a9a322c9fcce91cbae834f9d956e43db1d1c8fb7babed00
v0.12.0 bc73326d53309499eb9351dea754caa27fed42b39be078efe82795d47fb13f5b a29e66d2bbc2e69f9a9a322c9fcce91cbae834f9d956e43db1d1c8fb7babed00
v0.12.1 a1bc1fed5ae01fb8635eda12153d3d61b1dcb33a0489904ba0108b29a4378e39 8e904fe4f12b018206925e942ca725c70ada7d588a2728036b65abdd90db60d7
v0.12.2 a1bc1fed5ae01fb8635eda12153d3d61b1dcb33a0489904ba0108b29a4378e39 8e904fe4f12b018206925e942ca725c70ada7d588a2728036b65abdd90db60d7
v0.13.0 a1bc1fed5ae01fb8635eda12153d3d61b1dcb33a0489904ba0108b29a4378e39 8e904fe4f12b018206925e942ca725c70ada7d588a2728036b65abdd90db60d7
v0.14.0 1f8ff1b4a5a435c3f7e15a58b8b2749b4b22f09504642c631b6abd1c9fa403c8 69dac925594242e4428eb5028607260001ff125e9279aff40b97cc3190fdf349
v0.15.0 1f8ff1b4a5a435c3f7e15a58b8b2749b4b22f09504642c631b6abd1c9fa403c8 942d824ed1d2542688faf527a84fda4af67e62a3594adc8219f03ad57c18fc88
v0.15.1 c97d3295557843dcab332a7c1ecc3ce0729061799afeb765b265fcdfab2cf3d6 ec007cf37db190a9162312f8dacd34ccd7e93a7b48d9223bc7ea01cb9c0aeb37
v0.15.2 c97d3295557843dcab332a7c1ecc3ce0729061799afeb765b265fcdfab2cf3d6 ec007cf37db190a9162312f8dacd34ccd7e93a7b48d9223bc7ea01cb9c0aeb37
v0.15.3 4735e4b4b2349223e3d524037037528a2cee7627c7b9fa607cc6968d66da5935 96adeeb5c23c5103b7044e0cf50c0d45ffe3d75b9403e1118c25ebf4ba09f87a
v0.16.0 4735e4b4b2349223e3d524037037528a2cee7627c7b9fa607cc6968d66da5935 96adeeb5c23c5103b7044e0cf50c0d45ffe3d75b9403e1118c25ebf4ba09f87a
v0.16.1 4735e4b4b2349223e3d524037037528a2cee7627c7b9fa607cc6968d66da5935 96adeeb5c23c5103b7044e0cf50c0d45ffe3d75b9403e1118c25ebf4ba09f87a
v0.20.0 4735e4b4b2349223e3d524037037528a2cee7627c7b9fa607cc6968d66da5935 96adeeb5c23c5103b7044e0cf50c0d45ffe3d75b9403e1118c25ebf4ba09f87a
v0.21.0 4735e4b4b2349223e3d524037037528a2cee7627c7b9fa607cc6968d66da5935 96adeeb5c23c5103b7044e0cf50c0d45ffe3d75b9403e1118c25ebf4ba09f87a
v0.22.0 4735e4b4b2349223e3d524037037528a2cee7627c7b9fa607cc6968d66da5935 96adeeb5c23c5103b7044e0cf50c0d45ffe3d75b9403e1118c25ebf4ba09f87a'

# check_hash NAME WANT FROM exits unless TMP_DIR/NAME hashes to WANT, which
# came from FROM.
check_hash() {
    got=$(sha256 "$TMP_DIR/$1") || {
        echo "ERROR: Neither sha256sum nor shasum is available to verify the binary; set SYVER_SKIP_CHECKSUM=1 to install without verifying" >&2
        exit 1
    }
    if [ "$got" != "$2" ]; then
        echo "ERROR: Checksum mismatch for $1: expected $2, got $got" >&2
        exit 1
    fi
    echo "Verified $1 against $3"
}

# check_sum NAME SUMS [SUFFIX] exits unless TMP_DIR/NAME has the SHA-256 that
# TMP_DIR/SUMS lists for NAME. The name must match a whole entry, not part of
# one. SUFFIX ends the error when NAME is not listed.
check_sum() {
    want=$(awk -v name="$1" '$2 == name { print $1; exit }' "$TMP_DIR/$2")
    if [ -z "$want" ]; then
        echo "ERROR: $1 is not listed in $2${3:-}" >&2
        exit 1
    fi
    check_hash "$1" "$want" "$2"
}

# check_wrapper NAME COLUMN checks a downloaded wrapper: against
# pre_sums_wrappers (COLUMN 2 for dsyver, 3 for dgoss) when SYVER_VER is one of
# its tags, and against SHA256SUMS otherwise. For a tag in the table the
# SHA256SUMS is not consulted at all: it is unsigned before v0.20.0, and
# whoever could replace an old release's assets could add a line to it.
check_wrapper() {
    case "$SYVER_VER" in
        '' | *[!0-9A-Za-z.-]*) want="" ;;
        *) want=$(printf '%s\n' "$pre_sums_wrappers" | awk -v t="$SYVER_VER" -v c="$2" '$1 == t { print $c; exit }') ;;
    esac
    if [ -n "$want" ]; then
        check_hash "$1" "$want" "the hashes in this script for $SYVER_VER"
    else
        check_sum "$1" "$sums" ", so $SYVER_VER is not installed"
    fi
}

# warn MESSAGE prints a warning now and keeps it for the summary printed when
# the script finishes, so it is not lost in the download output.
WARNINGS=""
warn() {
    echo "WARNING: $1" >&2
    WARNINGS="${WARNINGS}WARNING: $1
"
}

# verify_signature SUMS checks the downloaded SUMS file against its .rsa.sig
# with the embedded key, and exits unless the signature is good and made by
# the pinned key. Without gpg it warns and returns.
verify_signature() {
    if ! command -v gpg >/dev/null 2>&1; then
        warn "gpg is not installed, so the signature on $1 was not checked; the checksums were verified"
        return 0
    fi
    sig="$1.rsa.sig"
    # -S is left out: a release without the file is reported below.
    if ! curl --proto '=https' --proto-redir '=https' -fsL "$release_url/$sig" -o "$TMP_DIR/$sig"; then
        # Only a release from before signing, named by the user, may lack a
        # signature. A release that "latest" points at never may: otherwise
        # whoever can publish a release could tag it v0.19.9 and skip the check.
        if [ "$pinned" = 1 ] && pre_signing_release "$SYVER_VER"; then
            warn "$SYVER_VER is from before v0.20.0 and has no signature to check; the checksums were verified"
            return 0
        fi
        echo "ERROR: Could not download $release_url/$sig. Every release from v0.20.0 is signed, and an older one installs without a signature only when SYVER_VER names it, so $SYVER_VER is not installed" >&2
        exit 1
    fi
    # The key ring gets a directory of its own in the system's temporary
    # directory, not in TMP_DIR: without /run/user, gpg-agent's socket goes
    # in it, a socket path is limited to about 100 bytes, and a long
    # SYVER_DST would pass that and stop gpg from starting.
    GPG_DIR=$(mktemp -d "${TMPDIR:-/tmp}/syver-gpg.XXXXXX") || {
        GPG_DIR=""
        echo "ERROR: Cannot create a temporary directory for gpg in ${TMPDIR:-/tmp}" >&2
        exit 1
    }
    # --homedir alone is not enough: with the user's own GNUPGHOME in the
    # environment, gpgconf leaves the agent's socket directory under /run/user
    # behind. Exported for this script only.
    GNUPGHOME="$GPG_DIR"
    export GNUPGHOME
    release_key >"$TMP_DIR/release-key.asc"
    if ! gpg --homedir "$GPG_DIR" --batch --no-tty --quiet --import "$TMP_DIR/release-key.asc" 2>"$TMP_DIR/gpg.err"; then
        echo "ERROR: gpg could not import the Syver release key:" >&2
        cat "$TMP_DIR/gpg.err" >&2
        exit 1
    fi
    # --status-fd 1 writes gpg's machine-readable verdict. Field 12 of a
    # VALIDSIG line is the fingerprint of the signing key's primary key.
    rc=0
    gpg --homedir "$GPG_DIR" --batch --no-tty --status-fd 1 --verify "$TMP_DIR/$sig" "$TMP_DIR/$1" \
        >"$TMP_DIR/gpg.status" 2>"$TMP_DIR/gpg.err" || rc=$?
    if [ "$rc" -ne 0 ]; then
        echo "ERROR: The signature on $1 does not verify, so $SYVER_VER is not installed:" >&2
        cat "$TMP_DIR/gpg.err" >&2
        exit 1
    fi
    signer=$(awk '$1 == "[GNUPG:]" && $2 == "VALIDSIG" { print $12 }' "$TMP_DIR/gpg.status")
    if [ "$signer" != "$release_key_fpr" ]; then
        echo "ERROR: $1 is signed by ${signer:-an unknown key}, not the Syver release key $release_key_fpr, so $SYVER_VER is not installed" >&2
        exit 1
    fi
    echo "Verified $1 signature"
}

case "$(uname -s)" in
    Linux)
        os="linux"
        ;;
    Darwin)
        os="darwin"
        ;;
    *)
        # Windows has a release binary (syver-windows-amd64.exe) but no shell to
        # run this script in; download it from the releases page instead.
        echo "error: unsupported OS: $(uname -s), download a binary from https://github.com/krameff/syver/releases" >&2
        exit 1
        ;;
esac

# Reference: https://wiki.debian.org/ArchitectureSpecificsMemo
case "$(uname -m)" in
    x86_64)
        arch="amd64"
        ;;
    aarch64|arm64)
        arch="arm64"
        ;;
    s390x)
        arch="s390x"
        ;;
    ppc64le)
        arch="ppc64le"
        ;;
    *)
        # Release binaries are 64-bit only; 32-bit systems can build from source.
        echo "error: unknown/unsupported architecture: $(uname -m)" >&2
        exit 1
        ;;
esac

# darwin is published for amd64 and arm64 only.
if [ "$os" = "darwin" ] && [ "$arch" != "amd64" ] && [ "$arch" != "arm64" ]; then
    echo "error: unknown/unsupported architecture: $(uname -m) on $(uname -s)" >&2
    exit 1
fi

release_url="https://github.com/krameff/syver/releases/download/$SYVER_VER"
asset="syver-$os-$arch"

download "$release_url/$asset" "$TMP_DIR/$asset"

# Each release publishes syver_<version>_SHA256SUMS (the version without its
# leading v) listing every release binary, from v0.23.0 the wrapper scripts
# too, and from v0.20.0 a signature over it. The file is fetched once, and the
# binary and the wrappers are all checked against that one copy, the one whose
# signature was checked. SYVER_SKIP_CHECKSUM=1 skips every check, for a mirror
# or release that does not carry the files.
verified=0
if [ "${SYVER_SKIP_CHECKSUM:-}" = "1" ]; then
    warn "SYVER_SKIP_CHECKSUM=1, installing $asset, dsyver and dgoss without verifying their checksums or the signature"
else
    sums="syver_${SYVER_VER#v}_SHA256SUMS"
    curl --proto '=https' --proto-redir '=https' -fsSL "$release_url/$sums" -o "$TMP_DIR/$sums" || {
        echo "ERROR: Could not download $release_url/$sums to verify the binary; set SYVER_SKIP_CHECKSUM=1 to install without verifying" >&2
        exit 1
    }
    check_sum "$asset" "$sums"
    verify_signature "$sums"
    verified=1
fi

# The wrapper scripts come from the same release as the binary, and are
# fetched after whatever checks ran on the binary and the signature.
download "$release_url/dsyver" "$TMP_DIR/dsyver"
# The goss-named wrapper is still shipped as a working shim, under the
# compatibility policy in docs/goss-vs-syver.md.
download "$release_url/dgoss" "$TMP_DIR/dgoss"
if [ "$verified" = 1 ]; then
    check_wrapper dsyver 2
    check_wrapper dgoss 3
fi

# An explicit mode, so the installed files do not depend on the umask.
chmod 0755 "$TMP_DIR/$asset" "$TMP_DIR/dsyver" "$TMP_DIR/dgoss"
# The signed SUMS names no version, so a genuine older release could be served
# under a newer tag. The verified binary must report the version asked for.
version_out=$("$TMP_DIR/$asset" --version 2>&1) || {
    echo "ERROR: $asset did not run (syver --version failed), so $SYVER_VER is not installed" >&2
    exit 1
}
if [ "$verified" = 1 ]; then
    reported=$(printf '%s\n' "$version_out" | awk 'NR == 1')
    if [ "$reported" != "syver version ${SYVER_VER#v}" ]; then
        shown=$(printf '%s\n' "$version_out" | awk 'NR == 1 { gsub(/[^[:print:]]/, "?"); print substr($0, 1, 100) }')
        echo "ERROR: $asset reports \"$shown\", not \"syver version ${SYVER_VER#v}\", so $SYVER_VER is not installed" >&2
        exit 1
    fi
fi

# Everything has passed: only now is anything in SYVER_DST replaced. Each move
# is a rename within one filesystem.
mv -f "$TMP_DIR/$asset" "$INSTALL_LOC"
echo "Syver $SYVER_VER has been installed to $INSTALL_LOC"
echo "syver --version"
printf '%s\n' "$version_out"
mv -f "$TMP_DIR/dsyver" "$DSYVER_INSTALL_LOC"
echo "dsyver $SYVER_VER has been installed to $DSYVER_INSTALL_LOC"
mv -f "$TMP_DIR/dgoss" "$DGOSS_INSTALL_LOC"
echo "dgoss $SYVER_VER has been installed to $DGOSS_INSTALL_LOC (compatibility shim)"

# dsyver copies the syver binary into the container it tests, and the darwin
# binary installed above cannot run in a Linux container.
if [ "$os" = "darwin" ]; then
    echo
    echo "NOTE: dsyver and dgoss need a Linux syver binary to copy into the container. For example:"
    echo "  curl -fL $release_url/syver-linux-$arch -o ~/syver-linux-$arch"
    echo "  chmod +x ~/syver-linux-$arch"
    echo "  export SYVER_PATH=~/syver-linux-$arch"
fi

# Repeat any warning where it will be seen: the last thing printed.
if [ -n "$WARNINGS" ]; then
    {
        echo
        echo "**********************************************************************"
        echo "WARNING: this install was not fully verified:"
        printf '%s' "$WARNINGS"
        echo "**********************************************************************"
    } >&2
fi
}
