---
render_macros: true

fully_supported: :fontawesome-solid-circle-check:{ .green title="Fully supported/tested" }
community_supported: :fontawesome-solid-circle-check:{ .blue title="Fully working/tested, community support" }
not_automated: :fontawesome-solid-circle-pause:{ .green title="Works but is not covered by automated tests" }
work_partially: :fontawesome-solid-circle-minus:{ .orange title="Works partially / partially tested" }
not_implemented: :fontawesome-solid-circle-xmark:{ .red title="Not implemented / needs implementation" }
broken: :material-image-broken-variant:{ .red title="Currently broken" }
n_a: :fontawesome-regular-circle:{ .grey title="Not applicable for this platform" }
no_data: :fontawesome-regular-circle-question:{ .grey title="Not yet tried, no data" }
---
# Platform feature-parity

macOS and Windows binaries are new and considered alpha-quality.
Some functionality may be missing, some may be broken.
(Enhancements and bug-reports welcome, please see [goss-org/goss#551](https://github.com/goss-org/goss/issues/551))

To clearly signal that, syver refuses to run there without the opt-in below: it
prints `Terminating.` and how to set `SYVER_USE_ALPHA=1`, and exits 1.

To try out the alpha functionality, you must do one of:

* pass `--use-alpha=1` to the root command (e.g. `syver --use-alpha=1 validate`).
* set an environment variable `SYVER_USE_ALPHA=1` (or the legacy `GOSS_USE_ALPHA=1`,
  which is still honoured; `SYVER_USE_ALPHA` wins when both are set to a non-empty value).

One concrete difference worth knowing, and it now runs the other way. A
timed-out check's process tree is terminated on every platform, but by different
means and with different reach. Linux and macOS put the process into its own
process group and kill the group, which a process that deliberately detaches
into a new session (`setsid`, `nohup`, most daemons) escapes. Windows puts it
into a Job Object, which a process cannot leave unless it was created to break
away and the job permits it, so **the daemonising case that escapes on Linux and
macOS does not escape on Windows.** Syver bounds how long it waits either way, so
a check fails rather than hanging.

The macOS and Windows support is community driven;
there is no commitment to adding features / fixing bugs for those platforms.
[See thread](https://github.com/goss-org/goss/pull/585#discussion_r429968540).

This matrix attempts to track parity across platforms.

!!! tip "Windows users start here"

    This page is the status grid. [Windows](windows.md) explains *why* each
    Windows cell is what it is, which of them can never change, and what the
    Windows test suite actually covers.

!!! tip "macOS users start here"

    [macOS](macos.md) explains what works on a Mac, which checks are not
    supported there yet and how they fail, and how to run the macOS tests.

## Legend

| Symbol                  | Meaning                                |
|:-----------------------:|----------------------------------------|
| {{ fully_supported }}   | Fully supported/tested                 |
| {{community_supported}} | Full working/tested, community support |
| {{ not_automated }}     | Works but without automated tests      |
| {{ work_partially }}    | Works partially / partially tested     |
| {{ not_implemented }}   | Not implemented / needs implementation |
| {{ broken }}            | Currently broken                       |
| {{ n_a }}               | Not applicable for this platform       |
| {{ no_data }}           | Not yet tried, no data                 |

!!! note "Windows `port:`, `process:` and `mount:` are measured, not assumed"

    The Windows cells for these three were verified on Windows Server 2025 on
    2026-09-09, not inferred from reading the code:

    * `port:` errors with `not implemented yet`. gopsutil ships a Windows
      backend, so this row previously recorded an assumption nobody had
      checked. It is now confirmed.
    * `process:` `status` errors the same way, which is why it reads
      *not implemented* rather than *broken*: the library says so itself.
    * `process:` `user` **works**, and previously read *no data*.
    * `mount:` works for drive letters, measured on the same host on
      2026-09-17: `exists`, `filesystem` and `usage` pass on `c:`. `opts` and
      `source` have no Windows meaning and error. See the Windows page.

    Re-derive rather than trust this note. Build a Windows binary and run the
    assertion; the fixture for `port:` is deliberately skipped because it would
    fail, so a green Windows suite does not cover it.

!!! note "About partial support"

    This is ambiguous. Where you see this, check into the test coverage within `integration-tests/syver/{darwin|windows}/{test}.goss.yaml` for more detail.
    It might be that not all features work as on `linux`, it might be that not all features are covered by automated tests.

## Tests/assertions support matrix

| Test                | Option              | Linux                   | macOS                  | Windows                 |
|:--------------------|:--------------------|:-----------------------:|:----------------------:|:-----------------------:|
| **addr**            |                     | {{ fully_supported }}   | {{ work_partially }}   | {{ work_partially }}    |
|                     | reachable           | {{ fully_supported }}   | {{ work_partially }}   | {{ work_partially }}    |
|                     | local-address       | {{ fully_supported }}   | {{ no_data }}          | {{ work_partially }}    |
|                     | timeout             | {{ fully_supported }}   | {{ not_automated }}    | {{ not_automated }}     |
| **command**         |                     | {{ fully_supported }}   | {{ work_partially }}   | {{ work_partially }}    |
|                     | exit-status         | {{ fully_supported }}   | {{ work_partially }}   | {{ work_partially }}    |
|                     | stdout              | {{ fully_supported }}   | {{ work_partially }}   | {{ work_partially }}    |
|                     | stderr              | {{ fully_supported }}   | {{ not_automated }}    | {{ not_automated }}     |
|                     | timeout             | {{ fully_supported }}   | {{ not_automated }}    | {{ work_partially }}    |
| **dns**             |                     | {{ fully_supported }}   | {{ work_partially }}   | {{ work_partially }}    |
|                     | resolvable          | {{ fully_supported }}   | {{ work_partially }}   | {{ work_partially }}    |
|                     | addrs               | {{ fully_supported }}   | {{ work_partially }}   | {{ work_partially }}    |
|                     | server              | {{ fully_supported }}   | {{ no_data }}          | {{ work_partially }}    |
|                     | timeout             | {{ fully_supported }}   | {{ not_automated }}    | {{ work_partially }}    |
| **file**            |                     | {{ fully_supported }}   | {{ work_partially }}   | {{ work_partially }}    |
|                     | exists              | {{ fully_supported }}   | {{ work_partially }}   | {{community_supported}} |
|                     | mode                | {{ fully_supported }}   | {{ work_partially }}   | {{ not_implemented }}   |
|                     | size                | {{ fully_supported }}   | {{ work_partially }}   | {{ work_partially }}    |
|                     | owner               | {{ fully_supported }}   | {{ fully_supported }}  | {{ work_partially }}    |
|                     | uid                 | {{ fully_supported }}   | {{ fully_supported }}  | {{ not_implemented }}   |
|                     | group               | {{ fully_supported }}   | {{ fully_supported }}  | {{ work_partially }}    |
|                     | gid                 | {{ fully_supported }}   | {{ fully_supported }}  | {{ not_implemented }}   |
|                     | acl                 | {{ not_implemented }}   | {{ not_implemented }}  | {{ work_partially }}    |
|                     | acl-sid             | {{ not_implemented }}   | {{ not_implemented }}  | {{ work_partially }}    |
|                     | filetype            | {{ fully_supported }}   | {{ work_partially }}   | {{ work_partially }}    |
|                     | contents            | {{ fully_supported }}   | {{ work_partially }}   | {{ work_partially }}    |
|                     | md5                 | {{ fully_supported }}   | {{ work_partially }}   | {{ work_partially }}    |
|                     | sha256              | {{ fully_supported }}   | {{ work_partially }}   | {{ work_partially }}    |
|                     | sha512              | {{ fully_supported }}   | {{ work_partially }}   | {{ work_partially }}    |
|                     | linked-to           | {{ fully_supported }}   | {{ not_automated }}    | {{ no_data }}           |
| **gossfile**        |                     | {{ fully_supported }}   | {{ work_partially }}   | {{ work_partially }}    |
| **group**           |                     | {{ fully_supported }}   | {{ fully_supported }}  | {{ work_partially }}    |
|                     | exists              | {{ fully_supported }}   | {{ fully_supported }}  | {{ work_partially }}    |
|                     | gid                 | {{ fully_supported }}   | {{ fully_supported }}  | {{ not_implemented }}   |
| **http**            |                     | {{ fully_supported }}   | {{ work_partially }}   | {{ work_partially }}    |
|                     | status              | {{ fully_supported }}   | {{ work_partially }}   | {{ work_partially }}    |
|                     | allow-insecure      | {{ fully_supported }}   | {{ work_partially }}   | {{ work_partially }}    |
|                     | no-follow-redirects | {{ fully_supported }}   | {{ work_partially }}   | {{ work_partially }}    |
|                     | timeout             | {{ fully_supported }}   | {{ not_automated }}    | {{ work_partially }}    |
|                     | request-headers     | {{ fully_supported }}   | {{ work_partially }}   | {{ work_partially }}    |
|                     | headers             | {{ fully_supported }}   | {{ work_partially }}   | {{ work_partially }}    |
|                     | body                | {{ fully_supported }}   | {{ work_partially }}   | {{ work_partially }}    |
|                     | username            | {{ fully_supported }}   | {{ not_automated }}    | {{ work_partially }}    |
|                     | password            | {{ fully_supported }}   | {{ not_automated }}    | {{ work_partially }}    |
| **interface**       |                     | {{ fully_supported }}   | {{ fully_supported }}  | {{ work_partially }}    |
|                     | exists              | {{ fully_supported }}   | {{ fully_supported }}  | {{ work_partially }}    |
|                     | addrs               | {{ fully_supported }}   | {{ fully_supported }}  | {{ work_partially }}    |
|                     | mtu                 | {{ fully_supported }}   | {{ fully_supported }}  | {{ work_partially }}    |
| **kernel-param**    |                     | {{ fully_supported }}   | {{ not_implemented }}  | {{ n_a }}               |
|                     | value               | {{ fully_supported }}   | {{ not_implemented }}  | {{ n_a }}               |
| **registry**        |                     | {{ n_a }}               | {{ n_a }}              | {{ work_partially }}    |
|                     | exists              | {{ n_a }}               | {{ n_a }}              | {{ work_partially }}    |
|                     | value               | {{ n_a }}               | {{ n_a }}              | {{ work_partially }}    |
|                     | type                | {{ n_a }}               | {{ n_a }}              | {{ work_partially }}    |
|                     | view                | {{ n_a }}               | {{ n_a }}              | {{ work_partially }}    |
| **mount**           |                     | {{ fully_supported }}   | {{ work_partially }}   | {{ work_partially }}    |
|                     | exists              | {{ fully_supported }}   | {{ fully_supported }}  | {{ fully_supported }}   |
|                     | opts                | {{ fully_supported }}   | {{ not_implemented }}  | {{ n_a }}               |
|                     | vfs-opts            | {{ fully_supported }}   | {{ not_implemented }}  | {{ n_a }}               |
|                     | source              | {{ fully_supported }}   | {{ fully_supported }}  | {{ n_a }}               |
|                     | filesystem          | {{ fully_supported }}   | {{ fully_supported }}  | {{ fully_supported }}   |
|                     | usage               | {{ fully_supported }}   | {{ fully_supported }}  | {{ fully_supported }}   |
| **matching**        |                     | {{ fully_supported }}   | {{ fully_supported }}  | {{ no_data }}           |
| **package**         |                     | {{ fully_supported }}   | {{ work_partially }}   | {{ not_implemented }}   |
|                     | installed           | {{ fully_supported }}   | {{ work_partially }}   | {{ not_implemented }}   |
|                     | versions            | {{ fully_supported }}   | {{ work_partially }}   | {{ not_implemented }}   |
| **pkg-baseline**    |                     | {{ fully_supported }}   | {{ n_a }}              | {{ n_a }}               |
|                     | installed           | {{ fully_supported }}   | {{ n_a }}              | {{ n_a }}               |
|                     | ignore              | {{ fully_supported }}   | {{ n_a }}              | {{ n_a }}               |
|                     | allow               | {{ fully_supported }}   | {{ n_a }}              | {{ n_a }}               |
|                     | versions            | {{ fully_supported }}   | {{ n_a }}              | {{ n_a }}               |
|                     | version-match       | {{ fully_supported }}   | {{ n_a }}              | {{ n_a }}               |
| **port**            |                     | {{ fully_supported }}   | {{ not_implemented }}  | {{ not_implemented }}   |
|                     | listening           | {{ fully_supported }}   | {{ not_implemented }}  | {{ not_implemented }}   |
|                     | ip                  | {{ fully_supported }}   | {{ not_implemented }}  | {{ not_implemented }}   |
| **process**         |                     | {{ fully_supported }}   | {{ work_partially }}   | {{ work_partially }}    |
|                     | running             | {{ fully_supported }}   | {{ fully_supported }}  | {{ work_partially }}    |
|                     | status              | {{ fully_supported }}   | {{ work_partially }}   | {{ not_implemented }}   |
|                     | user                | {{ fully_supported }}   | {{ fully_supported }}  | {{ work_partially }}    |
| **service**         |                     | {{ fully_supported }}   | {{ not_implemented }}  | {{ work_partially }}    |
|                     | enabled             | {{ fully_supported }}   | {{ not_implemented }}  | {{ work_partially }}    |
|                     | running             | {{ fully_supported }}   | {{ not_implemented }}  | {{ work_partially }}    |
|                     | runlevels           | {{ fully_supported }}   | {{ not_implemented }}  | {{ not_implemented }}   |
|                     | masked              | {{ work_partially }}    | {{ not_implemented }}  | {{ not_implemented }}   |
|                     | start-type          | {{ not_implemented }}   | {{ not_implemented }}  | {{ work_partially }}    |
|                     | delayed-start       | {{ not_implemented }}   | {{ not_implemented }}  | {{ work_partially }}    |
|                     | run-as              | {{ not_implemented }}   | {{ not_implemented }}  | {{ work_partially }}    |
|                     | dependencies        | {{ not_implemented }}   | {{ not_implemented }}  | {{ work_partially }}    |
|                     | display-name        | {{ not_implemented }}   | {{ not_implemented }}  | {{ work_partially }}    |
|                     | pid                 | {{ not_implemented }}   | {{ not_implemented }}  | {{ work_partially }}    |
| **user**            |                     | {{ fully_supported }}   | {{ fully_supported }}  | {{ work_partially }}    |
|                     | exists              | {{ fully_supported }}   | {{ fully_supported }}  | {{ work_partially }}    |
|                     | uid                 | {{ fully_supported }}   | {{ fully_supported }}  | {{ not_implemented }}   |
|                     | gid                 | {{ fully_supported }}   | {{ fully_supported }}  | {{ not_implemented }}   |
|                     | groups              | {{ fully_supported }}   | {{ fully_supported }}  | {{ work_partially }}    |
|                     | home                | {{ fully_supported }}   | {{ fully_supported }}  | {{ work_partially }}    |
|                     | shell               | {{ fully_supported }}   | {{ fully_supported }}  | {{ n_a }}               |

**`package:` on macOS reads Homebrew only** (Syver 0.24.0 or later): formulae
and casks it installed. Software installed another way reads as not installed,
and `version-constraint` orders only versions made of digits and dots with an
optional `_<revision>`. See [Homebrew (macOS)](package-versions.md#homebrew-macos).

**Not supported on macOS yet: `service:`, `port:`, `kernel-param:`, and
`mount:` `opts` and `vfs-opts`.** Each fails with an error that says so, such as
`service: not supported on macOS yet; Syver does not read launchd`, rather than
reading a value: before 0.25.0 every service read as disabled and stopped and
mount options as empty, so `running: false` or `not: {contain-element: ro}`
passed without anything being checked. See [macOS](macos.md#not-supported-on-macos-yet).

**`user:` `groups:` on macOS** lists every group the account is in, as
`id -Gn <name>` does: memberships held in Directory Services, such as `admin`,
and the groups macOS adds to every account, such as `everyone`. Check the groups
you care about with `contain-elements`; the full list holds groups specific to
one Mac. See [macOS](macos.md#what-works).

**`process:` on macOS** finds long-named processes of other users when Syver is
not run as root; earlier releases did not see them. See
[macOS](macos.md#what-works).

**`user:` `groups:` on Windows** lists the local groups the account belongs to,
plus its primary group, without a domain prefix. Other domain groups and logon
groups such as `Everyone` or `NETWORK` are not reported, so the list is the same
however syver is run. See [Windows](windows.md#what-works). Before 0.16.0 it failed for
the account running syver with `lookupGroupId: should be group account type, not
10`.

**`user:` `shell:` on Windows is not applicable.** A Windows account has no
login shell. The assertion fails with `unsupported operating system`, and that
will not change.

**`uid:` and `gid:` on Windows, on `file`, `user` and `group`, are not a missing
feature.** Windows identifies accounts and groups by SID (`S-1-5-21-...`), and
syver parses these attributes as integers. There is no integer to report, so no implementation could satisfy
them. They are listed as not implemented because that is the closest available
status, not because the work is pending.

`service:` `masked:` is systemd-only. On Linux hosts running sysv init, OpenRC
or upstart, and on every other platform, a spec that sets it fails with an error.

**`kernel-param:` on Windows.** There is no Windows equivalent -- no `/proc/sys`.
`value` returns an explicit `kernel-param is not supported on this platform`
error (before 0.25.0 it failed with an error naming a `\proc\sys` path). Use `registry:`
instead: most tunables `kernel-param:` would address on Linux have a
`HKLM\SYSTEM\CurrentControlSet\...` equivalent.

**`process: status` on Windows errors.** gopsutil has no Windows implementation
for this field, so every assertion fails with an error rather than passing on
an empty result, which it did before 0.12.0. See
[windows](windows.md#broken-with-a-known-cause).

On Windows, `process:` names must include the `.exe` suffix (e.g.
`process: httpd.exe:`, not `process: httpd:`) -- Windows process names as
reported by the OS always carry it, unlike Linux/macOS.

### macOS: behaviour changes in 0.25.0

A macOS spec that passed before may now fail where it was never being checked.

* `service:` `enabled`, `running` and `runlevels` fail with
  `service: not supported on macOS yet; Syver does not read launchd` (or, for
  `runlevels`, `service runlevels is not supported on this platform`). Earlier
  releases read every service as disabled and stopped, so `running: false`
  passed for a running service and `enabled: false` for a name that does not
  exist. `syver add service` now fails with the same error instead of writing
  `enabled: false` and `running: false`.
* `mount:` `opts` and `vfs-opts` fail with `mount: opts is not supported on
  macOS yet` (or `vfs-opts`). Earlier releases read them as empty, so a check
  that `/` is not read-only passed. `syver add mount` is unchanged: it never
  wrote the empty options.
* `kernel-param:` fails with `kernel-param: not supported on macOS yet; Syver
  does not read sysctl` instead of an error naming a `/proc/sys` path, and
  `syver add kernel-param` with it.
* `port:` fails with one line, `port: not supported on macOS yet; Syver does not
  read the socket table`, instead of `not implemented yet` four times.
* `user:` `shell` works; it failed with `invalid entry in /etc/passwd` for every
  account. `syver add user` now writes it.
* `user:` `groups` lists every group the account is in, as `id -Gn` does,
  including Directory Services memberships such as `admin` and groups macOS adds
  such as `everyone` and `localaccounts`. Earlier releases listed only the
  groups `/etc/group` names (`[staff]` for most accounts), so **a `consist-of`
  list, or a negative check such as `not: {contain-element: admin}`, can now
  fail**. A plain list, such as the ones `syver add user` wrote before this
  release, means "at least these" and still passes. A list `syver add user`
  writes now names every group, including ones specific to that Mac such as
  `com.apple.sharepoint.group.1`, so trim it to the groups you care about before
  using it on other Macs.
* `process:` finds processes of other users whose names are 15 characters or
  longer when Syver is not run as root, with `user` and `status`. Earlier
  releases did not see them (many system daemons, such as `diskarbitrationd`),
  so **`running: false` for such a process can now fail**. Run as root, a
  process whose command line does not start with its kernel name is named by
  the kernel name.
* `syver autoadd` no longer stops at the port and service types: it warns once
  per name for each and adds what it finds as the other types.

### Linux: behaviour changes in 0.25.0

* `user:` `shell` works on a host whose `/etc/passwd` has comment or blank
  lines, or a malformed or NIS line for another account; it failed with
  `invalid entry in /etc/passwd` for every account listed after such a line. A malformed line for
  the account itself is still an error, and now names the account.
* On such a host, `user:` `groups` of a directory account (LDAP, SSSD) comes
  from `id -G` and `getent group`, as on any other host. It came from
  `/etc/group` only.
* `user:` `groups` of a directory account no longer needs `/etc/group` to be
  readable.
* `syver add port` fails when Syver cannot read the host's listening sockets,
  instead of writing `listening: false`.
* `syver autoadd <process>` adds the process and warns when the sockets cannot
  be read, instead of stopping and writing nothing.

### Linux and macOS: behaviour changes in 0.24.0

* `package:` on a host where no package manager is detected (a Linux host
  with no recognised distribution and none of rpm, dpkg, apk or pacman found,
  or a Mac without Homebrew, and no `--package`) now fails every check with
  `could not detect Package type on this system, please use --package flag to
  explicitly set it`. Earlier releases reported every package as not
  installed there, so `installed: false` passed without checking anything. See
  [When no package manager is detected](package-versions.md#when-no-package-manager-is-detected).
* `package:` on a Mac with Homebrew checks Homebrew's formulae and casks.
  Earlier releases reported every package there as not installed. A `dpkg` or
  `rpm` that Homebrew installed is no longer taken for the package manager.

### Windows: behaviour changes since 0.11.0

The following used to silently pass, or silently write a placeholder value
into a `syver add`-generated spec, on Windows. Each of these now returns an
explicit error instead:

* `package: <name>: {installed: false}` -- Windows has no supported
  package-manager backend. `installed` and `versions` both fail with
  `could not detect Package type on this system, please use --package flag
  to explicitly set it`. `syver add package` **hard-fails** the same way
  (this differs from `file`, below, which only omits keys -- there is no
  honest "installed: unknown" to write for a package).
* `syver add file <path>` -- `owner`, `group` and `acl` are now **written from
  the file's security descriptor**. `mode`, `uid` and `gid` remain **omitted**
  rather than written as a fabricated `"-1"`: the first by decision (a POSIX mode
  derived from a DACL would be lossy and would let a cross-platform spec pass for
  the wrong reason) and the other two as a category mismatch, since Windows
  identifies accounts by SID. `syver add` still exits 0.
  `acl-sid` is deliberately not emitted -- it is the locale-proof form and
  switching to it is an explicit edit. See
  [windows](windows.md#what-works).
* `registry: <key>: {exists: false}` -- a key that exists but could not be
  read (e.g. `ERROR_ACCESS_DENIED`) now errors, instead of being reported as
  absent. A genuinely absent key still reports `exists: false` as before.
* `service: <name>: {enabled: false}` / `{running: false}` -- a service that
  does not exist now errors, instead of being reported as disabled/not
  running. Detection does not depend on English-language Windows output.
* `syver add service <name>` -- **hard-fails** for a service that does not
  exist, rather than writing a plausible `enabled: false` block for a name
  that was never there. This is the same shape as `package` above, and the
  opposite of `file`, which only omits keys.
* `service:` on Windows reads the Service Control Manager rather than shelling
  out to PowerShell, and adds `start-type`, `delayed-start`, `run-as`,
  `dependencies`, `display-name` and `pid`. `enabled: true` now holds for a
  service whose start type is `boot` or `system`; it previously reported false for
  both. The SCM is opened with read-only access rights so the check still works
  for a non-administrator.
* `user: <name>: {exists: false}`, `group:` and `interface:` -- these now
  distinguish "the lookup ran and found nothing" from "the lookup could not
  run". The first still reports `exists: false` exactly as before; the second
  now errors instead of being reported as absent. On a domain-joined host an
  unreachable domain controller is the case that changes: a spec asserting a
  user is absent used to pass when the lookup had simply failed. This fix is
  not Windows-specific -- the code is in untagged files and applies
  everywhere -- but Windows is where the two cases come apart in practice.

In 0.25.0:

* `syver add port` fails with `not implemented yet` instead of writing
  `listening: false`: Windows cannot read the socket table.
* `syver autoadd <process>` adds the process without its listening ports, and
  warns, instead of stopping and writing nothing.
* `syver autoadd` with a name that is not a Windows service no longer stops with
  `service not found`: the service type is skipped and the other types are
  tried. A name that matches nothing ends with `autoadd found no resource
  matching "<name>"`. A group name, a local account name and a file path still
  stop `autoadd`; see [Windows](windows.md#autoadd-on-windows).
* `kernel-param:` `value` fails with `kernel-param is not supported on this
  platform (no /proc/sys); on Windows use registry: instead` instead of an
  error naming a `\proc\sys` path.

If you have existing Windows specs, re-run them after upgrading: a spec that
passed before may now fail where it was never actually being checked.

## Commands support matrix

| Test       | Linux                 | macOS                   | Windows                 |
|:-----------|-----------------------|-------------------------|-------------------------|
| `add`      | {{ fully_supported }} | {{ work_partially }}    | {{ work_partially }}    |
| `autoadd`  | {{ fully_supported }} | {{ work_partially }}    | {{ work_partially }}    |
| `help`     | {{ fully_supported }} | {{ work_partially }}    | {{ work_partially }}    |
| `render`   | {{ fully_supported }} | {{ fully_supported }}   | {{ no_data }}           |
| `serve`    | {{ fully_supported }} | {{community_supported}} | {{community_supported}} |
| `validate` | {{ fully_supported }} | {{ work_partially }}    | {{ work_partially }}    |

`command:` `timeout` on **Windows** moved from *not automated* to *partially
tested* in 0.12.0: `util/procgroup_windows_test.go` asserts both that a
timed-out command's grandchild is terminated and that a succeeding command's
background child is not, and the `windows-latest` leg of `golangci.yaml` runs
`make test`, which passes no `-short`, so both execute in CI. The macOS cell is
unchanged: nothing there tests timeout expiry. No fixture on any platform
asserts what happens when a budget runs out, which is why this is *partially*
tested rather than fully.

The macOS and Windows cells above are measured from CI, not estimated.
**macOS in CI means Apple silicon only.** `macos-latest` is arm64, so CI runs
the `darwin-arm64` fixtures; the `darwin-amd64` set is the same fixtures naming
the Intel binary, run by hand on an Intel Mac and by nothing in CI. Every
`add`, `help`, `serve` and `validate` cell describes a lane that runs for every
pull request, and every push to `main` or `devel`, that changes more than
documentation, and passes. `autoadd` is *partial* on both. On macOS it adds processes
without their ports, users and groups, with a warning for the port and service
types (fixture: `autoadd launchd` and `autoadd _www`). On Windows it adds
services and processes, the latter without their ports, and reports a name that
matches nothing; a group name, a local account name and a file path still stop
it (fixture: `autoadd svchost.exe` and `autoadd nosuchthing9`). `render` has a
fixture on macOS only.

**Check rather than trust this table.** The workflow derives its target from
`go env`, so reading the workflow tells you a lane is wired up, not that it ran.
Read the job log:

```bash
gh run list --branch main --workflow=golangci.yaml --limit 1
# then, in the "Integration tests (macos-latest)" and "(windows-latest)" jobs,
# look for these lines:
#   test-int-validate-<os>-<arch>   ... <os>-<arch>: N fixtures, N assertions, N skipped
#   test-int-serve-<os>-<arch>      ... serve tests passed
```

### `command` testing notes

Run all of the `darwin`/`windows` integration tests:

```bash
make test-int-validate-darwin-amd64
make test-int-validate-windows-amd64
```

Those targets build the binary first, so they need Go. On an Intel Mac without
Go, put the release binary at `release/syver-darwin-amd64` in a checkout and
run the scripts directly:

```bash
bash integration-tests/run-validate-tests.sh darwin-amd64
bash integration-tests/run-serve-tests.sh darwin-amd64
```

`make test-int-darwin-all` runs both the amd64 and the arm64 sets and builds
both binaries, so it needs Go, and it cannot pass on an Intel Mac, which cannot
run the arm64 binary.

The script finds all goss spec files within `integration-tests` then filters to just ones matching the passed OS-name,
then runs `validate` against them.

### Command: `serve`

This is a special-case test since it requires a persistent process,
then to make the http request, then to tear down the process.

#### macOS `serve`

```bash
make "test-int-serve-darwin-amd64"
```

#### Windows `serve`

```bash
make "test-int-serve-windows-amd64"
```

## Host identity

How each platform works out the `host` block of `json`, `structured` and
`junit` output. [Host identity](host-identity.md) explains the fields and how
to set them.

| | Linux | macOS | Windows |
| :-- | :-- | :-- | :-- |
| id sources, in order | `--host-id`; `/etc/machine-id`, then `/var/lib/dbus/machine-id`; the DMI system UUID (root only, never in a container); the host name | `--host-id`; the platform UUID (`IOPlatformUUID`); the host name | `--host-id`; `MachineGuid`; the SMBIOS system UUID (any user, never in a container); the host name |
| Network interfaces counted | hardware-backed: wired always, wireless only with a globally administered address | `en*` with a globally administered address, except the Apple T2 chip's internal interface | hardware interfaces: wired always, Wi-Fi only with a globally administered address |
| Container detection | `/.dockerenv`, `/run/.containerenv`, a `container` environment variable, `KUBERNETES_SERVICE_HOST`, or a container runtime's cgroup v1 path | never: a Linux container on a Mac reports as Linux | the `ContainerType` registry value |
| Same id as root and as another user | yes when the host has a machine-id; otherwise root uses the DMI UUID and other users the host name | yes | yes |
| How it is tested | the rules run as unit tests on every platform against a test file tree | unit tests, and a test on the `macos-latest` CI runner that reads the real platform UUID | unit tests, and a test on the `windows-latest` CI runner that reads the real `MachineGuid` and network adapters |

On other operating systems the id is `--host-id` or the host name, and the
fingerprint uses the host name only.

## FIPS 140-3

Which platforms have a published `-fips` binary, and whether
`GODEBUG=fips140=on` turns FIPS 140-3 mode on for a binary running there. See
[FIPS 140-3](fips.md) for both.

<!-- example: fips-platforms-table -->
| OS | `-fips` binary published | `GODEBUG=fips140=on` turns the mode on |
| :-- | :-- | :-- |
| Linux | yes, amd64 and arm64 | yes |
| macOS | no, [build your own](fips.md#building-your-own) | yes |
| Windows | yes, amd64 | yes |

## Contributing

The current integration test approach is only appropriate for validating `linux` binaries against `linux` OS/arch combinations.

Validating `macOS` and `Windows` binaries requires native runners on those platforms in GitHub Actions.
Because neither platform uses the Linux Docker integration-test containers,
assertions are limited to the state of the CI hosts, where we rely on that being predictable.

You can find goss-files that are used to populate this matrix within `integration-tests/syver/{darwin|windows}/{test}.goss.yaml`.
Where a feature does note work the same as linux, it is commented.
The intent is to end up with a set of running-and-passing tests.
