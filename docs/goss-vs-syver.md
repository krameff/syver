# goss vs Syver

Syver is the renamed continuation of the `krameff/goss` fork of
[`goss-org/goss`](https://github.com/goss-org/goss). **The product renamed; the file
format did not.** Existing gossfiles, env vars, wrapper scripts and CI pipelines keep
working. The breaking changes are limited to things that referenced the product by
name, and are listed first.

Syver is not a tracking fork. Its changes are driven by client requirements rather
than by following `goss-org/goss`, so the gap between the two grows over time and
release-for-release parity with upstream is not a goal. What *is* deliberately held
stable is the file format: the tables below exist so you can tell which of the two
you are dealing with in any given case.

This page is the one place for moving to Syver from goss: what breaks, what does
not, and the steps for [`krameff/goss` v0.6.0](#upgrading-from-krameffgoss-v060)
and for [upstream `goss-org/goss`](#coming-from-goss-orggoss). Spec files need no
conversion, because the format did not change.

---

## Breaking changes

Specs keep working, with three exceptions: a spec holding a second YAML
document after a `---`, which goss ignores, is refused; a `package:` check on a
host where no package manager is detected fails instead of reading as not
installed; and a `package:` check on a Mac with Homebrew reads Homebrew (first
three rows). Almost everything
else that breaks is something that referenced the product by name; the exception is the Go library API,
which changed to carry a `context.Context` and a service's masked state (last
three rows).

| What | goss | Syver | Affects you if |
| --- | --- | --- | --- |
| A spec with a second YAML document after a `---` | Only the first document is read; the rest is ignored without a warning | Refused, naming the file and line; Syver 0.23.0 or later | Your spec has a `---` between two sets of checks. See [one YAML document per file](gossfile.md#one-yaml-document-per-file) |
| `package:` on a host where no package manager is detected | Every package reads as not installed, so `installed: false` passes without checking anything | Every `package:` check fails, saying no package manager was detected; Syver 0.24.0 or later | You run `package:` checks on a Linux host where Syver recognises no supported distribution and finds none of rpm, dpkg, apk or pacman, or on a Mac without Homebrew. See [when no package manager is detected](package-versions.md#when-no-package-manager-is-detected) |
| `package:` on macOS | Every package reads as not installed | Checks Homebrew's formulae and casks; Syver 0.24.0 or later | You run `package:` checks on a Mac with Homebrew. See [Homebrew (macOS)](package-versions.md#homebrew-macos) |
| Binary name | `goss` | `syver` | Anything shells out to `goss` by name. `install.sh` no longer puts a `goss` on your `PATH` |
| Outbound `User-Agent` on `http` checks | `goss/<version>` | `syver/<version>` | You assert on the User-Agent server-side |
| Checksum file | `goss_<ver>_SHA256SUMS` | `syver_<ver>_SHA256SUMS` | You verify release checksums by filename |
| Container image | `ghcr.io/krameff/goss` | `ghcr.io/krameff/syver` | You pull the image |
| Go module path | `github.com/krameff/goss` | `github.com/krameff/syver` | You import this as a library, not as a CLI |
| `Resource` interface | `Validate(sys)` | `Validate(ctx, sys)` | You implement your own resource type against the library |
| Library entry points | `Validate(c)`, `ValidateResults(c)`, `ValidateConfig(c, cfg)`, `Serve(c)` | same, each taking `ctx` first | You call these directly instead of using the CLI |
| `system.Service` interface | no `Masked()` | gains `Masked() (bool, error)` | You implement your own service backend; return `system.ErrServiceMaskedUnsupported` where masking has no meaning |

Release binaries are published under the syver name only. The goss-named
binaries were last published with v0.9.1, so a `goss-<os>-<arch>` download URL
does not exist for any later release.

For the binary-name break specifically, the fix is one line:

```bash
sudo ln -s "$(command -v syver)" /usr/local/bin/goss
```

See [Upgrading from krameff/goss v0.6.0](#upgrading-from-krameffgoss-v060) for the
full upgrade path.

---

## Nothing to change

These are the compatibility guarantees. If your setup relies on any of them, it
keeps working. How long they last is set out in the
[compatibility policy](#compatibility-policy) below.

| What | Still true in Syver | Notes |
| --- | --- | --- |
| Config file key | `gossfile:` | Still canonical, still what gets written |
| `goss.yaml` / `goss.yml` filenames | Accepted | Probed alongside the syver names |
| `GOSS_*` environment variables | All 16 still honoured | New variables get a `SYVER_*` name only |
| `--gossfile` / `-g` flag | Still accepted | Demoted to an alias, not removed |
| `dgoss` / `dcgoss` / `kgoss` wrappers | Still shipped and working | Print a one-line notice naming the syver script |
| JUnit suite name | `goss` | Deliberately unchanged |
| Nagios output prefix | `GOSS OK` / `GOSS CRITICAL` | Deliberately unchanged |
| `goss_tests_*` Prometheus metrics | Still emitted | Syver metrics emit alongside, not instead |
| `application/vnd.goss-*` Accept headers | Still accepted | No vendor header still yields `vnd.goss-` |
| gossfile syntax, resource types, matchers | Unchanged | No spec rewrite needed, unless a spec holds a second YAML document, or checks packages on a host with no package manager (see Breaking changes) |

### Compatibility policy

Syver keeps the goss names working, and there are no current plans to remove
them: the `gossfile:` key, `goss.yaml` files, the `GOSS_*` environment
variables, `--gossfile`, the `goss_tests_*` metrics, the `vnd.goss-` media types
and the `dgoss`, `dcgoss` and `kgoss` scripts.

They are maintained for compatibility but no longer extended. New features
arrive under the syver names only: for example, `SYVER_TEMP_DIR`,
`SYVER_TLS_CERT` and `SYVER_TLS_KEY` have no `GOSS_*` equivalent, and
`sbxsyver` has no goss-named copy. If removal is ever planned,
it will be announced in the changelog at least one minor release beforehand.

---

## Upgrading from krameff/goss v0.6.0

If you are already on the `krameff/goss` fork, this is the rename. Your gossfiles
need no changes, unless one holds a second YAML document (see Breaking
changes). What changes is the product's own name.

| If you | Do this |
| --- | --- |
| Invoke `goss` by name in scripts or CI | Call `syver`, or symlink it (below) |
| Use the community integrations | Symlink, see below |
| Pull the container image | Use `ghcr.io/krameff/syver` |
| Import this as a Go library | Update the path to `github.com/krameff/syver`, and pass a `context.Context` (see [Breaking changes](#breaking-changes)) |
| Verify release checksums by filename | It is now `syver_<version>_SHA256SUMS` |
| Nothing above | Nothing. Install the new binary and carry on |

The third-party integrations listed on the [documentation home page](index.md#community-contributions) (`goss-ansible`,
`kitchen-goss`, `packer-provisioner-goss` and the rest) all invoke a binary
named `goss`, and `install.sh` installs `syver`, `dsyver` and `dgoss` but no
`goss`. One symlink covers all of them:

```bash
sudo ln -s "$(command -v syver)" /usr/local/bin/goss
```

Everything in [Nothing to change](#nothing-to-change) carries over as it is.

### Verifying releases

Upstream `goss-org/goss` publishes no signatures. This fork GPG-signs its
release checksums and, from 0.24.0, also signs them with ML-DSA.

Releases 0.7.0 to 0.23.0 are signed with `krameff-syver-key.asc`, fingerprint
`CD218D529C95DC65A71F18D84C9E5095CABE5092`, in `.sig` files. From 0.20.0 each
release is also signed with the RSA-4096 key `krameff-syver-key-rsa.asc`
(`AC1C7F6FEC28F09F8DCF352DDBEADDD13E62F866`), in `.rsa.sig` files, which also
work where gpg runs in FIPS mode. Releases after 0.23.0 have no `.sig` file.
From 0.24.0 they also carry a post-quantum `.mldsa.sig`, checked with OpenSSL
3.5 or later. If you imported the earlier
`krameff-goss-key.asc` from a 0.6.0 release, import the new one as well: the
old key will not verify 0.7.0 artifacts. See
[Verifying release signatures](installation.md#verifying-release-signatures).

---

## Coming from goss-org/goss

Syntax, resource types, matchers and CLI flags carry over, so a gossfile that
worked under upstream goss works here. Change where you get the binary, and the
names in [Breaking changes](#breaking-changes) if you used any of them:

| If you | Change to |
| --- | --- |
| Install manually or by script | The [`krameff/syver` releases page](https://github.com/krameff/syver/releases) and this repo's [`install.sh`](https://github.com/krameff/syver/blob/main/install.sh). See [Installation](installation.md) |
| Use the container image | `ghcr.io/krameff/syver`, replacing the `aelsabbahy` or `goss-org` image |
| Import it as a Go library | `github.com/krameff/syver` |

None of the following are required. Leave them out and nothing changes.

| Addition | What it does |
| --- | --- |
| [discovery](gossfile.md#discovery) | Runs lightweight checks before the main suite and feeds results into templates |
| [`depends-on`](gossfile.md#test-dependencies) | Declares test prerequisites, so dependents are skipped rather than failed |
| [`process.status`](gossfile.md#process) | Catches zombie processes |
| [`process.user`](gossfile.md#process) | Catches something running as root that shouldn't be |
| [`port.pid`](gossfile.md#port) | Identifies which process owns a listening socket |
| [`skip-reason`](gossfile.md#skipping-tests) | Says why a `skip: true` resource was skipped, shown on each of its skipped results |
| [`service.masked`](gossfile.md#service) | Tells a masked systemd unit apart from a disabled one, which `enabled: false` cannot do |
| [`glob`](gossfile.md#glob) template function | Ranges over the files matching a pattern, as requested in [goss-org/goss#1141](https://github.com/goss-org/goss/issues/1141) |
| [`hostname`](gossfile.md#hostname) template function | The host's validated name, for checks that differ from host to host only by name |
| [Host identity](host-identity.md) | `json`, `structured` and `junit` output say which host and run they came from, with `--host-id` and `--label` to set an id and labels |
| JUnit [`<properties>`](cli.md#validate) | A resource's `meta:` is carried on each of its JUnit test cases |
| [`serve` over HTTPS](cli.md#serve) | `--tls-cert` and `--tls-key` serve the health endpoint and `/metrics` over HTTPS, following the proposal in [goss-org/goss#1160](https://github.com/goss-org/goss/pull/1160) |
| [FIPS 140-3](fips.md) | `syver --version` reports whether the binary was built with a frozen Go Cryptographic Module and whether it is running in FIPS 140-3 mode, and releases publish `-fips` binaries built with a validated module; goss has neither |

Process and port lookups moved from two unmaintained libraries
(`goss-org/go-ps` and `goss-org/GOnetstat`) to the maintained `gopsutil`. Specs
and output are unchanged.

---

## Behaviour differences

One thing Syver does that goss does not: **Ctrl-C stops work in progress.** goss
mints a fresh `context.Background()` inside each check, so interrupting a run
leaves any command it had already started to run to completion, orphaned. Syver
threads the signal handler's context all the way down to `exec`, so the child is
killed with the parent. An interrupted `validate` or `render` exits 130
(SIGINT) or 143 (SIGTERM), the status a shell reports for goss, which the
signal kills.
`syver serve` shuts down in an orderly way on SIGTERM rather than being killed
mid-request, and exits 0. A second signal terminates the process, so nothing
becomes unkillable, unless SIGINT was ignored when syver started, as for a
background job; SIGTERM still works there.

This is a difference, not a compatibility break: no spec file behaves differently,
and a run that is allowed to finish produces identical results either way.

Another: **a top-level key syver doesn't recognise now gets a warning.** goss
(and syver before this) silently dropped the whole block under an unknown
top-level key -- a typo'd resource name, most often -- and validated the rest
of the file as if it had never been written, still exiting 0. A spec that
silently skips a block you thought was being checked is worse than one that
fails, so syver now logs a `[WARN]` naming the file, the line, and (if it's
close to a real key) a suggested fix. See
[Unknown top-level keys](gossfile.md#unknown-top-level-keys) for the details,
including the two patterns -- an `x-`-prefixed key, and a YAML anchor carrier
-- that are deliberately exempt and never warn. This is worth checking if
you're migrating a large gossfile collection: a key that validated clean
under goss may turn out to have been ignored the whole time. A file can go
further and declare `syver-version: 0.20.0`, which makes an unknown top-level
key an error and names the oldest Syver release the file needs; goss ignores
that key. See
[Making unknown keys an error](gossfile.md#making-unknown-keys-an-error).

A third: **a skipped result says why.** goss reports a skip as `skipped` and
nothing more. Syver appends the reason whenever there is one: the
`skip-reason:` you wrote, `dependency "<ref>" failed` for a `depends-on` skip,
or `<attr> did not pass` for a check skipped after the resource's first check
failed. In documentation, rspecish and TAP the line ends in
` (<reason>)`; json and structured carry a `skip-reason` field, and JUnit puts
it in the `<skipped>` element's `message`. Passing and failing results are
unchanged in every format, and a skip with no reason looks exactly as it does
under goss. If anything you run matches a line ending exactly in `: skipped`,
update it. See [Skipping tests](gossfile.md#skipping-tests).

A fourth: **a text pattern keeps its leading `/`.** goss strips every leading
`/`, `\` and `!` from a pattern that is not a regex, so `"/tmp"` matches a line
containing `tmpfs` and `"!/tmp"` fails on it. It also strips the slash from the
`\/...` lines `goss add command` writes, so those check less than they say.
Syver drops only the `!` that inverts a pattern and one escaping backslash, so
`"/tmp"` means `/tmp` and `"\\!foo"` means `!foo`. Regex patterns are
unchanged. A check that passed only because its slash was ignored will now
fail. See [io.Readers](gossfile.md#ioreaders).

A fifth: **an unknown port network is an error.** goss records listeners only
under `tcp`, `tcp6`, `udp` and `udp6`, so a port such as `tpc:22` or `tcp4:80`
is never found: `listening: false` passes without checking anything, and
`listening: true` fails without saying why. Syver accepts `tcp4` and `udp4` as
other names for `tcp` and `udp`, which goss already reads as IPv4 only, and
fails any other network with an error naming the valid ones. See
[port](gossfile.md#port).

A sixth: **on Linux, an IPv6 listener that accepts IPv4 counts for `tcp:` and
`udp:`.** Many servers listening on `0.0.0.0` or on a bare port open one
socket on `[::]` that also accepts IPv4. goss reads only the IPv4 table for
`tcp:N`, so for such a service `tcp:N listening: false` passes even though
IPv4 clients can connect, and `tcp:N listening: true` fails. Syver counts that
socket for `tcp:N` / `udp:N` with `ip` `0.0.0.0`, and still reports it under
`tcp6:N` / `udp6:N`. A socket on an IPv4-mapped address, such as
`[::ffff:127.0.0.1]`, accepts IPv4 only; Syver counts it for `tcp:N` /
`udp:N` with its IPv4 address and still lists it under `tcp6:N` / `udp6:N`.
A `tcp:N listening: false` written against such a service, including one
`goss add port` wrote, now fails: write `listening: true`, or bind it to an
IPv6 address, or open it IPv6-only (`IPV6_V6ONLY`), if it must not accept
IPv4. A socket on
`[::]` that accepts IPv6 only is not counted. See [port](gossfile.md#port).

## Product identity

| Item | goss | Syver |
| --- | --- | --- |
| Binary name | `goss` | `syver` |
| Go module path | `github.com/krameff/goss` | `github.com/krameff/syver` |
| Repository | `github.com/krameff/goss` | `github.com/krameff/syver` |
| Container image | `ghcr.io/krameff/goss` | `ghcr.io/krameff/syver` |
| Release artifacts | `goss-<os>-<arch>` | `syver-<os>-<arch>`; the goss names were last published with v0.9.1 |
| Checksum file | `goss_<ver>_SHA256SUMS` | `syver_<ver>_SHA256SUMS`, no legacy twin |
| Container volume | `/goss` | `/syver`, and `/goss` is still declared |

---

## Config files

| Behaviour | goss | Syver |
| --- | --- | --- |
| Canonical key written on save | `gossfile:` | `gossfile:`, unchanged |
| Accepted input key | `gossfile:` | `gossfile:` or `syverfile:` |
| Is `syverfile:` ever written out? | n/a | No, input alias only, folded in at decode |
| Both keys present in one file | n/a | `gossfile:` wins, logs one `WARN` |
| Spec filenames probed | `goss.yaml`, `goss.yml` | `syver.yaml`, `syver.yml`, `goss.yaml`, `goss.yml` |
| Where `add` writes | The gossfile | Whichever file the read resolved to |
| Unrecognised top-level key (typo, or a key syver doesn't know) | Silently ignored -- the block is dropped and the run still exits 0 | Still ignored, but now logs a `WARN` naming the file, line, and a suggestion if one is close |
| `syver-version:` top-level key | Ignored | Names the oldest Syver release the file needs, and makes an unknown top-level key in it, or in any file it includes, an error |
| A `{{` that `add` or `autoadd` records from the host | Written as is, so it runs as a template the next time the spec is read | Written as `` {{`{{`}} ``, which renders back to `{{`; Syver 0.23.0 or later |
| `pkg-baseline:` top-level key | Silently ignored | Checks that a Linux host has exactly a recorded set of installed packages. Syver 0.9.2 to 0.16.1 warn that it is unknown and skip it |
| `version-constraint:` matcher | `unknown matcher` | Orders a `package:` check's versions the way the host's package manager does; Syver 0.24.0 or later |

---

## CLI

| Item | goss | Syver |
| --- | --- | --- |
| Primary spec-file flag | `--gossfile` | `--syverfile`, with `--gossfile` and `-g` as aliases |
| Default spec path | Static `./goss.yaml` | Resolved dynamically across all four names |
| Nested add subcommand | `add goss` | `add syver`, and `add goss` still works |
| `add pkg-baseline` | n/a | Records every installed package on a Linux host; Syver 0.20.0 or later |
| `serve --tls-cert`, `--tls-key` | n/a | Serve over HTTPS; Syver 0.21.0 or later |
| `--package brew` | n/a | Homebrew on macOS; Syver 0.24.0 or later. A usage error on any other OS |
| `validate`, `serve` `--host-id`, `--label` | n/a | Set the id and labels in the [host block](host-identity.md); Syver 0.24.0 or later |
| Usage errors (unknown flag or command, bad value) | Exit 1, or 3 for an unknown command; full help on stdout | Exit 2; the error and a pointer to `--help` on stderr, nothing on stdout; Syver 0.23.0 or later |
| `validate --retry-timeout` with a machine-readable format | Every attempt's result on stdout, with retry lines between them | Only the last attempt's result on stdout, one line per earlier attempt on stderr; Syver 0.23.0 or later |
| `validate` error under `json`, `structured`, `junit`, `tap`, `prometheus` or `silent` | `Error: ...` on stdout | On stderr, stdout holds only the result; Syver 0.23.0 or later |
| `--format nagios` exit code when the spec cannot be read, or `--retry-timeout` runs out | 78, or 3 | 3 (UNKNOWN), or 2 (CRITICAL); Syver 0.23.0 or later |
| Subcommands, flags and matchers not listed on this page | n/a | Identical |

---

## Environment variables

Every variable goss had is paired. `SYVER_*` takes priority when set to a non-empty
value; otherwise `GOSS_*` applies. An exported-but-empty `SYVER_*` is treated as
unset and never shadows a real `GOSS_*`. Variables new in Syver, such as
`SYVER_TLS_CERT`, `SYVER_TLS_KEY`, `SYVER_HOST_ID` and `SYVER_LABELS`, have a
`SYVER_*` name only.

| Item | goss | Syver |
| --- | --- | --- |
| Recognised prefixes | `GOSS_*` only | `SYVER_*` and `GOSS_*` |
| Precedence | n/a | `SYVER_*` first, `GOSS_*` fallback |
| Number paired | n/a | All 16, e.g. `_FILE`, `_VARS`, `_FMT`, `_LOGLEVEL`, `_SLEEP` |
| Wrapper script variables | `GOSS_*` only | Both, same precedence rule |
| `install.sh` variables | `GOSS_VER`, `GOSS_DST` | `SYVER_VER`, `SYVER_DST`, with the `GOSS_*` names still honoured |

---

## Wrapper scripts

| Item | goss | Syver |
| --- | --- | --- |
| Docker wrapper | `dgoss` | `dsyver`, with `dgoss` kept as a working shim |
| Compose wrapper | `dcgoss` | `dcsyver`, with `dcgoss` kept as a working shim |
| Kubernetes wrapper | `kgoss` | `ksyver`, with `kgoss` kept as a working shim |
| Binary discovery | `which goss` | `which syver`, falling back to `which goss` |
| Spec staged into container | `goss.yaml` | First of the four probed names that exists |

---

## Output and wire formats

| Format | goss | Syver |
| --- | --- | --- |
| Prometheus metric names | `goss_tests_*` | `goss_tests_*` and `syver_tests_*`, same labels and values |
| Accept header vendor prefix | `vnd.goss-` | Both prefixes accepted, the client's own is echoed back |
| Accept header absent | `vnd.goss-` | `vnd.goss-`, since no preference was expressed |
| `/metrics` endpoint | Served an empty registry, a bug | Serves the real metrics |
| `serve` over HTTPS | none | `--tls-cert` and `--tls-key` (environment `SYVER_TLS_*` only), TLS 1.2 or later |
| Skipped results | `skipped` | `skipped (<reason>)` when a reason exists, in documentation, rspecish, TAP, json and structured |
| JUnit | n/a | `<skipped>` carries the reason as `message`; a resource's `meta:` becomes `<properties>` on each test case |
| JSON, structured | n/a | A `skip-reason` field on skipped results |
| Nagios, Prometheus | n/a | Unchanged |
| Host and run blocks | none | `validate`'s `json` and `structured` output gain top-level `host` and `run` objects, and `junit` gains `syver.host.*` and `syver.run.*` suite properties and a `hostname` attribute; `-o exclude_host` leaves the host out. `serve` writes them only with `-o include_host`. Existing keys are unchanged; Syver 0.24.0 or later. See [Host identity](host-identity.md) |

---

## Test matrix

| Distro | goss | Syver |
| --- | --- | --- |
| CentOS 7 | Present | Removed, EOL and its systemd never activates services in a container |
| bullseye | Present | Removed, Debian 11 is EOL |
| almalinux10, alpine3, arch, jammy, rockylinux9 | Present | Unchanged |

---

## Keeping this page current

This page is a living record of the rename and should be updated in the same commit as
any change that alters it. Update it when you:

* add or remove a `SYVER_*` / `GOSS_*` variable pair
* change which spec filenames are probed, or which key is canonical
* rename or retire a wrapper script, flag, or subcommand alias
* change a metric name, media type, or output-format identifier
* drop a compatibility shim, moving a row out of *Nothing to change*

The *Nothing to change* table is the promise this project makes to existing goss users.
Moving a row out of it is a breaking change and belongs in the changelog, not just here.
