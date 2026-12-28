# Release History

A version-controlled record of every Syver release: what it was tagged, what
commit it points at, and what state the gate was in when it shipped.

This is deliberately **not** a second changelog. [CHANGELOG.md](CHANGELOG.md)
says what changed for users; this file says what was released, when, and from
where, so a version in the wild can always be traced back to a commit. Each
entry links to its changelog section rather than repeating it.

Newest first. Version numbers are continuous across the rename: this project
released as `krameff/goss` at v0.5.0 and v0.6.0, became Syver at v0.7.0, and
carried on counting rather than restarting at 1.0. A version number therefore
identifies one point in one history.

**Do not read those numbers as upstream's.** `goss-org/goss` at the time hadn't released
a v0.5.0 or v0.6.0 -- its versions run to v0.4.x. The v0.5.0 and v0.6.0 above
are this project's own, cut after the fork.

Releases are assembled on `devel` and merged to `main` at release time, so from
0.9.1 onward a release carries several branches rather than one.

Every tag from v0.7.0 onward is annotated and GPG-signed.

**The tag and the release artifacts are signed with different keys, and
confusing them makes a good signature look like a bad one.**

| What | Signed by | Key |
| --- | --- | --- |
| Git tags | the maintainer's own key | `5154CE6E4F8712D87B9C870DCC071079D4E84F77` |
| Release artifacts v0.7.0 to v0.23.0: `SHA256SUMS`, the SBOMs (`.sig`) | the project signing key, published as [`krameff-syver-key.asc`](krameff-syver-key.asc) | `CD218D529C95DC65A71F18D84C9E5095CABE5092` |
| Release artifacts from v0.20.0: `SHA256SUMS`, the SBOMs (`.rsa.sig`) | the project RSA-4096 key, which also works with FIPS-mode gpg, published as [`krameff-syver-key-rsa.asc`](krameff-syver-key-rsa.asc) | `AC1C7F6FEC28F09F8DCF352DDBEADDD13E62F866` |
| Release artifacts from v0.24.0: `SHA256SUMS`, the SBOMs (`.mldsa.sig`) | the project ML-DSA-87 key (FIPS 204, checked with OpenSSL 3.5+, not gpg), published as [`krameff-syver-key-mldsa.pem`](krameff-syver-key-mldsa.pem) | `73b1fd2efc6587bc4ce63bd1b452cd12277b0058b4b10950c9a598080943d954`, the SHA-256 of the key's DER encoding: `openssl pkey -pubin -in krameff-syver-key-mldsa.pem -outform DER` piped to `sha256sum` |

So importing an artifact key such as `krameff-syver-key-rsa.asc` and then
running `git verify-tag` will report that it has no public key for the
signature. That is expected, not a problem with the tag. Verify the tag with
the maintainer key:

```sh
git verify-tag v0.23.0                     # maintainer key
```

Verify the release artifacts with the key the table names for each signature
file, as
[Verifying release signatures](docs/installation.md#verifying-release-signatures)
shows.

This line previously read "signed with the same key", which had no antecedent
and invited exactly that mistake.

"Released" is the date the tag object was created, which is not always the
commit date: v0.7.0 was committed on 2026-08-18 and tagged on 2026-08-20.
v0.6.0 has no tag in this repository and uses the date its changelog entry
records.

## Re-cut tags

Five tags were deleted and re-created after first being pushed: `v0.9.1`,
`v0.10.0`, `v0.11.0`, `v0.11.1` and `v0.12.0`. Each was re-created on the same
commit, so the released contents are unchanged.

**If you fetched one of those tags before it was re-cut, your copy is stale and
git will not correct it on its own.** Run `git fetch --tags --force`. Released
artifacts and signatures always correspond to the tag as it now stands.

## Contents

* [v0.25.0 - macOS checks no longer pass unchecked, port works on Windows](#v0250---macos-checks-no-longer-pass-unchecked-port-works-on-windows)
* [v0.24.0 - Signing, FIPS builds, host identity and package versions](#v0240---signing-fips-builds-host-identity-and-package-versions)
* [v0.23.0 - Correctness fixes, clean output streams and safe add output](#v0230---correctness-fixes-clean-output-streams-and-safe-add-output)
* [v0.22.0 - FIPS 140-3 mode reporting, IPv4 listeners and regex warnings](#v0220---fips-140-3-mode-reporting-ipv4-listeners-and-regex-warnings)
* [v0.21.0 - Serve over HTTPS, discovery under render and serve](#v0210---serve-over-https-discovery-under-render-and-serve)
* [v0.20.0 - Package baselines and syver-version](#v0200---package-baselines-and-syver-version)
* [v0.16.1 - Text patterns and port networks](#v0161---text-patterns-and-port-networks)
* [v0.16.0 - Skip reasons, masked services and glob](#v0160---skip-reasons-masked-services-and-glob)
* [v0.15.3 - Fixes](#v0153---fixes)
* [v0.15.2 - Go 1.27.3 security update](#v0152---go-1273-security-update)
* [v0.15.1 - Fixes](#v0151---fixes)
* [v0.15.0 - Agent sandbox profiles and sbxsyver](#v0150---agent-sandbox-profiles-and-sbxsyver)
* [v0.14.0 - Syver-named variables in the Docker wrappers](#v0140---syver-named-variables-in-the-docker-wrappers)
* [v0.13.0 - File owners and services on Windows](#v0130---file-owners-and-services-on-windows)
* [v0.12.2 - Mount support on Windows](#v0122---mount-support-on-windows)
* [v0.12.1 - Quieter serve logs and nerdctl support](#v0121---quieter-serve-logs-and-nerdctl-support)
* [v0.12.0 - Windows registry grammar and process trees](#v0120---windows-registry-grammar-and-process-trees)
* [v0.11.2 - Signed SBOMs and a patched base image](#v0112---signed-sboms-and-a-patched-base-image)
* [v0.11.1 - Documentation site corrections](#v0111---documentation-site-corrections)
* [v0.11.0 - Windows: stop returning confident wrong answers](#v0110---windows-stop-returning-confident-wrong-answers)
* [v0.10.0 - Templating moved from sprig to sprout](#v0100---templating-moved-from-sprig-to-sprout)
* [v0.9.4 - Housekeeping](#v094---housekeeping)
* [v0.9.3 - Dependency maintenance](#v093---dependency-maintenance)
* [v0.9.2 - Timeout reporting, unknown key warnings and release plumbing](#v092---timeout-reporting-unknown-key-warnings-and-release-plumbing)
* [v0.9.1 - Correctness fixes and CI gating](#v091---correctness-fixes-and-ci-gating)
* [v0.9.0 - Correctness and shutdown fixes](#v090---correctness-and-shutdown-fixes)
* [v0.8.0 - Registry-driven dispatch](#v080---registry-driven-dispatch)
* [v0.7.0 - Rename to Syver](#v070---rename-to-syver)
* [v0.6.0 - Upstream baseline (krameff/goss)](#v060---upstream-baseline-krameffgoss)
* [Lineage](#lineage)

---

## v0.25.0 - macOS checks no longer pass unchecked, port works on Windows

| Field | Value |
| --- | --- |
| Released | pending |
| Tag | pending |
| Commit | pending |
| Base | krameff/goss v0.6.0 |
| Integration branch | `devel`, in this merge order: `feature/macos-parity-wave1` (PR #212), `fix/windows-account-kind` (PR #213), a Dependabot update of the CodeQL action (PR #211), then `chore/goreleaser-2.20.5` (PR #214) |
| Scope | 18 commits (excluding merges), 129 files, +5448 / -495, measured at `devel` `1492f66` against `v0.24.0` |
| Changelog | [0.25.0](CHANGELOG.md#0250-based-on-krameffgoss-v060---macos-checks-no-longer-pass-unchecked-port-works-on-windows) |

A minor release of fixes, with no new spec syntax. On macOS, `service:` and
`mount:` `opts` and `vfs-opts`, which Syver cannot read there yet, now fail
with an error saying so instead of passing, and `kernel-param:` and `port:`
say plainly that they are not supported. `user:` `shell` and `groups`, and
long-named processes of other users, now read correctly there. On Windows, `port:` works for the first time, read from
the same tables as `netstat`; where a `tcp6:` or `udp6:` answer depends on a
fact Windows does not report, the check fails with "unable to confirm". A
name of the other account kind reads as absent under `user:` and `group:`,
and `syver autoadd` no longer stops at a process or account name. On every
platform, `mount:` `exists: false` passes on a path that is not a mount point.
The set of published binaries is unchanged.

**Suites run on 2026-12-22**, on go-builder, on `devel` at `bd187f9` with no
local changes (the same code as `devel` at `1492f66`, which differs only in
workflow files, `actions.lock` and one changelog line), under go1.27.5: every stage of the host gate, including the
Windows unit tests on a Windows Server 2025 guest. 3336 tests passed, none
failed; 3341 passed under `GODEBUG=fips140=only` and 3337 in the FIPS module
build. Against goldens captured from the v0.24.0 tag, 29 files differ, each a
render of an integration fixture this release changed. One integration
target, arch, failed because its test container's services did not start in
time; it passed when re-run on the same tree, as did the Linux serve tests
that its failure had skipped. The vulnerability scan, govulncheck for linux,
windows and darwin plus trivy in strict mode, found nothing on `bd187f9`.
Every check on PR #213, whose merge is `bd187f9`, was green, including the
per-distro integration tests, `macos-latest` and `windows-latest`. Windows
`port:` was also checked by hand against `netstat` on Windows 11 and Windows
Server 2025, as an administrator and as a standard user, and the mount fix on
Linux, Windows and both Apple silicon and Intel Macs. The CodeQL action update
(PR #211) changes only a CI workflow and has no changelog line; nothing
released depends on it.

---

## v0.24.0 - Signing, FIPS builds, host identity and package versions

| Field | Value |
| --- | --- |
| Released | 2026-12-18 |
| Tag | `v0.24.0`, annotated and signed with the MAINTAINER key `5154CE6E...D4E84F77`. Artifacts are signed with the PROJECT keys `AC1C7F6F...3E62F866` (`.rsa.sig`) and ML-DSA-87 (`.mldsa.sig`, [`krameff-syver-key-mldsa.pem`](krameff-syver-key-mldsa.pem)) |
| Commit | `f9f39e1`, the `devel` -> `main` merge commit from PR #210 |
| Base | krameff/goss v0.6.0 |
| Integration branch | `devel`, in this merge order: `docs/0.23.0-shipped` (PR #197), `fix/rpm-vercmp-evr` (PR #198), `feature/fips-build` (PR #199), `feature/package-version-constraint` (PR #200), `feature/package-brew` (PR #201), `fix/install-signal-test` (PR #202), a Dependabot update (PR #191), `feature/host-identity-output` (PR #203), `fix/documentation-empty-group` (PR #204), `feature/pqc-release-signing` (PR #205), `docs/changelog-image-busybox` (PR #206), `docs/fips-mldsa-a9` (PR #207), `chore/deps-2026-12-17` (PR #208), then `fix/host-id-fallback` (PR #209) |
| Scope | 26 commits (excluding merges), 199 files, +20884 / -502, measured at `devel` `d924d05` against `v0.23.0` |
| Changelog | [0.24.0](CHANGELOG.md#0240-based-on-krameffgoss-v060---signing-fips-builds-host-identity-and-package-versions) |

A minor release. New spec syntax: `version-constraint:` under `package:`
`versions:`, ordered by the host's package manager, and the `{{ hostname }}`
template function. `pkg-baseline` orders package versions correctly on every
rpm. FIPS 140-3 builds are published for linux/amd64, linux/arm64 and
windows/amd64, built with the Go Cryptographic Module v1.26.0. `package:`
works on macOS through Homebrew. The json, structured and junit outputs say
which host and run they came from. Release signing adds an ML-DSA-87
signature (`.mldsa.sig`) beside the RSA one and drops the Ed25519 `.sig`, so
this is the first release without it. Built with Go 1.27.5.

**Suites run on 2026-12-18**, on go-builder, on `devel` at `d924d05` with no
local changes, whose tree is identical to the tag commit `f9f39e1`, under
go1.27.5: every stage of the host gate, including the Windows unit tests on a
Windows Server 2025 guest. 3242 tests passed, none failed; 3247 passed under
`GODEBUG=fips140=only` and 3243 in the FIPS module build. Against goldens
captured from the v0.23.0 tree, 52 files differ, each from an intended change
(14 from the host and run block, 38 from package versions). The Windows unit
tests hit one known timing flake, which passed on a re-run of the same tree.
The vulnerability scan, govulncheck for linux, windows and darwin plus trivy
in strict mode, found nothing on `d924d05`. Every check on PR #210 was green.

**Audit content compared against v0.23.0** on 2026-12-18, with the tag
commit, over every Linux ansible-lockdown `-Audit` repository, run as root: in
the 19 audits that load, every check gave the same result once
RHEL9-STIG-Audit's three whole-host `command:` checks were re-run (they
reflect host state). RHEL8-STIG-Audit still fails on its own content, the same
way under 0.23.0. Windows11-CIS-Audit, at `27e1742`, on a Windows 11 host:
1391 checks, every one the same as under 0.23.0.

**Verified after the push** (recorded 2026-12-22, against the published
release). The tag is an annotated tag object on `f9f39e1` with a good
signature from the maintainer key; it was created through the `v*` ruleset
with the maintainer's bypass, and the release is immutable, with 59 assets.
The goldens were captured from the tag tree as the new baseline (362 files).
With the RSA key imported alone into an empty keyring, the checksum file and
all ten SBOMs verify through `.rsa.sig`, and each also verifies through
`.mldsa.sig` with the ML-DSA key under OpenSSL 3.5. Both key files in the
release assets are byte-identical to the ones in the tag, and neither the
Ed25519 key nor a bare `.sig` is attached.

---

## v0.23.0 - Correctness fixes, clean output streams and safe add output

| Field | Value |
| --- | --- |
| Released | 2026-12-14 |
| Tag | `v0.23.0`, annotated and signed with the MAINTAINER key `5154CE6E...D4E84F77`. Artifacts are signed with the PROJECT keys `CD218D52...CABE5092` (`.sig`, for the last time) and `AC1C7F6F...3E62F866` (`.rsa.sig`) |
| Commit | `2b04233`, the `devel` -> `main` merge commit from PR #196 |
| Base | krameff/goss v0.6.0 |
| Integration branch | `devel`, in this merge order: four Dependabot updates (PRs #170 to #173), `docs/0.22.0-shipped` (PR #174), `fix/resource-correctness` (PR #175), `fix/dns-test-windows-clock` (PR #176), `fix/user-group-nss` (PR #177), `docs/readme-visibility` (PR #178), `fix/output-and-cli` (PR #179), `fix/install-and-test-gaps` (PR #180), `fix/signed-wrappers` (PR #181), `fix/cli-streams-exit-codes` (PR #182), `deps/gjson-dns-gopsutil` (PR #183), `fix/process-snapshot-race` (PR #184), `fix/release-signing-hardening` (PR #185), `fix/macos-sigint-rekill` (PR #186), `fix/sigint-review-followups` (PR #187), `deps/go1.27.5` (PR #193), `docs/ed25519-sig-notice` (PR #194), then `fix/dcsyver-validate-directly` (PR #195) |
| Scope | 26 commits (excluding merges), 145 files, +12846 / -752, measured at `devel` `c57f18a` against `v0.22.0` |
| Changelog | [0.23.0](CHANGELOG.md#0230-based-on-krameffgoss-v060---fixes) |

A minor release of fixes, with no new spec syntax, including a security
fix ([GHSA-xmvc-vh2g-7q28](https://github.com/krameff/syver/security/advisories/GHSA-xmvc-vh2g-7q28)): `syver add` and
`syver autoadd` now write a `{{` recorded from the host as `` {{`{{`}} ``,
so host data can no longer run as a template when the spec is next read,
and a spec holding a second YAML document is refused instead of having the
rest ignored. `dcsyver` and `dcgoss` validate the spec file directly, as
`dsyver` does; `install.sh` does not install them, so replace them by hand.
The CLI keeps stdout for the result alone under every machine-readable
format, usage errors exit 2, an interrupt exits 130 or 143, and `nagios`
reports UNKNOWN when the spec cannot be read. `install.sh` checks the
release signature and the wrapper scripts, which the signed checksum file
now lists. `addr`, `dns`, `service`, `user`, `group`, `process` and the
`json` and `structured` outputs each get correctness fixes listed in the
changelog. Built with Go 1.27.5, a security release. This is the last
release signed with the Ed25519 key; releases are immutable on GitHub from
this one on. The set of published binaries is unchanged.

**Suites run on 2026-12-13**, on go-builder, on the release tree
(`fix/dcsyver-validate-directly` with `devel` at `806d10e` merged, plus the
release docs; the same code as `devel` at `c57f18a`, which differs only in
`.md` and `docs/` files), under go1.27.5: Linux unit tests under `-race`,
`make check`, golangci-lint for linux, windows and darwin, coverage,
yamllint, `mkdocs --strict`, the trivy suppression check, the schema check,
a second test pass under `GODEBUG=fips140=only`, `make build`, the 64-bit
integration tests, the dcsyver end-to-end test, and the Windows unit tests
(`make test`) on a Windows Server 2025 guest. 2450 tests passed, none
failed; 2453 passed in the FIPS-only pass. Against goldens captured from the
v0.22.0 tree, 54 files differ, each from an intended change: the FEAT-028
and FEAT-030 output and exit-code changes, one error line number moved by a
`docs/schema.yaml` edit, and the new dcsyver check. The vulnerability scan,
govulncheck for linux, windows and darwin plus trivy in strict mode, found
nothing on `daa7b8f`, and the one trivy suppression still has no fixed
version. Every check on PR #195, whose tree is identical to `devel` at
`c57f18a`, was green, including the per-distro integration tests,
`macos-latest` and `windows-latest`.

**Audit content compared against v0.22.0** on 2026-12-12, on the release
tree (`fix/dcsyver-validate-directly` with `devel` at `f0eaf2b` merged), over
every Linux ansible-lockdown `-Audit` repository, run as root as in
production. In the 19 audits that load, every check gave the same result.
Two RHEL9-STIG-Audit checks that walk the whole disk (`pkg_crypto_hash`,
`stickybit_public_dirs`) differed on the first run and matched on a rerun,
so they reflect host state, not Syver. UBUNTU24-CIS-Audit now loads, 1042
checks. RHEL8-STIG-Audit still fails on its own content (a variable missing
from `vars/`), the same way under 0.22.0. One repository has no spec yet.
Windows11-CIS-Audit, at `27e1742`, on a Windows 11 host: 1391 checks, every
one the same as under 0.22.0. RHEL7, UBUNTU18 and AMAZON2 audits are end of
life and are not part of the comparison.

**Verified after the push**, against the published release rather than the
build log. The tag is an annotated tag object on `2b04233` with a good
signature from the maintainer key, and its tree is identical to `devel` at
`c57f18a`. The tag was created through the `v*` ruleset with the
maintainer's bypass, and the release is immutable. The goldens were captured
from the tag tree as the new baseline (324 files). The release carries 47
assets, the same names as 0.22.0. With each project key imported alone into
an empty keyring, the checksum file and all seven SBOMs verify against the
Ed25519 key through `.sig` and against the RSA key through `.rsa.sig`;
neither signature verifies with the other key. Both key files in the
release assets are byte-identical to the ones in the tag, and every file the
checksum file lists matches it, including the wrapper scripts, which are
byte-identical to the ones in the tag. `syver-linux-amd64` shows go1.27.5,
revision `2b04233`, an unmodified tree, `tidwall/gjson` 1.21.3 and
`golang.org/x/net` 0.64.0, and reports `syver version 0.23.0` with
`fips140: mode=off module=none`. `ghcr.io/krameff/syver:v0.23.0` and
`:latest` are both for linux/amd64 and linux/arm64, annotated with revision
`2b04233` and version `0.23.0`.

---

## v0.22.0 - FIPS 140-3 mode reporting, IPv4 listeners and regex warnings

| Field | Value |
| --- | --- |
| Released | 2026-11-27 |
| Tag | `v0.22.0`, annotated and signed with the MAINTAINER key `5154CE6E...D4E84F77`. Artifacts are signed with the PROJECT keys `CD218D52...CABE5092` (`.sig`) and `AC1C7F6F...3E62F866` (`.rsa.sig`) |
| Commit | `0d9d95a`, the `devel` -> `main` merge commit from PR #169 |
| Base | krameff/goss v0.6.0 |
| Integration branch | `devel`, in this merge order: the 0.21.0 release record (PR #155), `feature/fips-state` (PR #156), `feature/port-dual-stack` (PR #157), `fix/port-host-proc-windows` (PR #158), `deps/gjson-1.20.6` (PR #159), `fix/dcsyver-leaves-container` (PR #160), `feature/port-mapped-ipv4` (PR #161), `feature/unterminated-regex-warning` (PR #162), `docs/readme-refresh` (PR #163), `docs/0.22.0` (PR #164), `fix/procmap-error` (PR #165), `deps/sergi-go-diff` (PR #166), `deps/trivy-gjson` (PR #167), then `docs/0.22.0-gate` |
| Scope | 15 commits (excluding merges), 56 files, +4719 / -506, measured at `devel` `9531290` against `v0.21.0`, before `docs/0.22.0-gate` |
| Changelog | [0.22.0](CHANGELOG.md#0220-based-on-krameffgoss-v060---fips-140-3-mode-reporting-ipv4-listeners-and-regex-warnings) |

A minor release with no new spec syntax: `docs/schema.yaml` changes only
in two descriptions. `syver --version` prints a third line reporting the
FIPS 140-3 mode and module, and `--version` now works on binaries built with
`go build` or `go install`. Under `GODEBUG=fips140=only`, `md5:` and the md5,
sha1 and DSA template functions fail with an error instead of a panic or an
empty value. On Linux, `port:` counts IPv6 sockets that accept IPv4, both
dual-stack sockets on `[::]` and IPv4-mapped addresses, for `tcp:N` and
`udp:N`, so a `listening: false` check can now fail where it passed before.
A text pattern that looks like a regex but has no closing `/` logs a warning.
`dcsyver` and `dcgoss` remove the service container when they exit.
When the process list cannot be read, every `process:` check now reports the
error, not only the first. The README is rewritten, and its reference sections moved to the docs
home page. Dependency updates: `tidwall/gjson` 1.20.7, `tidwall/pretty` 1.3.1
(it changes `@pretty` output for objects on one line), and `sergi/go-diff`
replacing `pmezard/go-difflib`; CI scans with Trivy 0.76.2. The set of
published binaries is unchanged.

**Suites run on 2026-11-27**, on go-builder, on the tree of `devel` at
`9531290` with no local changes, under go1.27.4: Linux unit tests under
`-race`, `make check`, golangci-lint for linux, windows and darwin, coverage,
yamllint, `mkdocs --strict`, the trivy suppression check, the schema check,
a second test pass under `GODEBUG=fips140=only`, `make build`, the 64-bit
integration tests, the dcsyver end-to-end test, and the Windows unit tests
(`make test`) on a Windows Server 2025 guest. 1765 tests passed, none failed;
every test passed in the FIPS-only pass too. All 252 goldens are
byte-identical to v0.21.0. The vulnerability scan, govulncheck for linux,
windows and darwin plus trivy, found nothing, and the one trivy suppression
still has no fixed version. Every check on PR #167, whose tree is identical
to `devel` at `9531290`, was green, including the per-distro integration
tests, `macos-latest` and `windows-latest`.

**Audit content compared against v0.21.0** on the same tree, over every
Linux ansible-lockdown `-Audit` repository, run as root as in production.
In the 19 audits that run, every check gave the same result. Five audits do
not load under v0.21.0 either (duplicate YAML keys, or a variable missing
from `vars/`) and fail the same way under 0.22.0; in one of them the new
unterminated-regex warning names three patterns. One repository has no spec
yet. After the release, two audits were rerun on their newer upstream
content: RHEL10-CIS-Audit at `6c478d7` (944 checks) and UBUNTU24-CIS-Audit
at `64b5e3b` (1042 checks, its missing-option fault fixed upstream), with
every check giving the same result. RHEL7 audits are end of life and are no
longer part of the comparison.

**Verified after the push**, against the published release rather than the
build log. The tag is an annotated tag object on `0d9d95a` with a good
signature from the maintainer key, and its tree is identical to `devel` at
`0bae5c5`, which differs from the tested `9531290` only by this file. The
goldens on that tree are byte-identical to v0.21.0, and were captured from it
as the new baseline. The release carries 47 assets, the same names as
0.21.0. With each project key imported alone into an empty keyring, the
checksum file and all seven SBOMs verify against the Ed25519 key through
`.sig` and against the RSA key through `.rsa.sig`; neither signature
verifies with the other key. Both key files in the release assets are
byte-identical to the ones in the tag. The checksum for `syver-linux-amd64`
matches, its embedded build information shows go1.27.4, revision `0d9d95a`,
an unmodified tree, `tidwall/gjson` 1.20.7, `tidwall/pretty` 1.3.1 and
`sergi/go-diff` 1.4.5, and it reports `syver version 0.22.0` with
`fips140: mode=off module=none`. `ghcr.io/krameff/syver:v0.22.0` and
`:latest` resolve to the same image index, for linux/amd64 and linux/arm64,
annotated with revision `0d9d95a` and version `0.22.0`.

---

## v0.21.0 - Serve over HTTPS, discovery under render and serve

| Field | Value |
| --- | --- |
| Released | 2026-11-23 |
| Tag | `v0.21.0`, annotated and signed with the MAINTAINER key `5154CE6E...D4E84F77`. Artifacts are signed with the PROJECT keys `CD218D52...CABE5092` (`.sig`) and `AC1C7F6F...3E62F866` (`.rsa.sig`) |
| Commit | `d57ce4c`, the `devel` -> `main` merge commit from PR #154 |
| Base | krameff/goss v0.6.0 |
| Integration branch | `devel`, in this merge order: the 0.20.0 release record (PR #146), `fix/render-serve-discovery` (PR #147), `feature/serve-https` (PR #148), `deps/gjson-xnet` (PR #149), Dependabot's actions/setup-go 7.1.0 (PR #151), `fix/integration-http-local` (PR #152), then `docs/0.21.0` (PR #153). Merged to `main` through PR #154 |
| Scope | 7 commits (excluding merges), 37 files, +2165 / -102, measured at `devel` `bbb6c93` against `v0.20.0` |
| Changelog | [0.21.0](CHANGELOG.md#0210-based-on-krameffgoss-v060---serve-over-https-discovery-under-render-and-serve) |

A minor release with new flags and no change to spec syntax:
`docs/schema.yaml` is unchanged. `serve` can listen over HTTPS with
`--tls-cert` and `--tls-key` (or `SYVER_TLS_CERT` and `SYVER_TLS_KEY`),
following the proposal in goss-org/goss#1160. `render` and `serve` now run
discovery as `validate` does, with a new `--discover` flag on both and
`--no-discover` on `render`, so a spec reading `.Discovered` no longer fails
under them. `validate` is unchanged. Dependency updates: `tidwall/gjson`
1.20.5 and `golang.org/x/net` 0.63.0. The integration tests no longer reach
google.com or apple.com; their two `http` checks use the suite's own httpbin
container. The set of published binaries is unchanged.

**Suites run on 2026-11-23**, on go-builder, on the tree of `devel` at
`bbb6c93` with no local changes: Linux unit tests under `-race`, `make
check`, golangci-lint for linux, windows and darwin, coverage, yamllint,
`mkdocs --strict`, the trivy suppression check, the schema check, `make
build`, the 64-bit integration tests and the dcsyver end-to-end test. 1563
tests passed, none failed. Against the v0.20.0 goldens, one fixture of 253
changed, and it is the intended one: `render` of the inline-discovery example
failed under 0.20.0 with `map has no entry for key "hosts_exists"` and now
renders. Every workflow on `devel` at `bbb6c93` was green, including the
per-distro integration tests, `macos-latest` and `windows-latest`.

**HTTPS checked on a FIPS host.** A build from the `feature/serve-https`
tree served over HTTPS on AlmaLinux 10 with the kernel in FIPS mode and the
system crypto policy at FIPS: TLS 1.2 with Extended Master Secret and TLS 1.3
both negotiated, HTTP/2 was offered, and curl fetched the health endpoint.

**Not compared on audit content.** No matcher, resource or skip rule
changed and `validate` is untouched; the one dependency on a check path is
gjson, which none of the ansible-lockdown `-Audit` repositories uses.

**Verified after the push**, against the published release rather than the
build log. The tag is an annotated tag object on `d57ce4c` with a good
signature from the maintainer key, and its tree is identical to `devel` at
`167b284`. The goldens on `d57ce4c` show the same single intended change
against v0.20.0, and were re-captured from it as the new baseline. The
release carries 47 assets, the same names as 0.20.0. With each project key
imported alone into an empty keyring, the checksum file and all seven SBOMs
verify against the Ed25519 key through `.sig` and against the RSA key
through `.rsa.sig`, and the `.rsa.sig` does not verify against the Ed25519
key. The RSA key in the release assets is byte-identical to the one in the
tag. The checksum for `syver-linux-amd64` matches, its embedded build
information shows go1.27.4, revision `d57ce4c`, an unmodified tree,
`tidwall/gjson` 1.20.5 and `golang.org/x/net` 0.63.0, and it reports `syver
version 0.21.0`. `ghcr.io/krameff/syver:v0.21.0` and `:latest` resolve to the
same image index, for linux/amd64 and linux/arm64, labelled with revision
`d57ce4c` and version `0.21.0`.

---

## v0.20.0 - Package baselines and syver-version

| Field | Value |
| --- | --- |
| Released | 2026-11-17 |
| Tag | `v0.20.0`, annotated and signed with the MAINTAINER key `5154CE6E...D4E84F77`. Artifacts are signed with the PROJECT key `CD218D52...CABE5092` (`.sig`) and, new in this release, the project RSA-4096 key `AC1C7F6F...3E62F866` (`.rsa.sig`) |
| Commit | `7c16e02`, the `devel` -> `main` merge commit from PR #145 |
| Base | krameff/goss v0.6.0 |
| Integration branch | `devel`, in this merge order: the 0.16.1 release record (PR #127), `chore/tidy-hygiene` (PR #128), `code_tidyup` (PR #129), `deps/update-2026-11-10` (PR #130), `chore/root-scripts` (PR #131), `test/skip-golden` (PR #132), `feature/syver-version` (PR #133), `feature/pkg-baseline` (PR #134), `feature/rsa-signing` (PR #135), `deps/go-1.27.4` (PR #136), `chore/ignore-demos` (PR #137), `test/pkg-baseline-host-crosscheck` (PR #138), Dependabot's mkdocs-material 9.8.1 (PR #139) and docker/login-action 4.8.0 (PR #140), `deps/0.20.0-refresh` (PR #141), `feature/actions-lockfile` (PR #142), `fix/actions-lock-standard-form` (PR #143), then `docs/0.20.0` (PR #144). Merged to `main` through PR #145 |
| Scope | 25 commits (excluding merges), 149 files, +8400 / -1146, measured at `v0.20.0` against `v0.16.1` |
| Changelog | [0.20.0](CHANGELOG.md#0200-based-on-krameffgoss-v060---repository-tidy) |

A minor release with two additions to spec syntax, both in
`docs/schema.yaml`. `pkg-baseline:` checks that a Linux host has exactly a
recorded set of packages (rpm, dpkg, apk or pacman), and `syver add
pkg-baseline` records it. `syver-version:` names the oldest Syver a spec
needs, and in a file that declares it an unknown top-level key is an error
rather than a warning. The checksum file and SBOMs gain a second signature
from an RSA-4096 key, for hosts whose gpg runs in FIPS mode, which rejects
the existing Ed25519 key. Built with Go 1.27.4 for GO-2026-6859 in
`net/http`. The application code moved from the top of the repository into
`internal/syver`; the command, its flags, its output and the gossfile format
are unchanged. Dependency updates: `tidwall/gjson` 1.20.3,
`prometheus/common` 0.74.0, `golang.org/x/sys` 0.50.0 and
`golang.org/x/crypto` 0.59.0, which drops the `openpgp` package and with it
the last trivy suppression for a Go module. The GitHub Actions workflows are
now pinned through `.github/workflows/actions.lock`. The set of published
binaries is unchanged.

**Suites run on 2026-11-16**, on go-builder, on the tree of
`deps/0.20.0-refresh` (PR #141): Linux unit tests under `-race`, `make
check`, golangci-lint for linux, windows and darwin, coverage, yamllint,
`mkdocs --strict`, the trivy suppression check (strict), the schema check,
`make build`, the 64-bit integration tests and the dcsyver end-to-end test.
1500 tests passed, none failed. The goldens against `devel` before that
branch were unchanged, 253 of 253. PRs #142 and #143 change only workflow
files and `CHANGELOG.md`; with #143 merged, every workflow on `devel` at
`1e7f64b` was green, including the per-distro integration tests,
`macos-latest` and `windows-latest`.

**Compared against v0.16.1 on real audit content**, with `devel` at
`1e7f64b` built as `v0.20.0` and the published 0.16.1 binaries verified
against their checksums. Across the 26 Linux ansible-lockdown `-Audit`
repositories on go-builder, every check gave the same result in the 19 whose
content loads. One check in RHEL9-STIG-Audit, `device_files_labelled`,
differed once; it runs `find /` over live device files, and rerun it passed
on both versions. Five audits (RHEL7-CIS, RHEL7-STIG, RHEL8-STIG, UBUNTU18-CIS
and UBUNTU24-CIS) fail to load on both versions with the same error in their
own content, and UBUNTU26-STIG-Audit has no spec yet. Windows-11-CIS-Audit at
`4482e08`, run through its own `run_audit.ps1` with both versions reading one
policy snapshot, gave the same result for all 1391 checks on a Windows 11
Enterprise host and on a Windows Server 2025 VM, and 0.20.0 passed the
audit's version check.

**Verified after the push**, against the published release rather than the
build log. The tag is an annotated tag object on `7c16e02` with a good
signature from the maintainer key, and its tree is identical to `devel` at
`7ef2924`. The goldens on `7c16e02` were unchanged, 253 of 253, and were
re-captured from it as the new baseline. The release carries 47 assets: the
38 names of 0.16.1, plus `krameff-syver-key-rsa.asc` and a `.rsa.sig` for the
checksum file and each of the seven SBOMs. With each project key imported
alone into an empty keyring, `syver_0.20.0_SHA256SUMS` and the
`syver-darwin-arm64` SBOM verify against the Ed25519 key through `.sig` and
against the RSA key through `.rsa.sig`, and the `.rsa.sig` does not verify
against the Ed25519 key. The RSA key in the release assets is byte-identical
to the one in the tag. The checksum for `syver-linux-amd64` matches, its
embedded build information shows go1.27.4, revision `7c16e02` and an
unmodified tree, and it reports `syver version 0.20.0`.
`ghcr.io/krameff/syver:v0.20.0` and `:latest` resolve to the same image
index, for linux/amd64 and linux/arm64, labelled with revision `7c16e02` and
version `0.20.0`.

---

## v0.16.1 - Text patterns and port networks

| Field | Value |
| --- | --- |
| Released | 2026-11-07 |
| Tag | `v0.16.1`, annotated and signed with the MAINTAINER key `5154CE6E...D4E84F77`. Artifacts are signed with the PROJECT key `CD218D52...CABE5092` |
| Commit | `acf859d`, the `devel` -> `main` merge commit from PR #126 |
| Base | krameff/goss v0.6.0 |
| Integration branch | `devel`, in this merge order: the 0.16.0 release record (PR #112), the 0.16.0 Windows11-CIS-Audit comparison (PR #113), skip reason examples (PR #114), goss-vs-syver for 0.16.0 (PR #115), `deps/2026-11-07` (PR #123), `fix/patterns-and-port-network` (PR #124), then `docs/0.16.1` (PR #125). Merged to `main` through PR #126 |
| Scope | 12 commits (excluding merges), 19 files, +481 / -28, measured at `v0.16.1` against `v0.16.0` |
| Changelog | [0.16.1](CHANGELOG.md#0161-based-on-krameffgoss-v060---fixes) |

A patch release that fixes two checks able to give the wrong result. A text
pattern in `contents`, `stdout`, `stderr`, an `http` body or `have-patterns`
no longer loses its leading `/` and `\`, so `"/tmp"` means `/tmp`; a check that
passed only because the slash was ignored now fails. A port with an unknown
network, such as `tpc:22`, now fails instead of passing `listening: false`, and
`tcp4` and `udp4` are accepted as other names for `tcp` and `udp`. Dependency
updates: `go.yaml.in/yaml/v2` 2.4.5, `go.yaml.in/yaml/v3` 3.0.6, `gopsutil`
4.26.10, `goreleaser-action` 7.3.0 and `codeql-action` 4.39.3. No new spec
syntax; `docs/schema.yaml` is unchanged. The set of published binaries is
unchanged.

**Suites run on 2026-11-07**, on the union of the two code branches before
they were committed: Linux unit tests under `-race`, `make check`,
golangci-lint for linux, windows and darwin, the strict security scan,
yamllint, markdown lint and `mkdocs --strict`. The goldens against `v0.16.0`
were unchanged, 238 of 238; no golden fixture uses a text pattern with a
leading `/` or an unknown port network, so the new unit tests are the gate for
both fixes. Each was confirmed to fail with its fix reverted. Both pull
requests were green in CI before merge, including the per-distro integration
tests, `macos-latest` and `windows-latest`. Merged `devel` at `df95c0c` was
compared file by file with the tested tree and was identical. On the tagged
tree under go1.27.3, 1239 tests passed, 4 skipped, none failed.

**Verified after the push**, against the published release rather than the
build log. The tag is an annotated tag object on `acf859d` with a good
signature from the maintainer key, and its tree is identical to `devel` at
`be88f96`. The release carries 38 assets, the same names as 0.16.0.
`syver_0.16.1_SHA256SUMS` and the `syver-darwin-arm64` SBOM verify against the
project key alone, imported into an empty keyring. The checksum for
`syver-linux-amd64` matches, its embedded build information shows go1.27.3
and revision `acf859d`, and it reports `syver version 0.16.1`. Run against a
two-check spec, it fails `"/tmp"` on a line containing only `tmpfs`, and fails
`tpc:65535` with the unknown network error. `ghcr.io/krameff/syver:v0.16.1`
and `:latest` resolve to the same image index, for linux/amd64 and
linux/arm64, labelled with revision `acf859d` and version `0.16.1`.

---

## v0.16.0 - Skip reasons, masked services and glob

| Field | Value |
| --- | --- |
| Released | 2026-11-03 |
| Tag | `v0.16.0`, annotated and signed with the MAINTAINER key `5154CE6E...D4E84F77`. Artifacts are signed with the PROJECT key `CD218D52...CABE5092` |
| Commit | `6d295ad`, the `devel` -> `main` merge commit from PR #111 |
| Base | krameff/goss v0.6.0 |
| Integration branch | `devel`, in this merge order: the 0.15.3 release record (PR #104), `feature/skip-reason` (PR #105), `feature/systemd-masked` (PR #106), `fix/windows-user-groups` (PR #107), `feature/template-glob` (PR #108), `fix/vars-read-once` (PR #109), then `docs/0.16.0` (PR #110). Merged to `main` through PR #111 |
| Scope | 7 commits (excluding merges), 54 files, +3061 / -90, measured at `v0.16.0` against `v0.15.3` |
| Changelog | [0.16.0](CHANGELOG.md#0160-based-on-krameffgoss-v060---skip-reasons-masked-services-glob) |

A minor release. New in spec files: `skip-reason:` on every resource type and
on a `gossfile:` include, `masked:` on systemd services, and a `glob` template
function. Skipped results now say why, including reasons Syver supplies for
`depends-on` skips and for checks skipped after a failing first check, and
`--format junit` carries `meta:` as test case properties. Behaviour changes:
skipped lines end in ` (<reason>)` when a reason exists, `--vars <(command)`
works, `syver autoadd` on systemd matches service names exactly, and an
unknown `-o` value warns once per run. On Windows, `user:` `groups` works for
the account running Syver and is the same elevated or not. Content using
`skip-reason:`, `masked:` or `glob` fails on 0.15.x. The `system.Service` Go
interface gains `Masked()`, which affects only out-of-tree implementations.
The set of published binaries is unchanged.

**Suites run on 2026-11-02**, on the union of the six branches before they
were committed: Linux unit tests under `-race`, `make check`, golangci-lint
for linux, windows and darwin, yamllint, markdown lint and `mkdocs --strict`.
The goldens against `v0.15.3` differed only where expected: `autoadd` no
longer writes a `service: root` entry, a line number in
`render/docs__schema.yaml.err` moved, the changed Windows fixtures rendered
differently, and the new `meta` fixture added ten files. The Docker suite on
the remote builder passed (rockylinux9, almalinux10 and jammy 128, alpine3
127, arch 107, all `Failed: 0`; serve, discovery, depends-on and `dcsyver`
passed). The Windows Server 2025 guest passed unit tests under `-race`, the
validate fixtures and the serve tests, and reported the same user groups from
an elevated and a limited-token session. Each branch was green in CI before
merge, including `macos-latest` and `windows-latest`. Merged `devel` at
`f0db34a` was compared file by file with the tested tree; the only difference
was `RELEASES.md` from PR #104. Golang ci on `7f70c75`, the last `devel`
commit that changed code, passed every job.

**Downstream check, run after the tag on 2026-11-03.** The
[Windows11-CIS-Audit](https://github.com/ansible-lockdown/Windows11-CIS-Audit)
content at `4482e08` was run on a Windows 11 Enterprise host (build
10.0.26200) with the published `v0.15.3` and `v0.16.0` Windows binaries, both
checked against their `SHA256SUMS`, back to back against the same policy
snapshot. Both reported 1391 checks, 426 failed and 636 skipped, and no check
changed outcome. The only differences were the 636 skipped results, which on
0.16.0 carry the reason `exists did not pass`, and the run timestamp the audit
records in its own metadata.

**Verified after the push**, against the published release rather than the
build log. The tag is an annotated tag object on `6d295ad` with a good
signature from the maintainer key, and its tree is identical to `devel` at
`f0db34a`. The release carries 38 assets, the same names as 0.15.3.
`syver_0.16.0_SHA256SUMS` and the `syver-darwin-arm64` SBOM verify against the
project key alone, imported into an empty keyring. The checksum for
`syver-linux-amd64` matches, its embedded build information shows go1.27.3
and revision `6d295ad`, and it reports `syver version 0.16.0`. `install.sh`,
identical on `main` and the tag, installed v0.16.0 with `dsyver` and `dgoss`
and left no temporary directory behind. `ghcr.io/krameff/syver:v0.16.0` and
`:latest` resolve to the same image index, for linux/amd64 and linux/arm64,
each labelled with revision `6d295ad` and version `0.16.0`. The goldens were
re-captured on `v0.16.0`: 238 of 238.

---

## v0.15.3 - Fixes

| Field | Value |
| --- | --- |
| Released | 2026-11-02 |
| Tag | `v0.15.3`, annotated and signed with the MAINTAINER key `5154CE6E...D4E84F77`. Artifacts are signed with the PROJECT key `CD218D52...CABE5092` |
| Commit | `1d96cfa`, the `devel` -> `main` merge commit from PR #103 |
| Base | krameff/goss v0.6.0 |
| Integration branch | `devel`, in this merge order: the 0.15.2 release record (PR #97), `fix/correctness-audit` (PR #98), `fix/hygiene-and-cli` (PR #99), `test/audit-gaps` (PR #100), `fix/install-and-wrappers` (PR #101), then `docs/audit-and-links` (PR #102). Merged to `main` through PR #103 |
| Scope | 7 commits (excluding merges), 97 files, +4727 / -689, measured at `v0.15.3` against `v0.15.2` |
| Changelog | [0.15.3](CHANGELOG.md#0153-based-on-krameffgoss-v060---fixes) |

A patch release of fixes. Crashes: a reverse DNS answer containing a CNAME,
an `http:` request header with no space after the colon under `discovery:`,
and a panicking check under `discovery:`. Wrong results: `serve --cache 0s`
cached forever, prometheus output could report a failing run as passing,
`udp4://` and `udp6://` addresses always reported unreachable, DNS lookup
errors read as "not resolvable", mount usage on block-less filesystems was a
large negative number, NaN and infinite values were dropped from json output,
and `file: contents:` leaked a file descriptor per check. Behaviour changes:
`syver autoadd` exits 1 when a name matches nothing, unknown `-o` options
warn, and `serve --log-level` works again. `install.sh` now verifies the
binary against `SHA256SUMS`. Unused exported Go functions were removed, which
affects only code importing Syver as a library. The set of published binaries
is unchanged.

**Suites run on 2026-11-01**, on the union of the five branches before they
were committed: Linux unit tests under `-race`, `make check`, golangci-lint
for linux and windows, yamllint, actionlint, markdown lint, and the goldens
(227 of 228 byte-identical; the one difference is a line number in
`render/docs__schema.yaml.err`, which moved because `docs/schema.yaml` grew).
The Docker suite on the remote builder passed (rockylinux9, almalinux10 and
jammy 126, alpine3 127, arch 106, all `Failed: 0`, serve, discovery,
depends-on and `dcsyver` passed). The Windows Server 2025 guest passed unit
tests under `-race`, 19 validate fixtures and the serve tests. Each branch was
green in CI before merge, including `macos-latest` and `windows-latest`; the
macOS run of PR #99 found that two new autoadd tests assumed Linux, and they
now skip elsewhere. `devel` at `8c39de4`, whose tree is the one tagged, was
green in CI.

**Verified after the push**, against the published release rather than the
build log. The tag is an annotated tag object on `1d96cfa` with a good
signature from the maintainer key, and its tree is identical to `devel` at
`8c39de4`. The release carries 38 assets, the same names as 0.15.2.
`syver_0.15.3_SHA256SUMS` and the `syver-linux-amd64` SBOM verify against the
project key alone, imported into an empty keyring. The checksum for
`syver-linux-amd64` matches, its embedded build information shows go1.27.3
and revision `1d96cfa` with no local modifications, and it reports
`syver version 0.15.3`. `install.sh` from `main` installed v0.15.3, printed
its checksum verification, and left no temporary directory behind.
`ghcr.io/krameff/syver:v0.15.3` and `:latest` resolve to the same image, for
linux/amd64 and linux/arm64, labelled with revision `1d96cfa` and version
`0.15.3`. The goldens were re-captured on `v0.15.3`: 228 of 228.

## v0.15.2 - Go 1.27.3 security update

| Field | Value |
| --- | --- |
| Released | 2026-10-31 |
| Tag | `v0.15.2`, annotated and signed with the MAINTAINER key `5154CE6E...D4E84F77`. Artifacts are signed with the PROJECT key `CD218D52...CABE5092` |
| Commit | `7f96674`, the `devel` -> `main` merge commit from PR #96 |
| Base | krameff/goss v0.6.0 |
| Integration branch | `devel`, in this merge order: Dependabot's syft action (PR #81), the 0.15.0 and 0.15.1 release records (PRs #85, #86), Dependabot's `prometheus/common` and `setup-python` (PRs #87, #88), `deps/go-1.27.3` (PR #94), Dependabot's `mkdocs-material`, `markdownlint-cli2-action` and `login-action` (PRs #90, #92, #93), then `ci/trivy-0.76.1` (PR #95). Merged to `main` through PR #96 |
| Scope | 13 commits (excluding merges), 14 files, +205 / -55, measured at `v0.15.2` against `v0.15.1` |
| Changelog | [0.15.2](CHANGELOG.md#0152-based-on-krameffgoss-v060---go-1273-security-update) |

A patch release: the Go toolchain moves from 1.27.2 to 1.27.3, a security
update for `crypto/x509` (GO-2026-6809), with routine module updates.
`install.sh` now installs the darwin binary on macOS instead of the Linux one,
and the `dsyver` macOS steps use the Linux binary the container needs. No
resource attribute, flag or rendered output changed, and the set of published
binaries is unchanged. CI moves to Trivy 0.76.1, and the two image scans now
use that pinned version instead of the action's default.

**Suites run on 2026-10-31.** On `deps/go-1.27.3`, with Go 1.27.3: Linux unit
under `-race`, `make check`, golangci-lint v2.14.0 for linux, windows and
darwin, the cross-platform security scan (govulncheck v1.7.0, no findings), and
the goldens, 228/228 byte-identical against a baseline captured on `devel`
before the change. The Docker suite on the remote builder passed on that branch
(rockylinux9 126, almalinux10 126, jammy 126, alpine3 127, arch 106, all
`Failed: 0`, serve tests passed). CI on `devel` at `458c906`, whose tree is the
one tagged, was green on every job, including `windows-latest`,
`macos-latest`, arm64, ppc64le, s390x, the Docker distribution matrix and
CodeQL. The Windows Server 2025 guest was not run for this release.

**Verified after the push**, against the published release rather than the build
log. The tag is an annotated tag object on `7f96674` with a good signature from
the maintainer key, and its tree is identical to `devel` at `458c906`. The
release carries 38 assets, the same as 0.15.1. `syver_0.15.2_SHA256SUMS` and
the `syver-linux-amd64` SBOM verify against the project key alone, imported
into an empty keyring. The checksum for `syver-linux-amd64` matches, and its
embedded build information shows go1.27.3 and revision `7f96674`.
`ghcr.io/krameff/syver:v0.15.2` and `:latest` resolve to the same index, for
linux/amd64 and linux/arm64, annotated with revision `7f96674` and version
`0.15.2`. Trivy 0.76.1 finds nothing in the published image beyond the
suppressed `golang.org/x/crypto/openpgp` advisory.

## v0.15.1 - Fixes

| Field | Value |
| --- | --- |
| Released | 2026-10-10 |
| Tag | `v0.15.1`, annotated and signed with the MAINTAINER key `5154CE6E...D4E84F77`. Artifacts are signed with the PROJECT key `CD218D52...CABE5092` |
| Commit | `232ad7e`, the `devel` -> `main` merge commit from PR #84 |
| Base | krameff/goss v0.6.0 |
| Integration branch | one branch, `audit/0.15.1`, merged to `devel` through PR #83 and from there to `main` through PR #84. The same branch was also merged straight to `main` through PR #82 (`00af1dd`), so `main` carries the release twice; the trees are identical and the tag is on the PR #84 merge |
| Scope | 15 commits (excluding merges), 92 files, +1932 / -1221, measured at `v0.15.1` against `v0.15.0` |
| Changelog | [0.15.1](CHANGELOG.md#0151-based-on-krameffgoss-v060---fixes) |

A patch release: fixes from an audit of 0.15.0, documentation corrections and
the Go toolchain moving from 1.27.1 to 1.27.2, a security update for
`net/http`. No resource attribute changed. `docs/schema.yaml` changed only to
correct it: `group` no longer lists `uid` and `groups`, which were never
supported. The published binaries changed: `syver-linux-386` and
`syver-linux-armv6` are no longer built, and `syver-linux-ppc64le` is new.

**Suites run on 2026-10-10.** At `89f2a4f`, with Go 1.27.2: Linux unit under
`-race`, `make check`, `make lint-cross` (golangci-lint v2.14.0), the security
scan across every release target (govulncheck v1.7.0, no findings) and
`go mod verify`. At `b6b2783`, the commit tagged, which changes only a test
and a jammy package pattern on top of that: the Docker suite on the remote
builder (rockylinux9 126, almalinux10 126, jammy 126, alpine3 127, arch 106,
all `Failed: 0`, serve tests passed). CI on `b6b2783` was green across every
integration job, including `windows-latest`, `macos-latest`, arm64, ppc64le,
s390x and the Docker distribution matrix. The Windows Server 2025 guest was not
run for this release.

**Verified after the push**, against the published release rather than the build
log. The tag is an annotated tag object on `232ad7e` with a good signature from
the maintainer key, and its tree is identical to `devel` at the time. The
release carries 38 assets: 41 for 0.15.0, less the six for the two 32-bit
binaries, plus three for `syver-linux-ppc64le`. `syver_0.15.1_SHA256SUMS` and
the `syver-linux-amd64` SBOM verify against the project key alone, imported
into an empty keyring. The checksum for `syver-linux-amd64` matches, and its
embedded build information shows go1.27.2 and revision `232ad7e`.
`ghcr.io/krameff/syver:v0.15.1` and `:latest` resolve to the same index, for
linux/amd64 and linux/arm64, annotated with revision `232ad7e` and version
`0.15.1`.

## v0.15.0 - Agent sandbox profiles and sbxsyver

| Field | Value |
| --- | --- |
| Released | 2026-10-05 |
| Tag | `v0.15.0`, annotated and signed with the MAINTAINER key `5154CE6E...D4E84F77`. Artifacts are signed with the PROJECT key `CD218D52...CABE5092` |
| Commit | `7cf8f51`, the `devel` -> `main` merge commit from PR #77 |
| Base | krameff/goss v0.6.0 |
| Integration branch | `devel`, in this merge order: `docs/0.14.0-shipped` (PR #71), `fix/dgoss-syver-yaml` (PR #72), `deps/go-1.27` (PR #73), `feature/sbxsyver` (PR #74), `docs/agent-sandbox-profile` (PR #75), then `docs/0.15.0-pending` (PR #76) for this record. Merged to `main` through PR #77 |
| Scope | 11 commits (excluding merges), 31 files, +1340 / -47, measured at `v0.15.0` against `v0.14.0` |
| Changelog | [0.15.0](CHANGELOG.md#0150-based-on-krameffgoss-v060---agent-sandbox-profiles-and-sbxsyver) |

A minor because it ships a new wrapper, `sbxsyver`, for Docker Sandboxes. No
resource attribute changed, so `docs/schema.yaml` is unchanged. It also carries
reference profiles for checking the sandboxes coding agents run in, both plain
containers and Docker Sandboxes; the goss-named wrappers finding `syver.yaml`;
and the Go toolchain moving from 1.26.8 to 1.27.1.

**Suites run on 2026-10-05**, at `6d3563a` on `devel`: Linux unit under
`-race`, `make check`, `make lint` and `make lint-cross` (golangci-lint
v2.14.0), `make lint-yaml`, coverage, the security scan (govulncheck and trivy,
no findings) and 208/208 goldens. The 6 goldens beyond 0.14.0's 202 are the
two new profiles' render entries; the 202 are unchanged. CI on the same commit
was green across every integration job, including `windows-latest`,
`macos-latest`, arm64, ppc64le and the Docker distribution matrix.

`sbxsyver` cannot run in CI. It was tested by hand against Docker Sandboxes
v0.46.0 with the `balanced` network policy: a correctly configured sandbox
passes all 30 checks of its profile, and one given a key and a token through
`-e`, the host's `~/.aws` and a rule allowing a denied host fails exactly those
four. In CI, `TestSbxsyver` covers the wrapper against a fake `sbx`.

CI was green on `devel` at `6d3563a`, on PR #77, and on `main` at `7cf8f51`
after it merged, including the cross-platform lint and scan, which only runs on
push.

**Verified after the push**, against the published release rather than the build
log. The tag is an annotated tag object with a good signature from the
maintainer key. The release carries 41 assets, the two new ones being `sbxsyver`
and its checksum file. `syver_0.15.0_SHA256SUMS` and all eight SPDX SBOMs verify
against the project key alone, imported into an empty keyring. The checksum for
`syver-linux-amd64` matches, and that binary reports `syver version 0.15.0` and
was built with go1.27.1. `sbxsyver` matches its checksum and the tagged source.
`ghcr.io/krameff/syver:v0.15.0` and `:latest` resolve to the same index,
annotated with revision `7cf8f51` and version `0.15.0`.

## v0.14.0 - Syver-named variables in the Docker wrappers

| Field | Value |
| --- | --- |
| Released | 2026-10-03 |
| Tag | `v0.14.0`, annotated and signed with the MAINTAINER key `5154CE6E...D4E84F77`. Artifacts are signed with the PROJECT key `CD218D52...CABE5092` |
| Commit | `3e62a95`, the `devel` -> `main` merge commit from PR #70 |
| Base | krameff/goss v0.6.0 |
| Integration branch | `devel`, in this merge order: `docs/0.13.0-shipped` (PR #58), `docs/dsyver-walkthrough` (PR #59), `feat/wrapper-syver-temp-dir` (PR #62), six dependency bumps (PRs #63, #64, #65, #67, #66, #68), then `go_update` (PR #69) for the Go 1.26.8 toolchain and this record. Merged to `main` through PR #70 |
| Scope | 12 commits (excluding merges), 19 files, +1100 / -86, measured at `v0.14.0` against `v0.13.0` |
| Changelog | [0.14.0](CHANGELOG.md#0140-based-on-krameffgoss-v060---syver-named-variables-in-the-docker-wrappers) |

A minor because the Docker wrappers gain a variable, `SYVER_TEMP_DIR`. No
resource attribute changed, so `docs/schema.yaml` is unchanged. Beyond that it
carries a new guide to testing container images with `dsyver`, six dependency
updates and the Go toolchain moving from 1.26.6 to 1.26.8.

**Suites run on 2026-10-03.** At `841d8b5`, the `devel` head before the
toolchain bump: Linux unit under `-race`, `make check`, `make lint` and 202/202
goldens; the Docker suite on the remote builder (rockylinux9 126, almalinux10
126, jammy 126, alpine3 127, arch 106, all `Failed: 0`, serve 8/8); and on the
Windows Server 2025 guest the unit tests under `-race`, the validate suite (19
fixtures, 150 assertions, 13 skipped, unchanged from 0.13.0) and serve 8/8.
The guest builds with its own Go 1.27.0, not the pinned toolchain.

After moving to Go 1.26.8 the local gate and the Docker suite were re-run, with
the same results and counts. The guest was not re-run, since it can only check
out committed work; the `windows-latest` CI job on this PR is the first Windows
run on 1.26.8.

CI was green on PR #69, on `devel` after it merged (including the
cross-platform lint and scan, which only runs on push), and on PR #70,
including `windows-latest` and `macos-latest`.

**Verified after the push**, against the published release rather than the build
log. The tag is an annotated tag object with a good signature from the
maintainer key. The release carries 39 assets. `syver_0.14.0_SHA256SUMS` and all
eight SPDX SBOMs verify against the project key, the checksum for
`syver-linux-amd64` matches, and that binary reports `syver version 0.14.0` and
was built with go1.26.8. `ghcr.io/krameff/syver:v0.14.0` and `:latest` resolve to
the same index, annotated with revision `3e62a95` and version `0.14.0`.

---

## v0.13.0 - File owners and services on Windows

| Field | Value |
| --- | --- |
| Released | 2026-09-23 |
| Tag | `v0.13.0`, annotated and signed with the MAINTAINER key `5154CE6E...D4E84F77`. Artifacts are signed with the PROJECT key `CD218D52...CABE5092`; the two are different and using the artifact key on a tag reports "no public key", which reads as a bad signature and is not |
| Commit | `720973e`, the `devel` -> `main` merge commit from PR #56 |
| Base | krameff/goss v0.6.0 |
| Integration branch | `devel`, from five branches merged 2026-09-21 in this order: `fix/one-image-description` (PR #51), `feature/windows-file-owner-acl` (PR #52, FEAT-016), `feature/windows-service-scm` (PR #53, FEAT-014, carrying the aggregate-fixture count fix), `feature/cross-platform-gate` (PR #54) and `fix/govulncheck-cross-goos` (PR #55). The middle three were stacked, so they had to merge in that order. Merged to `main` through PR #56 |
| Scope | 10 commits, 39 files changed, 2245 insertions, 418 deletions against v0.12.2 |
| Changelog | [0.13.0](CHANGELOG.md#0130-based-on-krameffgoss-v060---file-owners-and-permissions-on-windows) |

**Verified after the push**, against the published release rather than the build
log. The release carries 39 assets. `syver_0.13.0_SHA256SUMS` and the SPDX SBOMs
verify against the project key, the checksum for `syver-linux-amd64` matches and
that binary reports `syver version 0.13.0`. `ghcr.io/krameff/syver:v0.13.0` and
`:latest` resolve to the same manifest. Read the Docs built `latest` and `stable`
from `720973e` and both serve the new Windows attributes.

**One trap for the next release, because it looks exactly like a failed
publish.** For roughly the first twenty minutes after goreleaser finished, the
GitHub API served the release object with an EMPTY `assets` array while
`/releases/<id>/assets` returned all 39. In that window `gh release download`
exits with "no assets to download" and the release page looks bare. It resolved
on its own. Confirm with the assets endpoint or the release page before
concluding a release shipped nothing:

```sh
gh api repos/krameff/syver/releases/tags/vX.Y.Z --jq '.id' \
  | xargs -I{} gh api 'repos/krameff/syver/releases/{}/assets?per_page=100' --jq 'length'
```

**A MINOR, and `docs/schema.yaml` DID change** -- unlike 0.12.2, which was a patch
precisely because it added no attributes. This release adds eight: `acl` and
`acl-sid` on `file:`, and `start-type`, `delayed-start`, `run-as`, `dependencies`,
`display-name` and `pid` on `service:`. The schema is served raw from the public
repository, so it reaches consumers the moment this merges to `main`.

One behaviour change is worth calling out before the changelog does:
`service: <name>: {enabled: true}` now holds for a service whose start type is
`boot` or `system`, where it previously reported not-enabled. Every kernel driver
is in that category, so a spec asserting `enabled: false` against one was passing
on a wrong answer.

**Windows coverage, and the part that only a real host could establish.** Both
features were exercised on the Windows Server 2025 guest, not cross-compiled
alone. `file:` reports owner, group and the DACL, and `syver add file` output is
byte-identical to `icacls` on the same path. `service:` reads the Service Control
Manager with no PowerShell subprocess left in its path.

**`service:` was also run as a STANDARD USER, and that is what makes the release
trustworthy rather than merely green.** A standard account was provisioned on the
guest for it. The first run failed every assertion: the implementation asked the
SCM for `SC_MANAGER_ENUMERATE_SERVICE` as well as `SC_MANAGER_CONNECT`, and
`sc sdshow scmanager` grants Authenticated Users `CC` alone -- enumerate belongs to
*interactive* users, so `OpenSCManager` itself returned access-denied on a network
logon. Nothing enumerates, the right was dropped, and the suite now returns
identical results elevated and unelevated from one binary. **Neither CI nor an
interactive test could have found that:** CI runs as an administrator, and an
interactive non-admin session would have been granted the right.

**Suites run at one commit** (`a64c392`, before the gate branch): Linux unit under
`-race`, `make check`, `make lint`, 202/202 goldens; the Docker suite on the remote
builder green at its recorded counts (rockylinux9 126, almalinux10 126, jammy 126,
alpine3 127, arch 106, all `Failed: 0`) which is what proves the `Service`
interface gaining six methods left the Linux backends alone; and on the guest the
unit tests, the validate suite (19 fixtures, 150 assertions, 13 skipped) and the
serve suite 8/8.

**What the gate itself gained.** Lint and the vulnerability scan now run for
Windows and macOS as well as the host, on the release gate and on pushes to
`devel`. Both tools resolve per-platform, so before this no Windows-only source
file had ever been linted or had its call graph analysed -- which is how two dead
functions sat in `system/file.go` from 0.11.0 until now.

**CI has now run and `devel` is green at `68f4da4`**, including the two jobs that
could only be proved there. `windows-latest` passes with the new `file:` and
`service:` fixtures, so the ACL assertions on the hosts file
(`BUILTIN\Administrators`, `S-1-5-18`) and the six SCM attributes hold on a machine
that is not the guest; `macos-latest` passes too, which matters because the
`Service` interface gained six methods that every backend picks up. The
cross-platform lint and scan job passes as well, after one failure of its own:
`ci/security-scan.sh` cross-compiled govulncheck itself when given a target GOOS,
fixed in PR #55.

**Outstanding before the tag:** the `devel` -> `main` merge, the tag itself, and
`/release-gate` including its after-tag section.

---

## v0.12.2 - Mount support on Windows

| Field | Value |
| --- | --- |
| Released | 2026-09-19 |
| Tag | `v0.12.2` |
| Commit | `ee7859e` |
| Base | krameff/goss v0.6.0 |
| Integration branch | `devel`, merged to `main` through PR #50. Three feature branches reached `devel`: `fix/dev-build-version` (PR #45), `feature/fixture-and-sysctl-cleanup` (PR #44) and `feature/windows-mount-backend` (PR #46), plus three dependency bumps (PRs #47, #48, #49) |
| Scope | 14 commits (excluding merges), 34 files, +737 / -984, measured at `v0.12.2` against `v0.12.1` |
| Changelog | [0.12.2](CHANGELOG.md#0122-based-on-krameffgoss-v060---mount-support-on-windows) |

A patch: `mount:` gains a Windows backend, but no new attributes, so
`docs/schema.yaml` is unchanged. It also carries a corrected version stamp on
locally built binaries and one dependency removed.

**Windows coverage.** FEAT-018 was exercised on the Windows Server 2025 guest
rather than cross-compiled alone: the mount tests pass under `-race`, `C:`
reports `NTFS` at 42% used, and the un-skipped mount fixture produces
`Count: 3, Failed: 0, Skipped: 0`. The whole release was then re-run at one
commit on all three platforms -- local, the Docker suite on the remote builder,
and the guest's unit, validate and serve suites -- rather than inferred from
one of them.

---

## v0.12.1 - Quieter serve logs and nerdctl support

| Field | Value |
| --- | --- |
| Released | 2026-09-17 |
| Tag | `v0.12.1` |
| Commit | `b845e9a` |
| Base | krameff/goss v0.6.0 |
| Integration branch | `devel`, merged to `main` through PR #43. The serve and wrapper work reached `devel` through PR #42, the dependency update through PR #41 |
| Scope | 7 commits (excluding merges), 12 files, +395 / -68, measured at `v0.12.1` against `v0.12.0` |
| Changelog | [0.12.1](CHANGELOG.md#0121-based-on-krameffgoss-v060---quieter-serve-logs-and-nerdctl-support) |

A patch: a serve log that ignored `-L` now respects it, the `dsyver` wrapper
accepts `nerdctl`, plus a dependency update, release image metadata and the
v0.12.0 release record. No gossfile syntax changes, and `docs/schema.yaml` is
untouched.

---

## v0.12.0 - Windows registry grammar and process trees

| Field | Value |
| --- | --- |
| Released | 2026-09-10 |
| Tag | `v0.12.0` |
| Commit | `1d9aebd` |
| Base | krameff/goss v0.6.0 |
| Integration branch | `devel`, merged to `main` through PR #40. The Windows work reached `devel` through PR #39 |
| Scope | 28 commits (excluding merges), 138 files, +3405 / -192, measured at `v0.12.0` against `v0.11.2` |
| Changelog | [0.12.0](CHANGELOG.md#0120-based-on-krameffgoss-v060---windows-registry-grammar-and-process-trees) |

A minor rather than a patch because `registry:` gains a `view:` attribute. The
resource layer is deliberately cross-platform, so a new attribute appears in
`docs/schema.yaml` on every platform rather than only the one that honours it,
which makes it user-facing spec syntax.

This release also carries the container package description and documentation
index work that had been assembled on `devel` for an earlier patch.

**Windows coverage.** The registry, process-tree and correctness work was
exercised on two independent Windows images, a Windows Server 2025 guest and a
Windows 11 Enterprise host, rather than cross-compiled alone. The Windows
registry fixture produces an identical `Count: 20, Failed: 0, Skipped: 3` on
both. The `view:` attribute was verified to read genuinely different data by
writing one key through each WOW64 view and reading both back through the
shipped binary.

It was additionally run against
[ansible-lockdown/Windows11-CIS-Audit](https://github.com/ansible-lockdown/Windows11-CIS-Audit)
v3.0.0, a 540-file benchmark that uses syver: 1389 assertions, with every
reported failure traceable to the state of the host under test.

---

## v0.11.2 - Signed SBOMs and a patched base image

| Field | Value |
| --- | --- |
| Released | 2026-09-08 |
| Tag | `v0.11.2` |
| Commit | `e888146` |
| Base | krameff/goss v0.6.0 |
| Integration branch | `devel`, merged through PR #37. No feature branch; the commits were made directly on `devel` |
| Scope | 7 commits (6 excluding merges), 7 files, +237 / -109, measured at `v0.11.2` against `v0.11.1` |
| Changelog | [0.11.2](CHANGELOG.md#0112-based-on-krameffgoss-v060---signed-sboms-and-a-patched-base-image) |

Two supply-chain changes and no Go source change, so the binaries are
functionally identical to v0.11.1.

Every release now publishes a software bill of materials, one SPDX 2.3 document
per binary named to match it, each signed with the same key as the checksum
file. Signed releases were already a divergence from upstream, which publishes
checksums and neither signatures nor SBOMs; this extends that into the half of
the supply-chain story neither project told.

The container image now upgrades its Alpine packages at build time. The base
image is republished infrequently, so building alone shipped whatever package
set had been baked into it months earlier, and a container scan was reporting
OpenSSL advisories against the published image as a result. Pinning the base to
its point release does not help: the minor tag and the point release resolve to
the same digest. Syver's own binary is statically linked with cgo disabled and
calls none of those libraries, so nothing syver does was exploitable through
them, but the image is documented as a base image and an unpatched package in it
is inherited by every downstream `FROM`.

**Breaking:** none. Nothing in the program changed.

**Gate at release:** every workflow green **on `e888146` itself**, the tagged
commit, rather than on an ancestor: `Golang ci` across all twelve jobs including
`windows-latest` and macOS, `Validate YAML`, `Documentation`, `CodeQL Advanced`
and `Docker image for Syver`. `Build release artifacts` then ran on the tag and
completed success. That the gate and the tag name the same commit is the point:
the two preceding releases were tagged on trees their gates had never seen.

**Verified after the fact, not inferred.** The SBOM path had never run before
this release, and a failure at that stage would have come after the build and
the signing. The release carries eight `.spdx.json` documents and eight matching
`.sig` files alongside the signed checksum file. The published image
`ghcr.io/krameff/syver:v0.11.2` was pulled and inspected: it carries the
upgraded OpenSSL packages with nothing left upgradable, which also confirms the
upgrade step ran through goreleaser's arm64 build under QEMU and not only in the
workflow it was developed against. Open code-scanning alerts fell from
twenty-one to one, the remainder being a Go advisory that has no published fix
and that `govulncheck` reports as required but never called.

---

## v0.11.1 - Documentation site corrections

| Field | Value |
| --- | --- |
| Released | 2026-09-07 |
| Tag | `v0.11.1`. Cut twice; see [Re-cut tags](#re-cut-tags) |
| Commit | `f9f6b2c` |
| Base | krameff/goss v0.6.0 |
| Integration branch | `devel`, merged through PR #36. No feature branch; the commits were made directly on `devel` |
| Scope | 6 commits (5 excluding merges), 10 files, +134 / -24, measured at `v0.11.1` against `v0.11.0` |
| Changelog | [0.11.1](CHANGELOG.md#0111-based-on-krameffgoss-v060---documentation-site-corrections) |

Documentation and CI only. No Go source, no `go.mod` change, so the binaries are
functionally identical to v0.11.0. It exists as its own version because the
things it fixes are user-visible and were wrong on a repository about to be made
public, not because anything in the program changed.

The substantive one is `docs/schema.yaml`. That file is what README and
`docs/gossfile.md` tell you to load into your editor from
`raw.githubusercontent.com`, and its field descriptions linked to `goss.rocks` in
nine places, so hovering a field opened upstream goss's documentation rather than
Syver's. Two of those links had no Syver equivalent at all and now point at
`gossfile.md#matchers`, which is where Syver's own prose sends a reader looking
for the same thing.

The rest: `docs/windows.md` was built but absent from the navigation, so the page
0.11.0 tells you to read was reachable only by typing its URL; every "Edit this
page" link returned a 404, because `edit_uri` named a `master` branch this
repository has never had; and `docs/goss.yaml` linked twice to a README heading
the rename had changed. The footer now carries Krameff Solutions Ltd's copyright
alongside the original author's.

One CI change with no user-facing effect: Dependabot now names `devel` as its
target branch. It had none, so it followed the repository default, and that
default moved to `main` when the repository was prepared for publication.
Dependency pull requests would have opened directly against the release branch.

**Breaking:** none. Nothing in the program changed.

**Gate at release:** `Golang ci` green on `4f317d9`, the tagged tree's parent,
across all twelve jobs including `windows-latest` and macOS; Validate YAML green;
`mkdocs build --strict` clean; markdown lint clean; `yamllint` clean across the
repository. One `Golang ci` attempt failed while downloading Trivy and passed on
re-run with no change; a transient fetch, not a finding.

---

## v0.11.0 - Windows: stop returning confident wrong answers

| Field | Value |
| --- | --- |
| Released | 2026-09-07 |
| Tag | `v0.11.0`. Cut twice; see [Re-cut tags](#re-cut-tags) |
| Commit | `5729f8a` |
| Base | krameff/goss v0.6.0 |
| Integration branch | `devel`. One feature branch, `feature/windows-truthfulness` (PR #34), plus three dependency commits and two CI fixes taken during the release |
| Scope | 26 commits (22 excluding merges), 67 files, +2696 / -503, measured at `v0.11.0` against `v0.10.0` |
| Changelog | [0.11.0](CHANGELOG.md#0110-based-on-krameffgoss-v060---windows-stop-returning-confident-wrong-answers) |

Windows checks that could not run were reporting success. Fourteen such sites
were found, four of them serious. The root cause behind ten of the fourteen is
that the codebase treated a zero value with no error as "absent", a convention
that is invisible on Linux because "the tool is missing" and "the thing is
absent" coincide there. On Windows they never coincide.

This is a behaviour change, not a bugfix, which is why it is a MINOR. Windows
specs that passed before may now fail. The changelog lists every flip.

**This is the first release verified on Windows rather than inferred from
cross-compilation**, and that distinction earned its keep immediately. The work
arrived described as fully Linux-verified and passing every local gate. Running
it against a Windows Server 2025 guest found two regressions it had already
introduced, and one of them was the mirror image of the bug the release exists
to fix: `userLookupFoundNothing` tested for `user.UnknownUserError`, which is
the correct contract on Unix, while Windows returns raw `ERROR_NONE_MAPPED`
instead. A genuinely absent account was therefore classified as a lookup that
could not run, so `user: someone-absent: {exists: false}` FAILED. A false
failure, from the release built to remove false passes, and invisible to any
Linux gate because the Unix path is correct and its tests pass. The second was a
test asserting a hardcoded count that this release makes platform-dependent; the
code was right and the number was wrong.

**A pre-existing security defect was fixed along the way.** A service name from a
gossfile was interpolated into a PowerShell command line with `%q`, which is Go
string escaping and not PowerShell escaping. PowerShell evaluates `$(...)` inside
double-quoted strings, so a name containing a subexpression executed. It reached
`CreateProcess` as raw command-line text, so Go's own argument escaping never
applied. This predates the release: two of the three call sites used the
identical construction on `devel`. Names are now rendered as PowerShell
single-quoted literals, which interpolate nothing.

**Three dependencies moved in this release**, all verified on the platforms
they touch rather than on Linux alone. `golang.org/x/crypto` to v0.56.0, which
cleared the two advisories that failed v0.10.0's first release gate and which
reach syver only through sprout's bcrypt functions. `github.com/shirou/gopsutil/v4`
to v4.26.8 and `github.com/prometheus/common` to v0.71.0, taken here rather than
deferred because gopsutil backs `process:` and `port:`, both of which this
release changed and documented.

That mattered for a reason a test run could not have caught. `docs/platforms.md`
was changed to say `port:` is not implemented on Windows, on the strength of a
measured "not implemented yet" from gopsutil. That is a claim about a
dependency's behaviour, not syver's, so it is only true against a pinned
version, and the `port:` fixture is skipped and asserts nothing. It was checked
by hand against v4.26.8 rather than inferred from a green suite.

**Breaking:** none for the gossfile format or the CLI. The behaviour changes are
confined to Windows, and every one converts a silent pass into an explicit
error.

**Gate at release:** measured at `30f2de0`, which is the tag's tree apart from
this file: `git diff --stat 30f2de0 v0.11.0` reports `RELEASES.md` and nothing
else. Unit tests clean under `-race`
across 7 packages, 225 top-level tests and 634 counting subtests. `make check`
clean, with govulncheck and Trivy both reporting nothing and cross-vet clean for
windows/amd64 and darwin/amd64. Goldens 206 byte-identical. GitHub Actions run
`34112052013` green on all twelve jobs: lint, coverage, the five-distro Linux
suite (rockylinux9, almalinux10, jammy, alpine3, arch), linux/arm64,
linux/ppc64le, the serve suite, macOS and `windows-latest`. On Windows Server
2025, unit, validate and serve suites all green.

The golden run reports its baseline as `f15754c`, one commit behind the tag, so
`1cb724f` is the one commit the corpus did not gate. That commit deletes the
bullseye fixtures, which is exactly the change the corpus cannot see: a deleted
fixture leaves its golden in place and still matches. The count of 206 is
correct and was confirmed by hand rather than by the gate.

**Windows test coverage went from 33 live fixture entries to 42 of 47.** Two of
the previously skipped fixtures were not merely unexercised but wrong:
`interface` asserted that an interface did not exist while also asserting that
same interface's addresses and MTU, and the `user` and `group` fixtures were
unedited Linux copies asserting an NFS account's uid, home and shell against
`Administrator`. Skipping them is why nobody noticed. The validate harness also
could not host a fixture that is meant to fail: it ran under `errexit` with an
ERR trap, so the first failing fixture aborted the run and every later fixture
silently never executed. Fixtures now declare an expected exit code.

**Still not exercised, each for a stated reason:** `package` and `port` error
unconditionally on Windows because no backend exists, `mount` reports a
misleading-but-loud error whose fix needs cross-platform reordering, and
`kernel-param` has no Windows equivalent at all. `docs/windows.md` records this
rather than letting a green validate run imply coverage that is not there.

---

## v0.10.0 - Templating moved from sprig to sprout

| Field | Value |
| --- | --- |
| Released | 2026-09-04 |
| Tag | `v0.10.0` |
| Commit | `fc7201e` |
| Base | krameff/goss v0.6.0 |
| Integration branch | `devel`. One feature branch, `feat/sprig-sprout-change`, plus a dependency fix made during the release itself |
| Scope | 11 commits (7 excluding merges), 12 files, +596 / -101 |
| Changelog | [0.10.0](CHANGELOG.md#0100-based-on-krameffgoss-v060---gossfile-templating-moved-from-sprig-to-sprout) |

The gossfile template engine moved from `Masterminds/sprig` to
`go-sprout/sprout`. Sprig has gone quiet since its last release; sprout is the
maintained community successor and its `sprigin` package is a near drop-in
replacement. The changelog lists what renders differently and why.

This is a MINOR rather than a patch because five functions genuinely render
differently. In every case sprout is fixing a sprig bug rather than introducing
one, but a gossfile that leaned on the old doubled-separator output from
`snakecase`, `camelcase` or `kebabcase` will produce different text now.

**The goldens do not gate this release, and it would be easy to think they do.**
Every note written before it said a template-engine swap changes rendered output,
so the golden corpus was the obvious gate. It is blind to the swap.
`ci/golden-baseline.sh` renders every spec it harvests, and all eight templated
fixtures in the tree needed vars or environment the harness never supplied, so
each one died at variable lookup and its golden recorded an error string that is
identical either side of the change. A byte-identical golden run was therefore
real and proved nothing about the engine.

What does gate it is `template_test.go`, which did not exist before this release
and is the template layer's first direct Go coverage, together with a new
`render-vars` case in the golden harness that renders one spec WITH its vars so
the corpus stops being blind here permanently. Adding that case also exposed a
second problem: the harness manifest listed only `validate`, `render` and `add`,
so the new golden would have been written on every run and never compared. Both
are fixed here.

**Breaking:** none for the CLI or the gossfile format. The template function
vocabulary changed as described above, which affects a gossfile only if it used
one of the five corrected functions and depended on the old output.

**Gate at release:** `make lint` clean; `make vet`, `make fmt` and
`go mod tidy -diff` clean; unit tests clean under `-race` across 7 packages;
`make check` clean with govulncheck and Trivy both reporting nothing; goldens
byte-identical; six-distro Docker suite green with the per-distro counts
106 arch / 127 alpine3 / 126 others unchanged, and serve 8/8.

---

## v0.9.4 - Housekeeping

| Field | Value |
| --- | --- |
| Released | 2026-09-01 |
| Tag | `v0.9.4` |
| Commit | `0927187` |
| Base | krameff/goss v0.6.0 |
| Integration branch | `devel`. Three branches: `fix/gofmt-and-modtidy`, `fix/docker-image-branch-triggers`, `fix/release-gate-lint` |
| Scope | 8 commits (5 excluding merges), 6 files, +165 / -46 |
| Changelog | [0.9.4](CHANGELOG.md#094-based-on-krameffgoss-v060---housekeeping) |

Nothing here changes what syver does.

The release gate now lints. `release.yaml` installs golangci-lint and runs
`make lint` before the unit tests, so the commit a tag points at is checked
rather than assumed: `golangci.yaml` triggers on branch pushes, which per
GitHub's documentation do not fire for tag pushes, and `make check` does not
include lint either. A doc comment in `toplevel_guard.go` and the `go` directive
in `go.mod` were tidied in the same release, which is what made `make lint` and
`make fmt` clean again.

The container image workflow also stopped building on `devel`. It published a
`:devel` tag that no documentation mentioned and nothing consumed, at the cost
of a full two-architecture image build on every commit to that branch,
documentation-only ones included. Release images are unaffected: `:latest` and
the versioned tags are produced by goreleaser on the tag push and never came
from that workflow.

**Breaking:** none for gossfiles or the CLI. The only user-visible change is the
withdrawal of the undocumented `ghcr.io/<owner>/syver:devel` image.

**Gate at release:** `make lint` clean at 0 issues, and in the release gate for
the first time; `make vet`, `make fmt` and `go mod tidy -diff` all clean; 509
tests / 7 packages `-race` clean; 205/205 goldens byte-identical; `make check`
clean with govulncheck and Trivy both reporting nothing.

**Not run:** the six-distro Docker suite on `go_builder`. The Go delta is one
comment and one `go.mod` directive, so it has nothing new to exercise.

---

## v0.9.3 - Dependency maintenance

| Field | Value |
| --- | --- |
| Released | 2026-09-01 |
| Tag | `v0.9.3` |
| Commit | `3cb48e1` |
| Base | krameff/goss v0.6.0 |
| Integration branch | `devel`. Assembled from `deps/update-2026-08-29` and dependabot PRs #25 and #28, with documentation commits made directly on `devel` |
| Scope | 13 commits (9 excluding merges), 13 files, +135 / -75 |
| Changelog | [0.9.3](CHANGELOG.md#093-based-on-krameffgoss-v060---dependency-maintenance) |

A dependency refresh and documentation. Fifteen modules moved; four of them are
direct dependencies and the rest are indirect. One Go file appears in the diff,
`template.go`, and it changed by a single comment: an upstream pull request link
repointed from `krameff/syver` to `goss-org/goss`. No executable line changed
anywhere in the release. (The changelog entry says "No source file changed",
which is right in substance and imprecise in wording.)

One of the fifteen is worth calling out because it shrinks the dependency
surface rather than just advancing a number. `stretchr/testify` was the last
thing in the graph requiring `gopkg.in/yaml.v3`, the unmaintained package syver
moved off in 0.9.1. Its latest release depends on `go.yaml.in/yaml/v3` instead,
the same maintained fork syver already uses, so the duplicate YAML v3 is gone
from the build. The 0.9.1 fork swap could not achieve this on its own, and it
was recorded at the time as something that would need a separate fix; it turned
out to arrive for free.

It is a release of its own rather than part of 0.9.2 for a reason worth
recording. A dependency sweep is the change most likely to break on a platform
the local gate cannot reach, and the Windows integration, macOS integration and
CodeQL legs were unavailable when this was prepared. Folding it into 0.9.2 would
have shipped the riskiest surface unvalidated inside a release whose purpose was
to prove the release plumbing works.

Two of the moves are worth naming because they touch what users see rather than
what builds: the command line framework, which owns flag parsing and help text,
and the assertion library behind every matcher message. Neither changed any
observable output, which the golden files confirm.

**Breaking:** none. No behaviour changed for any gossfile.

**Gate at release:** 509 tests / 7 packages `-race` clean; 205/205 goldens
byte-identical; `make check` clean with govulncheck and Trivy both reporting
nothing; Docker suite green on all six distros with the per-distro counts
106 arch / 127 alpine3 / 126 others unchanged, and serve 8/8.

---

## v0.9.2 - Timeout reporting, unknown key warnings and release plumbing

| Field | Value |
| --- | --- |
| Released | 2026-08-29 |
| Tag | `v0.9.2` |
| Commit | `759d36d` |
| Base | krameff/goss v0.6.0 |
| Integration branch | `devel` |
| Scope | 26 commits (18 excluding merges), 39 files, +1588 / -153 |
| Changelog | [0.9.2](CHANGELOG.md#092-based-on-krameffgoss-v060---timeout-reporting-unknown-key-warnings-and-release-plumbing) |

Six branches, in merge order: `fix/drop-legacy-artifacts`,
`feat/command-output-ownership`, `fix/ci-concurrency`,
`fix/add-swallows-timeout`, `fix/windows-powershell-timeouts`,
`feat/toplevel-key-guard`.

The headline is the top-level key guard. A gossfile key that syver did not
recognise, whether a typo or a key from a newer version, was previously dropped
without a word: the run then reported a clean pass having checked less than the
file asked for. For a tool whose product is compliance evidence, silent
under-testing is the worst possible failure mode, and it is now a warning naming
the file, the line and a likely correction. It does not fail the run.

The rest is timeout honesty. Three paths that previously reported a definite
answer when they had learned nothing now report the failure instead: `serve` no
longer hangs forever on a check that starts a background process, `syver add` no
longer records a package as missing when the package manager stopped responding,
and it no longer drops file owner and group when the directory service did.

### Release plumbing, in more detail than the changelog carries

Releases no longer build the duplicate `goss-` named binaries. Nothing consumed
them: the first release from this repository was already renamed, so no
pre-rename download URL ever pointed here. The wrapper scripts `dgoss`, `dcgoss`
and `kgoss` are a separate thing and deliberately keep their names.

A scratch tag such as `vtest` can no longer trigger a signed release. The tag
filter was `v[0-9]*`, which matched more than intended.

Concurrency groups were added to seven workflows, so pushing again to a branch
cancels the run still in flight rather than leaving both to finish.

**Breaking:** none for the CLI or for any gossfile. One library-only change: the
exported `ReadJSONData` now takes a `path string` naming the spec the data came
from, used solely to say which file a warning refers to. Callers with no path
pass `""`. This was accepted in a patch release deliberately, since a v0.x Go
module carries no compatibility guarantee and there were two non-test call sites.

**Gate at release:** 509 tests / 7 packages `-race` clean (up from 480 at
v0.9.1); 205/205 goldens byte-identical, the 205th being the guard's own
`examples/unknown-top-level-key.yaml`; `make check` clean with govulncheck and
Trivy both reporting nothing; Docker suite green on all six distros with the
per-distro counts 106 arch / 127 alpine3 / 126 others unchanged, and serve 8/8.

**Artifacts were built after the tag, not with it.** GitHub Actions minutes were
exhausted when this was tagged on 2026-08-29, so the release workflow could not
run at tag time and was started manually once they reset on 2026-09-01. The tag
and the commit it points at never moved. Anyone comparing timestamps will see a
gap between the tag date and the asset dates, and that is why.

---

## v0.9.1 - Correctness fixes and CI gating

| Field | Value |
| --- | --- |
| Released | 2026-08-25 |
| Tag | `v0.9.1` |
| Commit | `b18a8bd` |
| Base | krameff/goss v0.6.0 |
| Integration branch | `devel` |
| Scope | 20 commits, 33 files, +1196 / -110 |
| Changelog | [0.9.1](CHANGELOG.md#091-based-on-krameffgoss-v060---correctness-fixes-and-ci-gating) |

The first release assembled on `devel` rather than straight to `main`, and the
first cut through a gated release path: signing and publishing now depend on a
job that runs the tests and the security scan, which a tag push previously
bypassed entirely.

Six branches, in merge order: `feat/yaml-fork`, `feat/trivy-gate`,
`feat/trivy-ignore-yaml`, `fix/timeout-message`, `fix/ci-branch-filter`,
`fix/release-path-gating`.

Correctness fixes, none of which change the CLI contract or the gossfile format:

* a malformed gossfile using `<<:` alongside a complex key reports a parse error
  instead of crashing with a stack trace
* a timed-out command names the budget it exceeded, and says the same thing on
  every host. It previously reported whichever of two racing timers won
* a negative `timeout:` warns and uses the default, instead of leaving the
  command completely unbounded
* a command that failed to start could report exit status 0, so a spec asserting
  `exit-status: 0` would have passed
* spec warnings appear once per process rather than once per check, which made
  them unreadable under `serve`

Also fixed a data race in the command timeout path, present since before v0.8.0,
which affected every timed-out command rather than only ones producing output.
It is narrowed rather than closed: a child that escapes the process group can
still outlive the wait. See FEAT-008.

### CI, in more detail than the changelog carries

The security scan reported findings and exited 0, so `make check` and
`make pre-push` passed with HIGH CVEs on screen and the suppression file governed
a report nothing acted on. Findings now fail the build. Because Trivy exits 1 for
its own errors, findings use exit 2, so a scan that never ran is never reported
as a clean bill.

`ci/trivyignore-check.sh` scanned without `--ignorefile`, and Trivy auto-loads
`.trivyignore` from the working directory, so it validated suppressions against a
scan those suppressions had already filtered. Every entry eventually read as "no
longer found", advising deletion of a live suppression.

Two filters silently matched nothing: the lint workflow's release-branch filter
was a regex where GitHub accepts only globs, and CodeQL ran on `devel` only.
Neither failed as a parse error, so both looked correct.

**Breaking:** none. The one behaviour change users may notice is that a negative
`timeout:` now warns; it was silently unbounded before.

**Gate at release:** 480 tests / 7 packages `-race` clean (up from 474);
204/204 goldens byte-identical; `make check` clean; Docker suite green on all
six distros with the per-distro counts 106 arch / 127 alpine3 / 126 others
unchanged, and serve 8/8.

---

## v0.9.0 - Correctness and shutdown fixes

| Field | Value |
| --- | --- |
| Released | 2026-08-23 |
| Tag | `v0.9.0` |
| Commit | `42f470f` |
| Base | krameff/goss v0.6.0 |
| Branch | `feat/aug_issues` |
| Scope | 18 commits, 75 files, +2313 / -294 |
| Changelog | [0.9.0](CHANGELOG.md#090-based-on-krameffgoss-v060---correctness-and-shutdown-fixes) |

Correctness release. Fixes two crashes reachable from a single unauthenticated
request to `syver serve`, and several cases where Syver reported success when it
should not have. Gossfiles need no changes.

**Breaking:**

* `--format structured` now exits non-zero when checks fail. It always exited 0,
  so a failing run reported success to any CI step consuming it.
* `/healthz` takes its status from the results rather than the output format's
  exit code, so no `Accept` header can report a failing host as healthy.
* Library API: `Validate` and the top-level entry points take a
  `context.Context` as their first argument.

**Gate at release:** 474 tests / 7 packages `-race` clean; 204/204 goldens
byte-identical; `make check` clean; Docker suite green on all six distros with
its three hardcoded per-distro counts (106/127/126) unchanged.

---

## v0.8.0 - Registry-driven dispatch

| Field | Value |
| --- | --- |
| Released | 2026-08-22 |
| Tag | `v0.8.0` |
| Commit | `11629a8` |
| Base | krameff/goss v0.6.0 |
| Branch | `modularization` |
| Scope | 8 commits, 40 files, +2487 / -2377 |
| Changelog | [0.8.0](CHANGELOG.md#080-based-on-krameffgoss-v060---registry-driven-dispatch) |

FEAT-007, Modularisation Phase 1. Adding a resource type went from 19 edit sites
across 6 files to one `Register(Descriptor{...})` call plus one dispatch entry.
Deleted 1,629 generated lines and the `genny` dependency in favour of one
generic `ResourceMap`. Verified no-op refactor.

**Breaking:** one deliberate behaviour change. `Matching.SetSkip()` was a no-op,
so `util.WithDisabledResourceTypes("matching")` silently failed to disable it.
No CLI flag reaches it, so no golden changed.

**Gate at release:** test floor 339 -> 365 cases, 7 packages, `-race` clean;
204/204 pre-refactor goldens byte-identical, which is the no-op proof;
`make check` clean; Docker suite 7/7 with per-distro counts unchanged.

---

## v0.7.0 - Rename to Syver

| Field | Value |
| --- | --- |
| Released | 2026-08-20 |
| Tag | `v0.7.0` |
| Commit | `146b606` |
| Base | krameff/goss v0.6.0 |
| Branch | `syver_initial` |
| Scope | 76 commits, 343 files, +5069 / -1974 |
| Changelog | [0.7.0](CHANGELOG.md#070-based-on-krameffgoss-v060---rename-to-syver) |

goss becomes Syver. The product renamed; the file format did not. `gossfile:`,
`goss.yaml`, the `GOSS_*` environment variables, `-g`, and the `dgoss` /
`dcgoss` / `kgoss` wrappers all keep working. `SYVER_*` variables and
`syver_tests_*` metrics are emitted alongside the goss-named originals.

Also fixed `/metrics` serving the default global registry instead of the
`outputs` private one.

**Breaking:** limited to things that referenced the product by name. The binary
is now `syver`; the Go module path is `github.com/krameff/syver`; the
User-Agent, checksum filename and container image renamed. A legacy
`goss-<os>-<arch>` archive is still published.

* Upgrading: [docs/goss-vs-syver.md](docs/goss-vs-syver.md#upgrading-from-krameffgoss-v060)
* Side-by-side: [docs/goss-vs-syver.md](docs/goss-vs-syver.md)

**Gate at release:** test floor 339 cases / 7 packages.

---

## v0.6.0 - Upstream baseline (krameff/goss)

| Field | Value |
| --- | --- |
| Released | 2026-07-26 |
| Commit | `6ef84cf` |
| Project | krameff/goss |

The seed. Syver was cloned from `krameff/goss` at this commit with 851 commits
of history preserved, and every Syver release to date is still "based on
krameff/goss v0.6.0".

`krameff/goss` is **frozen** at v0.6.0 and ships nothing further. Syver replaces
it rather than running alongside it.

Its changelog entries are retained below the Syver ones in
[CHANGELOG.md](CHANGELOG.md) for continuity.

---

## Lineage

```text
goss-org/goss            upstream, v0.4.x
  └── this project       forked from v0.4.x, then:
        v0.5.0, v0.6.0     released under the name krameff/goss
        v0.7.0 onward      renamed to Syver, same history, same numbering
```

**`krameff/goss` and Syver are one project under two names, not two projects.**
The repository split is an artefact of the rename: `krameff/goss` is frozen at
v0.6.0 and ships nothing further. Treat v0.5.0 and v0.6.0 as Syver's own early
releases when reasoning about what has changed since the fork -- the whole of
v0.5.0 onward is this project's divergence from upstream.

Two version numbers to keep straight, because they collide in conversation and
not in fact. `v0.6.0` here is this project's; upstream's newest is v0.4.10.
There is no upstream v0.6.0 to compare against, so "five versions ahead" is not
a meaningful statement about the two projects.

Every release so far is cut from the v0.6.0 baseline; upstream `goss-org/goss`
`devel` has never been merged, which is why `lint.go` and `lint/` are absent
here and that absence is correct.
