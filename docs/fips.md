# FIPS 140-3

This page explains how Syver's cryptography relates to FIPS 140-3: which
binary to download, how to check what a binary is doing, and what changes
when FIPS 140-3 mode is on.

Examples use `syver` for an ordinary Syver binary installed on your `PATH`
(as `install.sh` installs it), and `./syver-linux-amd64-fips` for a `-fips`
binary downloaded into the current directory. In example output, `...` stands
for lines left out.

## What Syver uses

Syver is written in Go, and its cryptography comes from Go's own packages.
The FIPS 140-3 approved algorithms among them (SHA-2, AES, the TLS key
exchanges and signatures, and others) are implemented by the Go Cryptographic
Module, a part of the Go standard library.

* On Linux the binary is static and links no system library, so the host's
  OpenSSL and its crypto policy do not change what Syver uses. An `https`
  check without `ca-file:` does trust the certificate authorities in the
  host's certificate files.
* On Windows and macOS, an `https` check without `ca-file:` has the operating
  system verify the server's certificate chain, so the host's certificate
  store and its chain policy decide that part of the check.

Two things are separate, and `syver --version` reports both on its third
line:

* the **module** a binary was built with: either a frozen, validated version
  of the Go Cryptographic Module, or the Go standard library's own copy;
* the FIPS 140-3 **mode** the Syver process runs in: off, on, or only.

What this does and does not claim is in
[What is and is not claimed](#what-is-and-is-not-claimed).

## Which binary to use

Each release publishes ordinary binaries and, for some platforms, `-fips`
binaries:

| Binary | Module | Starts in FIPS 140-3 mode | `--version` line 3 by default | TLS |
| :-- | :-- | :-- | :-- | :-- |
| `syver-<os>-<arch>` | the Go standard library's own copy | no | `fips140: mode=off module=none` | every protocol version, cipher suite and key exchange Go supports by default |
| `syver-<os>-<arch>-fips` | Go Cryptographic Module v1.26.0 | yes | `fips140: mode=on module=v1.26.0 module-id=v1.26.0-cd900eea` | FIPS 140-3 approved settings only (see [What changes in FIPS mode](#what-changes-in-fips-mode)) |

* `-fips` binaries are published for `linux/amd64`, `linux/arm64` and
  `windows/amd64`: `syver-linux-amd64-fips`, `syver-linux-arm64-fips` and
  `syver-windows-amd64-fips.exe`. Each has an SBOM named like it, for example
  `syver-linux-amd64-fips.spdx.json`, and each is listed in the release's
  signed checksum file.
* A `-fips` binary has the same version on line 1 of `--version`, and the
  same features, as the ordinary binary of the same release, so version
  checks treat the two alike. Line 3 tells them apart.
* Choose a `-fips` binary when you need Syver to use a validated module. In
  FIPS 140-3 mode an `https` check against a server that offers no FIPS 140-3
  approved TLS settings fails, where the ordinary binary passes
  ([What changes in FIPS mode](#what-changes-in-fips-mode)).
* Not provided: `-fips` binaries for macOS, `s390x` or `ppc64le`, a FIPS
  container image, and a `-fips` choice in `install.sh`, which installs the
  ordinary binary. To get a `-fips` binary for another platform,
  [build it yourself](#building-your-own).
* The Windows `-fips` binary is alpha quality, like every Windows binary:
  see [Windows](windows.md) and the alpha gate on [platforms](platforms.md).

## Downloading and checking a `-fips` binary

Download the binary and the release's checksum file, check the binary
against it, and confirm what line 3 says. The checksum file is signed: check
its signature before relying on it, as
[Verifying release signatures](installation.md#verifying-release-signatures)
shows.

<!-- example: e2e:fips-download -->
```console
$ SYVER_VER=v0.24.0
$ curl -fsSLO "https://github.com/krameff/syver/releases/download/${SYVER_VER}/syver-linux-amd64-fips"
$ curl -fsSLO "https://github.com/krameff/syver/releases/download/${SYVER_VER}/syver_${SYVER_VER#v}_SHA256SUMS"
$ sha256sum --ignore-missing -c "syver_${SYVER_VER#v}_SHA256SUMS"
syver-linux-amd64-fips: OK
$ chmod +x syver-linux-amd64-fips
$ ./syver-linux-amd64-fips --version
syver version 0.24.0
Krameff Solutions Ltd
fips140: mode=on module=v1.26.0 module-id=v1.26.0-cd900eea
```

Keep the binary's release name until it has been checked: `sha256sum` finds
the file by that name.

Line 3 of a `-fips` binary must name the module, `module=v1.26.0`, and the
exact build of it, `module-id=v1.26.0-cd900eea`. If it says `module=none`,
the binary is an ordinary one.

If Go is installed, `go version -m` reads the same facts from the build
information Go records in the binary:

<!-- example: e2e:fips-go-version-m -->
```console
$ go version -m syver-linux-amd64-fips | grep -oE '(GOFIPS140|DefaultGODEBUG)=.*'
DefaultGODEBUG=fips140=on
GOFIPS140=v1.26.0-cd900eea
```

`GOFIPS140` is the module the binary was built with, and
`DefaultGODEBUG=fips140=on` makes it start in FIPS 140-3 mode. An ordinary
binary shows neither.

To use it as `syver`, install it under that name on your `PATH`:

<!-- example: e2e:fips-install -->
```console
$ sudo install -m 0755 syver-linux-amd64-fips /usr/local/bin/syver
$ syver --version
syver version 0.24.0
Krameff Solutions Ltd
fips140: mode=on module=v1.26.0 module-id=v1.26.0-cd900eea
```

`install.sh` installs the ordinary binary to the same place,
`/usr/local/bin/syver` by default, so running it afterwards replaces a `-fips`
binary installed this way. To upgrade, repeat these steps with the new
release.

On Windows, see [checking a download](windows.md#fips-140-3-mode) with
PowerShell.

## Reading line 3

Line 3 of `syver --version` is `fips140: ` followed by `key=value` pairs, in
this order:

* `mode`: `off`, `on` or `only`, the FIPS 140-3 mode the Syver process runs
  in;
* `module`: the frozen module version the binary was built with, or `none`
  when it uses the Go standard library's own copy;
* `module-id`: the exact build of that module, present only when `module` is
  not `none`.

Every combination of binary and `GODEBUG` setting:

<!-- example: e2e:fips-state-table -->
| Binary | `GODEBUG` | Line 3 | Meaning |
| :-- | :-- | :-- | :-- |
| ordinary | unset | `fips140: mode=off module=none` | FIPS 140-3 mode off |
| ordinary | `fips140=on` | `fips140: mode=on module=none` | FIPS 140-3 mode on, with the standard library's own copy of the module, which is not a validated module version |
| ordinary | `fips140=only` | `fips140: mode=only module=none` | as `on`, and algorithms FIPS 140-3 does not approve fail |
| `-fips` | unset | `fips140: mode=on module=v1.26.0 module-id=v1.26.0-cd900eea` | the validated module, in FIPS 140-3 mode |
| `-fips` | `fips140=off` | `fips140: mode=off module=v1.26.0 module-id=v1.26.0-cd900eea` | the validated module, with FIPS 140-3 mode turned off |
| `-fips` | `fips140=` | `fips140: mode=off module=v1.26.0 module-id=v1.26.0-cd900eea` | an empty value is the same as `off` |
| `-fips` | `fips140=only` | `fips140: mode=only module=v1.26.0 module-id=v1.26.0-cd900eea` | the validated module; algorithms FIPS 140-3 does not approve fail |
| `-fips` | `fips140=debug` | `fips140: mode=on module=v1.26.0 module-id=v1.26.0-cd900eea` | as unset, and Go's self-test messages go to standard error |

Read line 3, not line 1, to tell the binaries apart: line 1 is the same for
both. `mode` is the Syver process's mode, not the host's (see
[The host's FIPS mode is separate](#the-hosts-fips-mode-is-separate)).

To check, across a fleet, that the `syver` on each host's `PATH` is a
`-fips` binary running in FIPS 140-3 mode, put this in your spec:

<!-- example: e2e:fips-command-check -->
```yaml
command:
  syver-fips-state:
    exec: syver --version
    exit-status: 0
    stdout: ["/^fips140: mode=on module=v/"]
```

It fails for an ordinary binary. It also fails for a `-fips` binary when
`GODEBUG` in the environment `syver validate` runs in sets `fips140=off`,
`fips140=` or `fips140=only`, because line 3 then reads `mode=off` or
`mode=only`.

## Turning the mode on and off

Go's `GODEBUG` environment variable sets the mode for one run. It is read
when Syver starts and cannot change while it runs.

* `GODEBUG=fips140=on` turns FIPS 140-3 mode on. On an ordinary binary this
  uses the standard library's own copy of the module, not a validated module
  version:

    <!-- example: e2e:fips-mode-on -->
    ```console
    $ GODEBUG=fips140=on syver --version
    syver version 0.24.0
    Krameff Solutions Ltd
    fips140: mode=on module=none
    ```

* `GODEBUG=fips140=off` turns it off, including on a `-fips` binary, which
  starts with it on.
* `GODEBUG=fips140=debug` is `on`, and also prints Go's self-test messages
  to standard error:

    <!-- example: e2e:fips-debug -->
    ```console
    $ GODEBUG=fips140=debug ./syver-linux-amd64-fips --version
    FIPS 140-3 self-test passed: cSHAKE128
    ...
    syver version 0.24.0
    Krameff Solutions Ltd
    fips140: mode=on module=v1.26.0 module-id=v1.26.0-cd900eea
    ```

* `GODEBUG=fips140=only` is `on`, and makes algorithms that FIPS 140-3 does
  not approve fail. Go documents it as a best-effort aid for finding such
  uses, not for production. What it changes in Syver is listed under
  [What changes in FIPS mode](#what-changes-in-fips-mode).
* `GODEBUG=fips140=` with an empty value is the same as `off`, including on
  a `-fips` binary, and gives no error.
* Any other value stops every command before it starts, with a Go panic and
  exit status 2:

    <!-- example: e2e:fips-godebug-invalid -->
    ```console
    $ GODEBUG=fips140=yes syver --version
    panic: fips140: unknown GODEBUG setting fips140=yes

    goroutine 1 [running]:
    ...
    ```

To set it in PowerShell, see [Windows](windows.md#fips-140-3-mode). In a
container, pass it with `-e`, as [container image](container_image.md#fips-140-3)
shows.

## The host's FIPS mode is separate

A host running in FIPS mode does not switch Syver into FIPS 140-3 mode: Go
does not read the host's setting. An ordinary binary on such a host still
prints `mode=off`. Use a `-fips` binary, or set `GODEBUG=fips140=on`.

To check the host's own setting, check it in your spec. On Linux:

<!-- example: e2e:fips-host-check -->
```yaml
file:
  /proc/sys/crypto/fips_enabled:
    exists: true
    contents: ["/^1$/"]
```

On Windows, check the FIPS policy with the `registry:` check in
[Windows](windows.md#fips-140-3-mode).

## What changes in FIPS mode

In FIPS 140-3 mode (`on`, `debug` or `only`):

* **TLS.** For the `http` resource and for [`serve` over HTTPS](cli.md#serve),
  Go's `crypto/tls` uses only FIPS 140-3 approved settings. An `https` check
  offers TLS 1.2 and 1.3, AES-GCM cipher suites, and key exchange on P-256,
  P-384 or P-521 or the hybrid post-quantum `X25519MLKEM768`,
  `SecP256r1MLKEM768` and `SecP384r1MLKEM1024`. The server's certificate must
  have an RSA key of 2048 bits or more, an ECDSA key on one of those curves,
  an Ed25519 key or an ML-DSA key. An `https` check against a server that
  offers none of these fails its handshake with an error such as:

    <!-- example: fips-tls-error -->
    ```text
    Get "https://legacy.example.com/": remote error: tls: handshake failure
    ```

    This server offered only the X25519 key exchange, which FIPS 140-3 mode
    does not allow. A server whose certificate has a key FIPS 140-3 does not
    allow, such as RSA under 2048 bits, fails the check with:

    <!-- example: fips-tls-cert-error -->
    ```text
    Get "https://legacy.example.com/": tls: failed to verify certificate: tls: no FIPS compatible certificate chains found
    ```

* **`allow-insecure: true`** still skips certificate verification in FIPS
  mode. Under `GODEBUG=fips140=only`, though, a server certificate with a key
  FIPS 140-3 does not allow still fails, because the server's signature made
  with that key is refused:

    <!-- example: fips-tls-weak-key-error -->
    ```text
    Get "https://legacy.example.com/": tls: invalid signature by the server certificate: crypto/rsa: use of keys smaller than 2048 bits is not allowed in FIPS 140-only mode
    ```

Under `GODEBUG=fips140=only`, also:

* A file check's `md5:` attribute fails with this message, and the file's
  other checks, `sha256:` and `sha512:` included, still run:

    <!-- example: fips-md5-error -->
    ```text
    md5 is not available when syver runs in FIPS 140-only mode (GODEBUG=fips140=only); check this file with sha256 or sha512
    ```

    For example, with this spec saved as `syver.yaml`:

    <!-- example: e2e:fips-only-md5 -->
    ```yaml
    file:
      empty.txt:
        exists: true
        md5: d41d8cd98f00b204e9800998ecf8427e
        sha256: e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855
    ```

    ```console
    $ touch empty.txt
    $ GODEBUG=fips140=only syver validate
    .F.

    Failures/Skipped:

    File: empty.txt: md5:
    Error
        md5 is not available when syver runs in FIPS 140-only mode (GODEBUG=fips140=only); check this file with sha256 or sha512

    Total Duration: 0.000s
    Count: 3, Failed: 1, Skipped: 0
    ```

* The template functions `md5sum`, `md5Sum`, `sha1sum`, `sha1Sum`, and
  `genPrivateKey` with a key type the mode refuses (`dsa`), fail the render.
  The error names the function and what to use instead:

    <!-- example: fips-template-errors -->
    ```text
    template function md5sum failed in FIPS 140-only mode: it uses an algorithm that mode does not allow (for a checksum, use sha256Sum)
    template function md5Sum failed in FIPS 140-only mode: it uses an algorithm that mode does not allow (for a checksum, use sha256Sum)
    template function sha1sum failed in FIPS 140-only mode: it uses an algorithm that mode does not allow (for a checksum, use sha256Sum)
    template function sha1Sum failed in FIPS 140-only mode: it uses an algorithm that mode does not allow (for a checksum, use sha256Sum)
    template function genPrivateKey failed in FIPS 140-only mode: it uses an algorithm that mode does not allow (for a key, use rsa, ecdsa or ed25519)
    ```

    For example, with this spec saved as `checksums.yaml`:

    <!-- example: e2e:fips-only-template -->
    ```yaml
    matching:
      checksum:
        content: '{{ sha256Sum "x" }}'
        matches: 2d711642b726b04401627ca9fbac32f5c8530fb1903cc4db02258717921a4881
      legacy-checksum:
        content: '{{ md5Sum "x" }}'
        matches: 9dd4e461268c8034f5c8564e155c67a6
    ```

    ```console
    $ syver -g checksums.yaml validate
    ..

    Total Duration: 0.000s
    Count: 2, Failed: 0, Skipped: 0
    $ GODEBUG=fips140=only syver -g checksums.yaml validate
    Error: template: test:6:17: executing "test" at <md5Sum "x">: error calling md5Sum: template function md5Sum failed in FIPS 140-only mode: it uses an algorithm that mode does not allow (for a checksum, use sha256Sum)
    ```

    The spec cannot be rendered, so `validate` exits with status 78, as for
    any spec it cannot read ([exit codes](cli.md#exit-codes)).

* `bcrypt` and `htpasswd` are outside Go's FIPS 140-3 enforcement and run
  normally. The functions listed above are the ones known to use an
  algorithm the mode refuses. A template function that did so and is not
  listed would render `<no value>` or an empty string instead of failing, so
  check the output of `syver render` under `GODEBUG=fips140=only` when you
  rely on a template.

In mode `on`, `md5:` and the template functions above work as they do with
the mode off: Go allows those algorithms there.

## Building your own

For a platform without a published `-fips` binary, build one from a checkout
of a release that has the `-fips` target (0.24.0 or later). Add `-fips` to
the platform's make target; the binary keeps it in its name:

<!-- example: e2e:fips-self-build -->
```console
$ make release/syver-darwin-arm64-fips
...
$ go version -m release/syver-darwin-arm64-fips | grep -o 'GOFIPS140=.*'
GOFIPS140=v1.26.0-cd900eea
```

On the machine it was built for, `./syver-darwin-arm64-fips --version`
then shows line 3 as in [Reading line 3](#reading-line-3).

A `-fips` build needs `go1.27.5` or later. Earlier Go 1.27 releases carry
an earlier iteration of the module under the same version name, v1.26.0;
a binary built with one reports `module-id=v1.26.0` with no suffix. With
Go's default `GOTOOLCHAIN=auto`, an older Go downloads and uses the Go
release the checkout's `go.mod` names instead. With `GOTOOLCHAIN=local`, the
build refuses an older Go:

<!-- example: fips-floor-error -->
```text
ci/release-build.sh: refusing a -fips build with go1.27.4: the Go Cryptographic Module v1.26.0 needs go1.27.5 or later, as earlier Go releases link an earlier iteration of it
```

With `go build` directly, set `GOFIPS140` yourself, and check `go version`
first, as nothing checks it for you. A mistyped value, and a module version
your Go does not ship, each stop the build:

<!-- example: e2e:fips-self-build-errors -->
```console
$ GOFIPS140=v1.26.0 CGO_ENABLED=0 go build -o syver ./cmd/syver
$ ./syver --version
syver version (devel)
Krameff Solutions Ltd
fips140: mode=on module=v1.26.0 module-id=v1.26.0-cd900eea
$ GOFIPS140=1.26.0 go build -o syver ./cmd/syver
go: invalid GOFIPS140: must be off, latest, inprocess, certified, or v1.Y.Z
$ GOFIPS140=v1.99.0 go build -o syver ./cmd/syver
go: unknown GOFIPS140 version "v1.99.0"
```

A checkout of a release from before the `-fips` target accepts the same
make target, but builds an ordinary binary under the `-fips` name. Check
line 3:

<!-- example: e2e:fips-older-checkout -->
```console
$ make release/syver-linux-amd64-fips
...
$ ./release/syver-linux-amd64-fips --version
syver version v0.23.0
Krameff Solutions Ltd
fips140: mode=off module=none
```

## What is and is not claimed

The `-fips` binaries use the Go Cryptographic Module v1.26.0
([CMVP certificate #5581](https://csrc.nist.gov/projects/cryptographic-module-validation-program/certificate/5581))
and start in FIPS 140-3 mode. The certificate covers the module, not Syver,
and it applies when the module operates in its approved mode. The
certificate's Security Policy lists the operating environments the module was
tested on and those its vendor affirms: Linux and Windows on x86-64 and ARM,
and macOS on Apple M series, among them. Intel Macs are not listed. For an
operating environment it does not list, CMVP makes no statement about the
module's correct operation. Check yours against the
Security Policy, linked from the certificate.

Not claimed:

* that Syver itself is validated, certified or compliant with FIPS 140-3;
* that an ordinary binary run with `GODEBUG=fips140=on` uses a validated
  module: it uses the standard library's own copy (`module=none`);
* anything about the host, its kernel, its OpenSSL or its FIPS policy;
* that `GODEBUG=fips140=only` finds every use of an algorithm FIPS 140-3
  does not approve: Go describes it as best effort.

Using a validated module may not on its own meet a regulatory requirement.
See Go's [FIPS 140-3 Compliance](https://go.dev/doc/security/fips140) page
for how the module, its versions and the modes work.

## Older releases

| Release | `--version` | Under `GODEBUG=fips140=only` | `-fips` binaries |
| :-- | :-- | :-- | :-- |
| before 0.22.0 | two lines, no line 3; a binary built with `go build` or `go install` has no `--version` flag | `md5:` on an empty file reports one `panic:` result in place of the file's other results; the template functions above render `<no value>` (`genPrivateKey "dsa"`: an empty string) without an error | none |
| 0.22.0 and 0.23.0 | line 3, as on this page | as on this page | none: an ordinary binary run with `GODEBUG=fips140=on` reports `mode=on module=none` |
| 0.24.0 and later | line 3 | as on this page | `linux/amd64`, `linux/arm64`, `windows/amd64` |

With the 0.21.0 release binary, the specs from
[What changes in FIPS mode](#what-changes-in-fips-mode), and an empty
`empty.txt`:

<!-- example: e2e:fips-older-release -->
```console
$ ./syver-linux-amd64 --version
syver version 0.21.0
Krameff Solutions Ltd
$ GODEBUG=fips140=only ./syver-linux-amd64 validate 2>/dev/null
F

Failures/Skipped:

File: empty.txt: panic:
Error
    panic: crypto/md5: use of MD5 is not allowed in FIPS 140-only mode

Total Duration: 0.000s
Count: 1, Failed: 1, Skipped: 0
$ GODEBUG=fips140=only ./syver-linux-amd64 -g checksums.yaml render
matching:
  checksum:
    content: 2d711642b726b04401627ca9fbac32f5c8530fb1903cc4db02258717921a4881
    matches: 2d711642b726b04401627ca9fbac32f5c8530fb1903cc4db02258717921a4881
  legacy-checksum:
    content: <no value>
    matches: 9dd4e461268c8034f5c8564e155c67a6
$ go install github.com/krameff/syver/cmd/syver@v0.21.0
...
$ syver --version 2>&1 | grep 'Incorrect Usage'
Incorrect Usage: flag provided but not defined: -version
```

## Troubleshooting

| Symptom | Cause | Fix |
| :-- | :-- | :-- |
| `mode=off` on a host in FIPS mode | Syver does not read the host's setting | use a `-fips` binary, or set `GODEBUG=fips140=on` |
| `mode=on module=none` | an ordinary binary with FIPS 140-3 mode turned on: not a validated module version | use a `-fips` binary |
| `mode=off module=v1.26.0 ...` from a `-fips` binary | `GODEBUG` sets `fips140=off`, or `fips140=` with an empty value | unset `GODEBUG`, or set `fips140=on` |
| `syver` is an ordinary binary again after an upgrade | `install.sh` installs the ordinary binary over the `-fips` one | install the new release's `-fips` binary as in [Downloading and checking](#downloading-and-checking-a-fips-binary) |
| no line 3 in `--version` | a release before 0.22.0 | upgrade |
| `panic: fips140: unknown GODEBUG setting ...`, exit status 2 | `GODEBUG` has a `fips140` value Go does not know | use `on`, `off`, `debug` or `only` |
| `remote error: tls: handshake failure` on an `https` check | the server offers no FIPS 140-3 approved TLS settings | confirm with an ordinary binary; then change the server's TLS configuration, or run that check without FIPS mode |
| `tls: failed to verify certificate: tls: no FIPS compatible certificate chains found` | the server's certificate chain has a key FIPS 140-3 does not allow, such as RSA under 2048 bits | replace the certificate, or run that check without FIPS mode |
| `tls: invalid signature by the server certificate: crypto/rsa: use of keys smaller than 2048 bits ...` with `allow-insecure: true` | under `GODEBUG=fips140=only`, `allow-insecure` does not cover a key FIPS 140-3 does not allow | replace the certificate, or run that check in mode `on` |
| `md5 is not available when syver runs in FIPS 140-only mode ...` | `md5:` under `GODEBUG=fips140=only` | check the file with `sha256:` or `sha512:` |
| `template function ... failed in FIPS 140-only mode ...` | a template function the mode refuses | follow the hint in the message: `sha256Sum`, or a key type of `rsa`, `ecdsa` or `ed25519` |
| `FIPS 140-3 self-test passed: ...` lines on standard error | `GODEBUG=fips140=debug` is set | unset it, or set `on` |
| `sha256sum: ...: no file was verified`, or `...: FAILED` | the binary was saved under another name, or the download was cut short | keep the release's file name until it is checked; download it again |
| the Windows binary exits, pointing at the alpha gate | every Windows binary is alpha quality | set `SYVER_USE_ALPHA=1`, see [Windows](windows.md) |
| a build error | see [Building your own](#building-your-own) | |

The two `sha256sum` messages, for a binary saved under another name and for a
download cut short:

<!-- example: e2e:fips-sha256sum-errors -->
```console
$ sha256sum --ignore-missing -c syver_0.24.0_SHA256SUMS   # saved under another name
sha256sum: syver_0.24.0_SHA256SUMS: no file was verified
$ sha256sum --ignore-missing -c syver_0.24.0_SHA256SUMS   # download cut short
syver-linux-amd64-fips: FAILED
sha256sum: WARNING: 1 computed checksum did NOT match
sha256sum: syver_0.24.0_SHA256SUMS: no file was verified
```
