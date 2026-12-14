# Installation

For macOS and Windows platform notes, see [platforms](platforms.md).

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

```bash
goreleaser build --clean --single-target --snapshot
```

The binary is written under `dist/`, in a directory named for the build id in
`.goreleaser.yaml` -- currently `binaries`, so for example
`dist/binaries_linux_amd64_v1/syver`.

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

The script checks the downloaded binary against the release's
`syver_<version>_SHA256SUMS` file and stops without installing anything if the
checksum does not match, the binary is not listed, or the file cannot be
downloaded.

When `gpg` is installed, the script also checks the signature on that file,
`syver_<version>_SHA256SUMS.rsa.sig`, against the project's RSA signing key
(see [Verifying release signatures](#verifying-release-signatures)). The key
is built into the script rather than downloaded. It is the RSA key because
gpg in FIPS mode rejects the Ed25519 one. The script stops without installing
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

From 0.20.0 each release's `SHA256SUMS` checksum file is GPG-signed with the
project's RSA-4096 key (fingerprint `AC1C7F6FEC28F09F8DCF352DDBEADDD13E62F866`,
published as
[`krameff-syver-key-rsa.asc`](https://github.com/krameff/syver/blob/main/krameff-syver-key-rsa.asc)
at the repo root and attached to every release). Its signatures are in
`.rsa.sig` files, and it also works where gpg runs in FIPS mode. This is the
key `install.sh` checks.

```bash
SYVER_VER=v0.22.0   # the release you downloaded

# import the signing key once
curl -fsSL https://raw.githubusercontent.com/krameff/syver/main/krameff-syver-key-rsa.asc | gpg --import

# download the checksum file and its .rsa.sig from the release page, then:
gpg --verify syver_${SYVER_VER#v}_SHA256SUMS.rsa.sig syver_${SYVER_VER#v}_SHA256SUMS
# --ignore-missing: the file lists every release asset, not only the one you downloaded
sha256sum --ignore-missing -c syver_${SYVER_VER#v}_SHA256SUMS
```

Releases 0.7.0 to 0.23.0 are also signed with the project's Ed25519 key
(fingerprint `CD218D529C95DC65A71F18D84C9E5095CABE5092`, published as
[`krameff-syver-key.asc`](https://github.com/krameff/syver/blob/main/krameff-syver-key.asc)),
in `.sig` files. **0.23.0 is the last release with `.sig` files.** Use this key
for a release before 0.20.0, which has no `.rsa.sig`; gpg in FIPS mode rejects
it. `krameff-syver-key.asc` stays published for checking 0.23.0 and earlier.

```bash
curl -fsSL https://raw.githubusercontent.com/krameff/syver/main/krameff-syver-key.asc | gpg --import
# download syver_<version>_SHA256SUMS.sig and the checksum file from the release page, then:
gpg --verify syver_${SYVER_VER#v}_SHA256SUMS.sig syver_${SYVER_VER#v}_SHA256SUMS
```

A `gpg --verify` output of `Good signature from "Krameff Solutions Limited..."`
confirms the checksum file (and therefore every archive listed in it) came
from this project and hasn't been tampered with.

From v0.23.0 the checksum file also lists the wrapper scripts, their
`.sha256` files and the two public keys, so the same
`sha256sum --ignore-missing -c` checks a wrapper downloaded from the release.

## FIPS 140-3 mode

syver is pure Go, and its cryptography comes from Go's own FIPS 140-3
module, the Go Cryptographic Module. `syver --version` reports how a binary
uses it, on its third line (see [`--version`](cli.md#-version)):

```console
$ GODEBUG=fips140=on syver --version
syver version 0.22.0
Krameff Solutions Ltd
fips140: mode=on module=none
```

* `module` is the frozen module version the binary was built with, or `none`
  when it was built against the standard library's own copy, as a plain
  `go build` or the standard release binaries are.
* `mode` is the FIPS 140-3 mode the syver process is running in: `off`, `on`
  or `only`. It is syver's own setting, not the host's. A host with FIPS mode
  enabled does NOT switch syver into FIPS mode; check the host's setting with
  a `file:` check on `/proc/sys/crypto/fips_enabled`.
* `GODEBUG=fips140=on` and `GODEBUG=fips140=off` turn the mode on and off for
  one run. `GODEBUG=fips140=debug` is the same as `on` (and reports
  `mode=on`), and also prints Go's self-test messages to standard error.
* `GODEBUG=fips140=only` makes algorithms that FIPS 140-3 does not approve
  fail. Go documents it as an aid for finding them, not for production. In
  syver, under `only`:
    * a file check's `md5:` attribute fails with a message naming `sha256`
      and `sha512`, which keep working, and the file's other checks still
      run. In mode `on`, `md5:` works as before;
    * the template functions `md5sum`, `md5Sum`, `sha1sum`, `sha1Sum`, and
      `genPrivateKey` with a key type the mode refuses (`dsa`), fail the
      render with an error naming the function;
    * any other template function that uses a refused algorithm renders an
      empty value;
    * `bcrypt` and `htpasswd` are outside Go's enforcement and run normally.
* TLS: in FIPS mode Go's `crypto/tls` negotiates only FIPS 140-3 approved
  protocol versions, cipher suites, key exchanges and signature algorithms,
  for the `http` resource and for [`serve` over HTTPS](cli.md#serve). An
  `https` check against a server that offers none of them fails its
  handshake. `allow-insecure: true` still skips certificate verification in
  FIPS mode.
