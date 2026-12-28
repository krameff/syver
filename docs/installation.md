# Installation

For macOS and Windows platform notes, see [platforms](platforms.md),
[macOS](macos.md) and [Windows](windows.md).

## Build from source

```bash
make build
```

Platform binaries are written under `release/` (for example `release/syver-linux-amd64`).

Install a built binary on your `PATH`:

```bash
cp release/syver-linux-amd64 /usr/local/bin/syver   # adjust OS/arch as needed
chmod +rx /usr/local/bin/syver
```

Build a single platform target:

```bash
make release/syver-linux-amd64
```

Alternatively, build with [GoReleaser](https://goreleaser.com/):

<!-- example: e2e:fips-goreleaser-build -->
```bash
goreleaser build --clean --single-target --snapshot --id binaries
```

The binary is written under `dist/`, in a directory named for the build id in
`.goreleaser.yaml`, `binaries`, so for example
`dist/binaries_linux_amd64_v1/syver`. `--id binaries` builds the ordinary
binary only: the `binaries-fips` build needs `SYVER_GOFIPS140` set (from
`ci/lib/fips140.sh`), and without it goreleaser stops with
`map has no entry for key "SYVER_GOFIPS140"`. For a `-fips` binary, see
[Building your own](fips.md#building-your-own).

## dsyver and other wrappers

* [dsyver](https://github.com/krameff/syver/blob/main/extras/dsyver/README.md): run syver against Docker/Podman containers
* [ksyver](https://github.com/krameff/syver/blob/main/extras/ksyver/README.md): run syver against a Kubernetes pod
* [dcsyver](https://github.com/krameff/syver/blob/main/extras/dcsyver/README.md): run syver against a Docker Compose service
* [sbxsyver](https://github.com/krameff/syver/blob/main/extras/sbxsyver/README.md): run syver inside a Docker Sandbox (`sbx`)

The goss-named `dgoss`, `kgoss` and `dcgoss` scripts still ship alongside
these as working shims, under the
[compatibility policy](goss-vs-syver.md#compatibility-policy).

`install.sh` installs `dsyver` and `dgoss` only. The other wrappers are assets
of each release, and from v0.23.0 the release's signed checksum file lists them
(see [Verifying release signatures](#verifying-release-signatures)). Replace
your copy when you upgrade Syver.

## Release binaries

The supported install path is:

```bash
curl -fsSL https://raw.githubusercontent.com/krameff/syver/main/install.sh | sh
```

It runs on Linux and macOS and installs the binary for your OS and
architecture, along with the `dsyver` and `dgoss` wrappers. On macOS the
wrappers need a separate Linux binary to copy into the container; the script
prints the commands, and the [dsyver README](https://github.com/krameff/syver/blob/main/extras/dsyver/README.md#mac-osx)
explains why. On Windows, download the binary from the releases page.
The script installs the ordinary binary; for a `-fips` one, download it as
[FIPS 140-3](fips.md#downloading-and-checking-a-fips-binary) shows. Running
the script replaces a `-fips` binary installed at the same path with the
ordinary one.

The script checks the downloaded binary against the release's
`syver_<version>_SHA256SUMS` file and stops without installing anything if the
checksum does not match, the binary is not listed, or the file cannot be
downloaded.

When `gpg` is installed, the script also checks the signature on that file,
`syver_<version>_SHA256SUMS.rsa.sig`, against the project's RSA signing key
(see [Verifying release signatures](#verifying-release-signatures)). The key
is built into the script rather than downloaded. It is the RSA key, which
also works where gpg runs in FIPS mode. The script stops without installing
anything if the signature is bad or was made by any other key, or if the
release has no signature. The only releases that may have none are the ones
published before v0.20.0, and only when you name one with `SYVER_VER`: a
release the script found as the latest must always be signed. gpg works in a
directory of its own under `$TMPDIR` (or `/tmp`), which is removed when the
script exits, so your own keyring is not touched.

Once the binary is verified, the script runs `syver --version` and stops
without installing anything unless the binary reports the version it asked
for, so an older release cannot be passed off under a newer version's name.

The script installs on the checksums alone, with a warning, when `gpg` is not
installed, and when you name a release from before v0.20.0, which has no
`.rsa.sig`. Set `SYVER_SKIP_CHECKSUM=1` to install without any of these
checks, including the checks on the wrappers below. Any warning is repeated
at the end of the output, so it is not lost among the downloads.

The script downloads `dsyver` and `dgoss` from the same release and checks
them before installing anything: from v0.23.0, against the release's signed
checksum file, which lists them; for an earlier release, whose checksum file
does not list them, against checksums built into the script. It stops
without installing anything if either does not match or, from v0.23.0, is
not listed.

Nothing is moved into `SYVER_DST` until the binary and both wrappers have
downloaded and passed every check, so if a download or check fails, nothing
in `SYVER_DST` is changed: an existing `syver`, `dsyver` and `dgoss` are left
as they were. The three files are then moved into place one after another;
an interrupt or a failed move during those moves can leave some of them new
and some old. The installed files are always mode `0755`, whatever the
umask.

Release assets are raw, uncompressed binaries named `syver-<os>-<arch>`
(for example `syver-linux-amd64`; Windows builds are named `syver-windows-amd64.exe`).
From 0.24.0, releases also publish `syver-linux-amd64-fips`, `syver-linux-arm64-fips`
and `syver-windows-amd64-fips.exe`, built for [FIPS 140-3](fips.md).
The goss-named binaries were last published with v0.9.1.

To install manually from a GitHub release:

```bash
SYVER_VER=v0.15.0   # any tag from the Releases page
curl -fL "https://github.com/krameff/syver/releases/download/${SYVER_VER}/syver-linux-amd64" \
  -o /tmp/syver
sudo mv /tmp/syver /usr/local/bin/syver
chmod +rx /usr/local/bin/syver
```

Adjust the version, OS, and architecture in the filename as needed. Release
binaries are 64-bit only: `linux` has `amd64`, `arm64`, `s390x` and `ppc64le`, `darwin`
has `amd64` and `arm64`, and `windows` has `amd64`. On a 32-bit system,
[build from source](#build-from-source).

## Verifying release signatures

Each release's checksum file, `syver_<version>_SHA256SUMS`, lists the SHA-256
of the files the release publishes. The checksum file and each SBOM are
signed, the `-fips` binaries' SBOMs included. Check the checksum file's
signature, then check your downloads against it: together they show that the
files came from this project and have not been changed.

### What a release is signed with

| Releases | Signature files |
| --- | --- |
| 0.7.0 to 0.19.x | `.sig` |
| 0.20.0 to 0.23.0 | `.sig` and `.rsa.sig` |
| 0.24.0 and later | `.rsa.sig` and `.mldsa.sig` |

| Signature file | Key | Fingerprint | Check it with |
| --- | --- | --- | --- |
| `.sig` | Ed25519, [`krameff-syver-key.asc`](https://github.com/krameff/syver/blob/main/krameff-syver-key.asc) | `CD218D529C95DC65A71F18D84C9E5095CABE5092` | gpg, not in FIPS mode |
| `.rsa.sig` | RSA-4096, [`krameff-syver-key-rsa.asc`](https://github.com/krameff/syver/blob/main/krameff-syver-key-rsa.asc) | `AC1C7F6FEC28F09F8DCF352DDBEADDD13E62F866` | gpg, including gpg in FIPS mode |
| `.mldsa.sig` | ML-DSA-87 (FIPS 204), [`krameff-syver-key-mldsa.pem`](https://github.com/krameff/syver/blob/main/krameff-syver-key-mldsa.pem) | `73b1fd2efc6587bc4ce63bd1b452cd12277b0058b4b10950c9a598080943d954`, the SHA-256 of the key's DER encoding: `openssl pkey -pubin -in krameff-syver-key-mldsa.pem -outform DER` piped to `sha256sum` (not `sha256sum` of the PEM file) | OpenSSL 3.5 or later |

Each signature file sits beside the file it signs: the checksum file's is
`syver_<version>_SHA256SUMS.rsa.sig`, an SBOM's
`syver-linux-amd64.spdx.json.rsa.sig`, and so on. A release before 0.24.0 has
no `.mldsa.sig`. Releases from 0.24.0 have no `.sig`, and do not attach
`krameff-syver-key.asc`.

From v0.23.0 the checksum file also lists the wrapper scripts, their
`.sha256` files and the public keys: `krameff-syver-key-rsa.asc` in every
such release, `krameff-syver-key.asc` in 0.23.0, and
`krameff-syver-key-mldsa.pem` from 0.24.0. So the same
`sha256sum --ignore-missing -c` checks a wrapper or a key downloaded from the
release.

### Which signature to check

| If you | Check | How |
| --- | --- | --- |
| have gpg, including gpg in FIPS mode | `.rsa.sig` | [RSA signature](#rsa-signature-rsasig) |
| have OpenSSL 3.5 or later and want the post-quantum signature | `.mldsa.sig` (you can check both) | [ML-DSA signature](#ml-dsa-signature-mldsasig) |
| downloaded a release before 0.20.0 | `.sig` | [Releases up to 0.23.0](#releases-up-to-0230-sig) |
| install with `install.sh` | nothing: when gpg is installed, the script checks the `.rsa.sig` itself | [Release binaries](#release-binaries) |
| are on Windows | the checksum file's signature, wherever you have gpg or OpenSSL 3.5, then compare the binary with the checksum file using `Get-FileHash` | [Windows](windows.md#fips-140-3-mode) |

### If you checked `.sig` before

From 0.24.0 there is no `.sig`. What replaces it:

* `gpg --verify <file>.sig` with `krameff-syver-key.asc` imported becomes
  `gpg --verify <file>.rsa.sig` with `krameff-syver-key-rsa.asc` imported:
  the same command, with a different key and suffix.
* An SBOM's `.sig` becomes its `.rsa.sig` or its `.mldsa.sig`.
* A script that downloads `krameff-syver-key.asc` from a release's assets
  gets a 404 from 0.24.0 on. Use the RSA key instead. The repository keeps
  `krameff-syver-key.asc` for checking older releases.
* `install.sh` already checks the `.rsa.sig`: nothing changes.

### RSA signature (`.rsa.sig`)

From 0.20.0 each release's checksum file and SBOMs are GPG-signed with the
project's RSA-4096 key (fingerprint `AC1C7F6FEC28F09F8DCF352DDBEADDD13E62F866`,
published as
[`krameff-syver-key-rsa.asc`](https://github.com/krameff/syver/blob/main/krameff-syver-key-rsa.asc)
at the repo root and attached to every release). Its signatures are in
`.rsa.sig` files, and it also works where gpg runs in FIPS mode. This is the
key `install.sh` checks.

<!-- example: e2e:sig-rsa -->
```bash
SYVER_VER=v0.23.0   # the release you downloaded

# import the signing key once
curl -fsSL https://raw.githubusercontent.com/krameff/syver/main/krameff-syver-key-rsa.asc | gpg --import

# download the checksum file and its .rsa.sig from the release page, then:
gpg --verify syver_${SYVER_VER#v}_SHA256SUMS.rsa.sig syver_${SYVER_VER#v}_SHA256SUMS
# --ignore-missing: the file lists every release asset, not only the one you downloaded
sha256sum --ignore-missing -c syver_${SYVER_VER#v}_SHA256SUMS
```

gpg prints `Good signature from "Krameff Solutions Limited ..."`, and
`sha256sum` prints `<file>: OK` for each listed file you downloaded. That
confirms the checksum file, and therefore every file it lists, came from this
project and has not been tampered with. gpg may also warn that the key is not
certified with a trusted signature: that is about your own keyring's trust
settings, not the signature.

### ML-DSA signature (`.mldsa.sig`)

From 0.24.0 the checksum file and each SBOM also carry an ML-DSA-87
signature (FIPS 204), a post-quantum algorithm, in `.mldsa.sig` files. It is
not an OpenPGP signature: check it with OpenSSL 3.5 or later and the public
key `krameff-syver-key-mldsa.pem` (repo root and every release), whose
fingerprint, the SHA-256 of the key's DER encoding, is
`73b1fd2efc6587bc4ce63bd1b452cd12277b0058b4b10950c9a598080943d954`.

Today the key is vouched for by the RSA-signed checksum file and by this page,
both of which rely on classical cryptography. Note the fingerprint now and
compare it whenever you fetch the key again: a fingerprint you recorded
before is what keeps the ML-DSA signature meaningful later.

**First, confirm the key is this project's.** A signature checked against a
key you have not confirmed proves nothing. Do one of these:

* Check the checksum file's `.rsa.sig` with gpg, as
  [RSA signature](#rsa-signature-rsasig) shows, with
  `krameff-syver-key-mldsa.pem` downloaded beside it: the `sha256sum` line
  must then print `krameff-syver-key-mldsa.pem: OK`. That line counts only
  after the RSA check. Without it, the checksum file is vouched for only by
  the ML-DSA signature, which was made with the very key being checked.
* Or compare the key's fingerprint with the one above. This prints the
  SHA-256 of the key's DER encoding, which is not the same as `sha256sum` of
  the PEM file:

<!-- example: e2e:mldsa-fingerprint -->
```bash
openssl pkey -pubin -in krameff-syver-key-mldsa.pem -outform DER | sha256sum
```

On OpenSSL older than 3.5 that command cannot read the key, and prints
`e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855  -`: the
SHA-256 of no input, not the key's fingerprint.

**Then check the signature** with the confirmed key:

<!-- example: e2e:mldsa-verify -->
```bash
SYVER_VER=v0.24.0   # the release you downloaded
# download syver_<version>_SHA256SUMS, its .mldsa.sig and krameff-syver-key-mldsa.pem from the release page, then:
openssl pkeyutl -verify -pubin -inkey krameff-syver-key-mldsa.pem -rawin -in syver_${SYVER_VER#v}_SHA256SUMS -sigfile syver_${SYVER_VER#v}_SHA256SUMS.mldsa.sig
# prints "Signature Verified Successfully"
sha256sum --ignore-missing -c syver_${SYVER_VER#v}_SHA256SUMS
```

`openssl list -signature-algorithms | grep -i ml-dsa` shows whether your
OpenSSL can check the signature. It lists ML-DSA-44, ML-DSA-65 and ML-DSA-87
where it can, and prints nothing where it cannot:

<!-- example: e2e:mldsa-openssl-check -->
```bash
openssl list -signature-algorithms | grep -i ml-dsa
```

OpenSSL 3.4 and earlier cannot (Debian 12 and Ubuntu 24.04, for example).
There, the check and the fingerprint command fail like this, with OpenSSL's
error details in place of `...`:

<!-- example: e2e:mldsa-openssl30 -->
```console
$ SYVER_VER=v0.24.0
$ openssl pkeyutl -verify -pubin -inkey krameff-syver-key-mldsa.pem -rawin -in syver_${SYVER_VER#v}_SHA256SUMS -sigfile syver_${SYVER_VER#v}_SHA256SUMS.mldsa.sig
Could not read public key from krameff-syver-key-mldsa.pem
...
pkeyutl: Error initializing context
$ openssl pkey -pubin -in krameff-syver-key-mldsa.pem -outform DER | sha256sum
Could not read key of Public Key from krameff-syver-key-mldsa.pem
...
e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855  -
```

On such a host, verify the `.rsa.sig` with gpg, or run the check in a
container with a newer OpenSSL, from the directory holding the three files
(confirm the key first, as above):

<!-- example: e2e:mldsa-container -->
```bash
SYVER_VER=v0.24.0   # the release you downloaded
docker run --rm -e SYVER_VER="$SYVER_VER" -e DEBIAN_FRONTEND=noninteractive -v "$PWD:/w:ro" -w /w debian:trixie sh -c 'apt-get update -qq && apt-get install -y -qq openssl >/dev/null && openssl pkeyutl -verify -pubin -inkey krameff-syver-key-mldsa.pem -rawin -in "syver_${SYVER_VER#v}_SHA256SUMS" -sigfile "syver_${SYVER_VER#v}_SHA256SUMS.mldsa.sig"'
```

The container installs OpenSSL from Debian's package archive over the
network, then prints `Signature Verified Successfully`. Keep
`-e SYVER_VER="$SYVER_VER"` as written: `-e SYVER_VER` alone passes nothing
for a shell variable that is not exported, and OpenSSL then reports
`Can't open "syver__SHA256SUMS"`.

### On a host in FIPS mode

gpg in FIPS mode verifies the `.rsa.sig` files. It rejects the Ed25519 key
that made the `.sig` files.

The `.mldsa.sig` check also works in FIPS mode: on AlmaLinux 10.1 with
OpenSSL 3.5.10, whose FIPS provider includes ML-DSA-87, the
`openssl pkeyutl -verify` command in
[ML-DSA signature](#ml-dsa-signature-mldsasig) verifies a good signature and
reports `Signature Verification Failure` for a changed file.

### Releases up to 0.23.0 (`.sig`)

Releases 0.7.0 to 0.23.0 also carry a `.sig`, signed with the project's
Ed25519 key (fingerprint `CD218D529C95DC65A71F18D84C9E5095CABE5092`,
published as
[`krameff-syver-key.asc`](https://github.com/krameff/syver/blob/main/krameff-syver-key.asc)).
0.24.0 and later do not. The key stays published for checking those
releases, and it is the one to use for a release before 0.20.0, which has no
`.rsa.sig`. gpg in FIPS mode rejects it.

<!-- example: e2e:sig-ed25519 -->
```bash
SYVER_VER=v0.23.0   # a release up to 0.23.0
curl -fsSL https://raw.githubusercontent.com/krameff/syver/main/krameff-syver-key.asc | gpg --import
# download syver_<version>_SHA256SUMS.sig and the checksum file from the release page, then:
gpg --verify syver_${SYVER_VER#v}_SHA256SUMS.sig syver_${SYVER_VER#v}_SHA256SUMS
sha256sum --ignore-missing -c syver_${SYVER_VER#v}_SHA256SUMS
```

### Troubleshooting signatures

Checking an `.mldsa.sig`:

<!-- example: e2e:mldsa-errors -->
| You see | Because | Do |
| --- | --- | --- |
| `Signature Verification Failure` | the file changed, the signature is for another file, or the key is not this project's | download the file and its own `.mldsa.sig` again, and check the key's fingerprint |
| `Can't open "syver__SHA256SUMS" for reading` (two underscores) | `SYVER_VER` is not set in that shell, or reached a container as `-e SYVER_VER` without being exported | set it as the block does, and pass it with `-e SYVER_VER="$SYVER_VER"` |
| `Could not read public key from krameff-syver-key-mldsa.pem`, then `pkeyutl: Error initializing context` | OpenSSL older than 3.5 | check the `.rsa.sig` with gpg, or use the container above |
| a fingerprint of `e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855` | OpenSSL older than 3.5 could not read the key; that is the SHA-256 of no input | as above |

Checking a `.rsa.sig` or `.sig`, and downloading:

<!-- example: e2e:sig-errors -->
| You see | Because | Do |
| --- | --- | --- |
| `gpg: Can't check signature: No public key` | the key imported is not the one that signed that file: for example the Ed25519 key for a `.rsa.sig`, or the maintainer's tag key for a release file | import the key [the table above](#what-a-release-is-signed-with) names for that signature file |
| `gpg: BAD signature from "Krameff Solutions Limited` | the checksum file changed | download it again |
| `curl: (22) The requested URL returned error: 404` | that file does not exist for that release: a `.mldsa.sig` before 0.24.0, or a `.sig` or `krameff-syver-key.asc` from 0.24.0 | check [what a release is signed with](#what-a-release-is-signed-with) |
| `<file>: FAILED` | the downloaded file changed | download it again |
| `sha256sum: <checksum file>: no file was verified` | none of the files the checksum file lists is in the directory under the name it lists | keep the release's file names, and run `sha256sum` in the directory you downloaded to |

## FIPS 140-3 mode

Line 3 of `syver --version` shows the Go Cryptographic Module a binary was
built with and the FIPS 140-3 mode it runs in. From 0.24.0, `-fips` binaries
for Linux amd64 and arm64 and Windows amd64 are built with a validated module
and start in FIPS 140-3 mode. [FIPS 140-3](fips.md) explains both, how to
choose and check a binary, and what changes in FIPS mode.
