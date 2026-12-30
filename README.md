<!-- markdownlint-disable-next-line first-line-heading no-inline-html -->
<p align="center"><img src="images/syver-logo-wide.svg" alt="Syver: System Verification" width="480"></p>

# Syver: System Verification

<!-- markdownlint-disable no-inline-html -->
<p align="center">
  <a href="https://github.com/krameff/syver/actions/workflows/golangci.yaml"><img
    src="https://img.shields.io/github/actions/workflow/status/krameff/syver/golangci.yaml?branch=main&label=ci&labelColor=021132"
    alt="CI"></a>
  <a href="https://github.com/krameff/syver/releases/latest"><img
    src="https://img.shields.io/github/v/release/krameff/syver?label=release&labelColor=021132&color=0a7f7a"
    alt="Latest release"></a>
  <a href="LICENSE"><img
    src="https://img.shields.io/badge/license-Apache--2.0-0a7f7a?labelColor=021132" alt="License: Apache-2.0"></a>
  <a href="https://syver.readthedocs.io/"><img
    src="https://img.shields.io/badge/docs-syver.readthedocs.io-0a7f7a?labelColor=021132" alt="Documentation"></a>
</p>
<!-- markdownlint-enable no-inline-html -->

**YAML-based verification for servers, containers and AI sandboxes.**

<!-- --8<-- [start:intro] -->

Describe the state you expect in YAML. Syver checks the live system and tells you, pass or fail, whether it is true:
a single static Go binary you can run in CI, an image build or an audit.
[Ansible-Lockdown](https://github.com/ansible-lockdown), the open-source CIS Benchmark and DISA STIG compliance
project, uses Syver to run its audits.

**Verifiably signed verification.** Every release is signed with RSA-4096 and post-quantum ML-DSA-87, every binary
ships with a signed SBOM, and the `-fips` binaries use a validated FIPS 140-3 cryptographic module.

Say what you need checked, and Syver tells you whether it is true. It does not decide what is safe for you.

<!-- --8<-- [end:intro] -->

[Documentation](https://syver.readthedocs.io) ·
[Releases](https://github.com/krameff/syver/releases) ·
[Issues](https://github.com/krameff/syver/issues) ·
[Demo videos](https://krameff.com/syver.html#demos)

![Syver demo: a file permission check fails with exit code 1, then passes with exit code 0 after chmod](docs/images/syver-demo.gif)

---

## Why Syver?

Infrastructure should be verifiable, not just assumed to be correct.

* **Signed and verifiable:** RSA-4096 and ML-DSA-87 release signatures, signed SBOMs, FIPS 140-3 binaries.
  See [security and trust](#security-and-trust).
* **Deterministic:** The same spec on the same system gives the same answer. No scoring, no guesswork.
* **Audit-ready:** Exit codes for CI gates; JUnit, TAP, JSON, Nagios and Prometheus output for reports and
  monitoring.
* **Tested against real benchmarks:** Every current Ansible-Lockdown audit runs on real hosts before each release.
* **Lightweight:** A single static Go executable with human-readable YAML specs.
* **Flexible:** Servers, containers, Kubernetes pods and AI agent sandboxes.
* **Compatible:** Existing goss specs run unchanged. See [coming from goss](#coming-from-goss).

## How it works

![How Syver works: a YAML spec is rendered, checked against the live system and matched; validate reports with an
exit code in several formats, serve exposes /healthz and /metrics; add and autoadd write a spec from the running
system](images/syver-architecture.svg)

1. **Describe** the state you expect in a YAML spec, by hand or with `syver autoadd`.
2. **Check:** Syver renders the spec, reads the live system and compares expected with actual.
3. **Report:** `validate` prints the result and exits `0` or `1`; `serve` answers on an HTTP health endpoint.

## What can Syver verify?

| Category | Verification |
| --- | --- |
| Networking | Ports, listening addresses, DNS and interfaces |
| Filesystem | Files, ownership, permissions and contents |
| Processes | Running processes and services |
| Identity | Users and groups |
| Packages | Installed packages and package baselines |
| Kernel | Kernel parameters and mounts |
| Security | FIPS mode and system configuration |
| Commands | Command execution and expected output |
| HTTP | Endpoint availability and responses |
| Windows | Registry keys and values |

### What it does not check

* Model weights, prompts or what an agent does at runtime
* Application code or known vulnerabilities in software
* Anything outside the host or sandbox where Syver runs
* Hosts you have not given it access to

For agent sandboxes, see what a pass does and does not prove under [AI tool host verification](#ai-tool-host-verification).

## Get started

### Installation

#### Linux and macOS

```bash
curl -fsSL https://raw.githubusercontent.com/krameff/syver/main/install.sh | sh
```

The script checks the downloaded binary against the release checksum and, when `gpg` is available, verifies the
checksum signature.

#### Windows

Download `syver-windows-amd64.exe` from the [releases page](https://github.com/krameff/syver/releases/latest).

For other installation methods and source builds, see [installation](docs/installation.md).

### Your first verification

Create a file named `syver.yaml`:

```yaml
port:
  tcp:22:
    listening: true
```

Run it:

```bash
syver -g syver.yaml validate
```

Exit code `0` means every check passed; exit code `1` means at least one failed, so Syver works as a CI or
deployment gate.

## Automate your checks

Retry until the checks pass or the timeout expires, for example while a service starts:

```bash
syver -g syver.yaml validate --retry-timeout 60s
```

Serve the results as a health endpoint, at `http://localhost:8080/healthz` by default, over HTTPS if you give it a
certificate:

```bash
syver -g syver.yaml serve
syver -g syver.yaml serve --tls-cert server.crt --tls-key server.key
```

Generate a spec from the current state of the host instead of writing it by hand:

```bash
syver autoadd sshd
```

## Containers and Kubernetes

| Tool | Purpose |
| --- | --- |
| [`dsyver`](extras/dsyver/README.md) | Validate Docker images |
| [`dcsyver`](extras/dcsyver/README.md) | Validate Docker Compose services |
| [`ksyver`](extras/ksyver/README.md) | Validate Kubernetes pods |
| [`sbxsyver`](extras/sbxsyver/README.md) | Validate Docker Sandboxes microVMs |

The goss-named `dgoss`, `dcgoss` and `kgoss` still ship alongside them and work unchanged. Syver is also published
as a [container image](docs/container_image.md).

## AI tool host verification

AI agents and coding assistants run with access to source code, credentials, infrastructure and external services.
Syver verifies the host and sandbox configuration around them. For Docker Sandboxes, `sbxsyver` checks:

* that the checks are running inside the intended sandbox, and the tools the agent needs are present
* that the workspace is mounted correctly
* that no credentials or sensitive directories have been exposed
* that network access matches the expected boundaries
* that cloud metadata and internal infrastructure are unreachable

```bash
sbx create --name my-sandbox claude ~/src/my-project
cd examples/agent-sandbox-sbx    # after editing vars.yaml
SYVER_VARS=vars.yaml sbxsyver run my-sandbox
```

A pass shows the sandbox was configured safely when the check ran. It does not stop an agent changing its
environment afterwards. See [what it cannot see](extras/sbxsyver/README.md#what-it-cannot-see).

## Security and trust

A verification tool has to be verifiable itself:

* **Signed releases:** every checksum file is signed with RSA-4096 and post-quantum ML-DSA-87.
  See [signed releases](#signed-releases).
* **Signed SBOM:** each binary ships with a signed software bill of materials listing its components.
* **FIPS 140-3:** `-fips` binaries use a validated cryptographic module. See [FIPS 140-3](#fips-140-3).
* **Real-world benchmark testing:** before each release, every current Ansible-Lockdown Linux and Windows audit
  runs with the new release and the previous one, and the results are compared check by check.

The ML-DSA-87 signatures and the `-fips` binaries start with 0.24.0.

## Signed releases

Each release's checksum file is signed twice: with an RSA-4096 key, which gpg checks even in FIPS mode, and with a
post-quantum ML-DSA-87 key, which OpenSSL 3.5 or later checks. To check the RSA signature:

<!-- example: e2e:sig-readme-rsa -->
```bash
SYVER_VER=v0.25.0   # the release you downloaded
curl -fsSL https://raw.githubusercontent.com/krameff/syver/main/krameff-syver-key-rsa.asc | gpg --import
# download syver_<version>_SHA256SUMS and its .rsa.sig from the release page, then:
gpg --verify syver_${SYVER_VER#v}_SHA256SUMS.rsa.sig syver_${SYVER_VER#v}_SHA256SUMS
sha256sum --ignore-missing -c syver_${SYVER_VER#v}_SHA256SUMS
```

[Verifying release signatures](docs/installation.md#verifying-release-signatures) covers the ML-DSA signature and
lists the key fingerprints.

## FIPS 140-3

Releases include `-fips` binaries for Linux amd64 and arm64 and Windows amd64, built with a validated Go
Cryptographic Module. `syver --version` reports the mode on its third line:

<!-- example: e2e:fips-readme-version -->
```console
$ syver --version
syver version 0.25.0
Krameff Solutions Ltd
fips140: mode=off module=none
```

A host in FIPS mode does not switch Syver into FIPS mode, so check the host as part of your spec:

<!-- example: e2e:fips-readme-host-check -->
```yaml
file:
  /proc/sys/crypto/fips_enabled:
    exists: true
    contents: ["/^1$/"]
```

Details: [FIPS 140-3](docs/fips.md).

## Platform support

| Platform | Support | Release binaries |
| --- | --- | --- |
| Linux | Supported | amd64, arm64, s390x, ppc64le |
| macOS | Alpha | amd64, arm64 |
| Windows | Alpha | amd64 |

Some resources behave differently across operating systems: see [platform support](docs/platforms.md).

## Coming from goss?

Your gossfiles do not need to change. `gossfile:`, `goss.yaml`, `GOSS_*` environment variables, the `-g` flag and
the `dgoss`, `dcgoss` and `kgoss` wrappers all keep working. The one exception: a gossfile holding a second YAML
document after a `---`, which goss ignores, is refused from Syver 0.23.0. [goss vs Syver](docs/goss-vs-syver.md)
lists what differs and the upgrade steps.

## Output formats

rspecish (the default), documentation, JSON, structured JSON, JUnit, TAP, Prometheus, Nagios, and silent for health
checks that should not expose system details.

## Documentation

Full documentation is at **[syver.readthedocs.io](https://syver.readthedocs.io/)**:

* [Quick start](docs/quickstart.md): write and run your first spec
* [Spec reference](docs/gossfile.md): every resource and attribute, templates and variables
* [Command line](docs/cli.md): `validate`, `serve`, `add`, `autoadd`, `render` and their flags
* [Installation](docs/installation.md): install, verify signatures
* [FIPS 140-3](docs/fips.md)
* [Platform support](docs/platforms.md)
* [Coming from goss](docs/goss-vs-syver.md)

## Contributing

Contributions are welcome: bug reports, new verification capabilities, documentation, testing on other operating
systems, compliance profiles, and profiles for AI tools and sandboxes. Read
[CONTRIBUTING.md](.github/CONTRIBUTING.md) before opening a pull request.

## Project background

Syver is maintained by **Krameff Solutions Ltd**. It is the continuation of the Krameff fork of
[goss](https://github.com/goss-org/goss), the YAML-based server validation tool created by
[@aelsabbahy](https://github.com/aelsabbahy), and keeps the gossfile format compatible on purpose. Thanks to the
goss authors and contributors whose work made this project possible.

## License

Syver is distributed under the [Apache License 2.0](LICENSE).
