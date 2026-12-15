# Package versions

A [`package:`](gossfile.md#package) check can require a minimum version, or a
range of versions, with the `version-constraint:` matcher under `versions:`.
Versions are ordered the way the host's own package manager orders them, so
Alpine's `8.5.0-r0`, a RHEL `el9_5` release and a Debian epoch all compare the
way `apk`, `rpm` and `dpkg` compare them.

## Requiring a version

`version-constraint:` takes an operator and a version. This check passes on an
Alpine host with `curl` `8.5.0-r0` installed:

```yaml
--8<-- "examples/package-versions/apk-minimum.yaml:spec"
```

```console
$ syver validate
..

Total Duration: 0.002s
Count: 2, Failed: 0, Skipped: 0
```

`version-constraint` needs Syver 0.24.0 or later. Put `syver-version: 0.24.0`
at the top of the file, as above, so an older Syver stops with a message
saying which release the file needs instead of failing the check (see
[Running a spec on an older Syver](#running-a-spec-on-an-older-syver)).

## Syntax

| Operator | Holds when the installed version is |
| --- | --- |
| `>=` | the same as or newer than the version |
| `>` | newer than the version |
| `<=` | the same as or older than the version |
| `<` | older than the version |
| `=` or `==` | the same as the version |
| `!=` | not the same as the version |

* Comparisons separated by spaces must all hold: `">= 1.2 < 2"` is 1.2 or
  newer and older than 2.
* `||` separates groups, and any one group may hold: `"< 1.0 || >= 2.0"`.
  Spaces around `||` are optional.
* Every comparison needs an operator. `8.5.0` on its own is an error; write
  `= 8.5.0` for one exact version.
* There are no wildcards, no `1.2.x`, and no `^` or `~` range operators. In
  rpm and Debian versions `~` and `^` are characters of the version itself
  (`1.0~rc1`), so they cannot also be operators.
* `=` means "orders the same", not "is the same text". rpm orders `1.0` and
  `1.00` the same, so `= 1.0` holds for `1.00` there.
* A constraint is at most 1024 bytes, with at most 16 comparisons, and each
  version at most 256 bytes.
* Each version must be one the host's package manager accepts (see
  [How each package manager orders versions](#how-each-package-manager-orders-versions)).
  A version it does not accept is an error before anything is compared.

A range:

```yaml
--8<-- "examples/package-versions/range.yaml:spec"
```

```console
$ syver validate
..

Total Duration: 0.002s
Count: 2, Failed: 0, Skipped: 0
```

Either of two ranges, here the patched 1.1.1 branch or 3.0.13 and later:

```yaml
--8<-- "examples/package-versions/alternative.yaml:spec"
```

```console
$ syver validate
..

Total Duration: 0.002s
Count: 2, Failed: 0, Skipped: 0
```

A version without an operator is an error, and the check fails:

```yaml
--8<-- "examples/package-versions/no-operator.yaml:spec"
```

```console
$ syver validate
.F

Failures/Skipped:

Package: curl: version:
Error
    version-constraint "8.5.0": at column 1: "8.5.0" has no operator; use "=" for an exact version

Total Duration: 0.002s
Count: 2, Failed: 1, Skipped: 0
```

The constraint must be a string, in quotes. A number, such as a bare `8`, or
a list is an error:

```yaml
--8<-- "examples/package-versions/not-a-string.yaml:spec"
```

```console
$ syver validate
.F

Failures/Skipped:

Package: curl: version:
Error
    syntax error: invalid 'version-constraint' argument. Expected string value, but received: int: 8

Total Duration: 0.002s
Count: 2, Failed: 1, Skipped: 0
```

`version-constraint` orders package versions, so it is valid only under a
`package:` check's `versions:`. Anywhere else, such as `matching:`, a
command's `stdout:` or a file's `contents:`, it is an error, never a pass:

```yaml
--8<-- "examples/package-versions/outside-package.yaml:spec"
```

```console
$ syver validate
F

Failures/Skipped:

Matching: curl version: matches:
Error
    syntax error: version-constraint orders package versions and is valid only under package: versions

Total Duration: 0.002s
Count: 1, Failed: 1, Skipped: 0
```

For semantic versions outside `package:`, use
[`semver-constraint`](gossfile.md#semver-constraint).

## Which installed versions are checked

A package can have more than one version installed at once, such as several
kernels, or one build per architecture. **Every installed version must satisfy
the constraint.** Here an older kernel is still installed, so the check fails:

```yaml
--8<-- "examples/package-versions/all-installed.yaml:spec"
```

```console
$ syver validate
.F

Failures/Skipped:

Package: kernel-core: version:
Expected
    ["5.14.0-503.el9","5.14.0-611.el9"]
to satisfy version constraint (ordered by rpm)
    ">= 5.14.0-611.el9"

Total Duration: 0.002s
Count: 2, Failed: 1, Skipped: 0
```

To require only that at least one installed version satisfies it, put the
constraint under `contain-element:`:

```yaml
--8<-- "examples/package-versions/any-installed.yaml:spec"
```

```console
$ syver validate
..

Total Duration: 0.002s
Count: 2, Failed: 0, Skipped: 0
```

Under `contain-element:` the check passes as soon as one version satisfies
the constraint, even if another installed version cannot be ordered at all.

**`not:` around a constraint means "at least one installed version does not
satisfy it".** That is not the same as "no installed version is vulnerable".
This check passes, because one installed version is not older than
`1.5.2-6`, even though `1.5.0-1` is still installed:

```yaml
--8<-- "examples/package-versions/not-trap.yaml:spec"
```

```console
$ syver validate
..

Total Duration: 0.002s
Count: 2, Failed: 0, Skipped: 0
```

Write the version you require, not the one you want to rule out. The same
host fails this check, as it should:

```yaml
--8<-- "examples/package-versions/positive.yaml:spec"
```

```console
$ syver validate
.F

Failures/Skipped:

Package: libpam-runtime: version:
Expected
    ["1.5.0-1","1.5.3-5"]
to satisfy version constraint (ordered by dpkg)
    ">= 1.5.2-6"

Total Duration: 0.002s
Count: 2, Failed: 1, Skipped: 0
```

## How each package manager orders versions

Syver asks the host's own tool to order two versions, so the answers are the
package manager's own. The tables below show some of them: `result` says how
`a` orders against `b`, and `refused` means the tool rejects one of the
versions or warns that it is invalid, which Syver treats as an error.

These are the answers for two whole versions. A constraint version written
without a release is compared with the installed version's upstream part only;
see [Releases](#releases-no-release-means-upstream-only).

The installed versions Syver checks are exactly what
[`syver add package <name>`](cli.md#add) writes into a spec, so the quickest way
to see how to write a version for a host is to add the package there.

### rpm

Used on RHEL, Fedora, Rocky, AlmaLinux, Amazon Linux and SUSE. Syver reads a
package's versions as

```console
rpm -q --qf '%|EPOCH?{%{EPOCH}:}:{}|%{VERSION}-%{RELEASE}\n' openssl-libs
```

which writes an epoch only when the package has one, as in
`1:3.5.9-1.el9_9`. Syver compares the epoch itself and asks rpm only about
the rest, so these are the answers on every rpm release, from rpm 4.14 (RHEL 8,
SUSE 15) to rpm 6. On rpm 4.14, asking `rpm.vercmp` about two whole versions
directly can answer differently: it orders `1:1.0` below `2.0`.

<!-- example: pv-order-rpm -->
| a | b | result |
| --- | --- | --- |
| `1:1.0` | `2.0` | newer |
| `1.0~rc1` | `1.0` | older |
| `1.0^git1` | `1.0` | newer |
| `1.0^git1` | `1.0.1` | older |
| `3.2.2-6.el9_5` | `3.2.2-6.el9` | newer |
| `1.10` | `1.9` | newer |
| `1.0` | `1.00` | same |

An epoch (`1:`) outranks everything after it; `~` sorts before the version
without it, so a release candidate comes before the release; `^` sorts after
it but before the next version; parts compare as numbers, not as text.

### dpkg

Used on Debian and Ubuntu. Syver reads a package's versions as

```console
dpkg-query -W -f '${Status} ${Version}\n' openssh-server
```

and uses a version only when its status is `install ok installed` (or
`hold ok installed`); a package that was removed but left its configuration
behind reads as not installed.

<!-- example: pv-order-dpkg -->
| a | b | result |
| --- | --- | --- |
| `1:2.39.5-0+deb12u1` | `2.39.6-1` | newer |
| `2.39.5-0+deb12u2` | `2.39.5-0+deb12u1` | newer |
| `1.0~rc1` | `1.0` | older |
| `5.1-6ubuntu1.10` | `5.1-6ubuntu1.9` | newer |
| `1.0.a` | `1.0.1` | newer |
| `1.0_alpha1` | `1.0` | refused |

dpkg sorts letters after the end of a part, so `1.0.a` is newer than `1.0.1`,
unlike every other package manager here. `_` is not a character of a Debian
version: dpkg warns that `1.0_alpha1` has bad syntax, and Syver treats the
warning as an error.

### apk

Used on Alpine. Syver reads a package's versions as

```console
apk version curl
```

<!-- example: pv-order-apk -->
| a | b | result |
| --- | --- | --- |
| `8.5.0-r1` | `8.5.0-r0` | newer |
| `1.0_alpha1` | `1.0` | older |
| `1.0_rc1` | `1.0` | older |
| `1.0_p1` | `1.0` | newer |
| `1.01` | `1.1` | older |
| `1.0~abc123` | `1.0` | newer |

apk has no epochs. `_alpha`, `_beta`, `_pre` and `_rc` sort before the
release and `_p` after it; a leading zero in a part counts, so `1.01` is older
than `1.1`. `~` is not part of an apk version, except as the commit suffix
apk-tools 3 writes (`1.0~abc123`). apk-tools 2 and 3 disagree on a few
unusual pairs, such as `1.0` against `1.00`; neither is in these tables.

### pacman

Used on Arch Linux. Syver reads a package's versions as

```console
pacman -Q bash
```

<!-- example: pv-order-pacman -->
| a | b | result |
| --- | --- | --- |
| `1:1.0-1` | `2.0-1` | newer |
| `1.0-2` | `1.0-1` | newer |
| `1.0-1` | `1.0` | same |
| `1.0a` | `1.0` | older |
| `1.0~rc1` | `1.0` | newer |

pacman reads a letter after a number as a pre-release, so `1.0a` is older
than `1.0`, and `~` sorts after the version, unlike rpm and dpkg.

### The same two versions, different answers

<!-- example: pv-order-compare -->
| a | b | rpm | dpkg | apk | pacman |
| --- | --- | --- | --- | --- | --- |
| `8.5.0-r0` | `8.5.0` | newer | newer | newer | same |
| `1.0a` | `1.0` | newer | newer | newer | older |
| `1.0_alpha1` | `1.0` | newer | refused | older | newer |
| `1.01` | `1.1` | same | same | older | same |

Write versions the way this host's package manager prints them, and order
them the way it does.

## Epochs

An epoch is a number and a colon at the start of a version, as in
`1:3.5.9-1.el9_9`. It outranks everything after it: rpm, dpkg and pacman all
order `1:1.0` above `2.0`, and so `1:3.5.9` above `3.6.0`. Distributions add one when upstream renumbers,
so the installed `openssl-libs` on RHEL 9 is `1:3.5.9-1.el9_9`.

So that `">= 3.6.0"` cannot pass on that host by accident, **a constraint
version without an epoch, against a package installed with a non-zero epoch,
is an error** that names both:

```yaml
--8<-- "examples/package-versions/rpm-epoch-error.yaml:spec"
```

```console
$ syver validate
.F

Failures/Skipped:

Package: openssl-libs: version:
Error
    openssl-libs is installed as 1:3.5.9-1.el9_9 (epoch 1); write the epoch in the constraint, e.g. ">= 1:3.6.0"

Total Duration: 0.002s
Count: 2, Failed: 1, Skipped: 0
```

Write the epoch, and the check orders the versions. 3.5.9 is older than
3.6.0, so this check fails on that host, correctly:

```yaml
--8<-- "examples/package-versions/rpm-epoch-fixed.yaml:spec"
```

```console
$ syver validate
.F

Failures/Skipped:

Package: openssl-libs: version:
Expected
    ["1:3.5.9-1.el9_9"]
to satisfy version constraint (ordered by rpm)
    ">= 1:3.6.0"

Total Duration: 0.002s
Count: 2, Failed: 1, Skipped: 0
```

An epoch in the constraint against a package installed without one compares
as usual; `0:` is the same as no epoch:

```yaml
--8<-- "examples/package-versions/epoch-zero.yaml:spec"
```

```console
$ syver validate
..

Total Duration: 0.002s
Count: 2, Failed: 0, Skipped: 0
```

The epoch rule applies to rpm, dpkg and pacman. apk has no epochs.

## Releases: no release means upstream only

Most versions end in a release (or revision): the distribution's own build
number. A constraint version written **without a release compares with the
installed version's upstream part only**, on every package manager. So
`= 8.5.0` means "upstream 8.5.0, any build", and `> 8.5.0` excludes every 8.5.0
build.

| Package manager | The release is |
| --- | --- |
| rpm | what follows the last `-` (`5.1.8-9.el9`) |
| dpkg | the revision, after the last `-` (`5.2.37-2+b10`); a Debian native version has none |
| apk | a trailing `-r` and digits (`8.5.0-r3`) |
| pacman | what follows the last `-` (`5.3.20-1`) |

`= 8.5.0` passes on `8.5.0-r3`:

```yaml
--8<-- "examples/package-versions/release-upstream.yaml:spec"
```

```console
$ syver validate
..

Total Duration: 0.002s
Count: 2, Failed: 0, Skipped: 0
```

`> 8.5.0` fails on any build of 8.5.0:

```yaml
--8<-- "examples/package-versions/release-newer.yaml:spec"
```

```console
$ syver validate
.F

Failures/Skipped:

Package: curl: version:
Expected
    ["8.5.0-1.el9"]
to satisfy version constraint (ordered by rpm)
    "> 8.5.0"

Total Duration: 0.002s
Count: 2, Failed: 1, Skipped: 0
```

A constraint version with a release compares the whole version, so
`>= 8.5.0-2` fails on `8.5.0-1`:

```yaml
--8<-- "examples/package-versions/release-full.yaml:spec"
```

```console
$ syver validate
.F

Failures/Skipped:

Package: curl: version:
Expected
    ["8.5.0-1"]
to satisfy version constraint (ordered by dpkg)
    ">= 8.5.0-2"

Total Duration: 0.002s
Count: 2, Failed: 1, Skipped: 0
```

## When no package manager is detected

Syver detects the package manager when it starts (see
[Choosing the package manager](#choosing-the-package-manager-package)). When
it detects none, that is when it recognises no supported distribution and
finds none of `dpkg`, `rpm`, `apk` and `pacman` on `PATH`, and no `--package`
is given, every `package:` check fails with

```text
could not detect Package type on this system, please use --package flag to explicitly set it
```

Before Syver 0.24.0 such a host reported every package as not installed, so
`installed: false` passed without checking anything.

`syver add package` fails there with the same error. `syver autoadd` adds no
package there and still tries the name as every other type.

```yaml
--8<-- "examples/package-versions/no-manager.yaml:spec"
```

```console
$ syver validate
F

Failures/Skipped:

Package: telnetd: installed:
Error
    could not detect Package type on this system, please use --package flag to explicitly set it

Total Duration: 0.002s
Count: 1, Failed: 1, Skipped: 0
```

To fix a check that now fails:

* **The host has a supported package manager that was not detected.** Name it:

    ```console
    syver --package dpkg validate
    ```

* **The host has no package manager.** The check cannot be answered there.
  Leave it out on those hosts, for example with a
  [template](gossfile.md#templates) or a [discovery](gossfile.md#discovery)
  test, or check what you actually care about another way. Here, that the
  telnet daemon is not on the host:

    ```yaml
    --8<-- "examples/package-versions/no-manager-file.yaml:spec"
    ```

!!! warning
    A package manager that is detected, or named with `--package`, but whose
    tool is missing or is only a stand-in, still reads every package as not
    installed, so `installed: false` proves nothing there. That happens, for
    example, with the `rpm` applet some BusyBox builds carry, a Debian-based
    image without `dpkg-query`, or `--package rpm` on a host without `rpm`.
    Where that is possible, check that the tool itself is there, with a
    `file:` or `command:` check, before relying on `installed: false`.

## Choosing the package manager: `--package`

`--package` names the package manager every `package:` check uses: `apk`,
`dpkg`, `pacman` or `rpm` (see [`--package`](cli.md#global-options)). Without
it, Syver detects one:

1. From the distribution: Ubuntu and Debian use dpkg; RHEL and its relatives,
   and Amazon Linux, rpm; Alpine apk; Arch pacman.
2. Otherwise, the first of `dpkg`, `rpm`, `apk` and `pacman` found on `PATH`.
3. Otherwise none, and `package:` checks fail as above.

A value `--package` does not know is ignored, and detection runs instead.
Windows has no package manager Syver can read; see
[Windows](windows.md).

## Running a spec on an older Syver

Syver releases before 0.24.0 do not know `version-constraint`:

| Spec | Syver 0.20.0 to 0.23.0 | Syver before 0.20.0 |
| --- | --- | --- |
| No `syver-version:` | `syntax error: unknown matcher: version-constraint`; the check fails, exit status 1 | the same |
| `syver-version: 0.24.0` | stops before checking anything: `requires syver 0.24.0 or later`, exit status 78 | ignores `syver-version:` (recent releases warn that it is an unknown key), then the same as without it |

Without `syver-version:`, Syver 0.23.0 reports the matcher:

```yaml
--8<-- "examples/package-versions/older-release.yaml:spec"
```

```console
$ syver -g older-release.yaml validate
.F

Failures/Skipped:

Package: busybox: version:
Error
    syntax error: unknown matcher: version-constraint

Total Duration: 0.002s
Count: 2, Failed: 1, Skipped: 0
```

With it, Syver 0.23.0 stops:

```yaml
--8<-- "examples/package-versions/older-release-version.yaml:spec"
```

```console
$ syver -g older-release-version.yaml validate
Error: older-release-version.yaml requires syver 0.24.0 or later (syver-version: 0.24.0); this is syver 0.23.0
```

## Moving from `semver-constraint:`

[`semver-constraint`](gossfile.md#semver-constraint) reads versions as
semantic versions, and package versions are not. It gives wrong answers, or
errors, on the versions distributions ship. Alpine's `8.5.0-r0` reads as a
pre-release of 8.5.0, so it fails `>=8.5.0`:

```yaml
--8<-- "examples/package-versions/semver-before-alpine.yaml:spec"
```

```console
$ syver validate
.F

Failures/Skipped:

Package: curl: version:
Expected
    ["8.5.0-r0"]
to satisfy semver constraint
    ">=8.5.0"

Total Duration: 0.002s
Count: 2, Failed: 1, Skipped: 0
```

A RHEL release with an `_` (`el9_5`), and a Debian epoch, are not semantic
versions at all, so the check errors:

```yaml
--8<-- "examples/package-versions/semver-before-rhel.yaml:spec"
```

```console
$ syver validate
.F

Failures/Skipped:

Package: authselect: version:
Error
    expected a single or list of semver valid version(s).  Got:
        <[]string | len:1, cap:1>: ["1.2.6-2.el9_5"]

Total Duration: 0.002s
Count: 2, Failed: 1, Skipped: 0
```

```yaml
--8<-- "examples/package-versions/semver-before-debian.yaml:spec"
```

```console
$ syver validate
.F

Failures/Skipped:

Package: openssh-server: version:
Error
    expected a single or list of semver valid version(s).  Got:
        <[]string | len:1, cap:1>: ["1:9.2p1-2+deb12u5"]

Total Duration: 0.002s
Count: 2, Failed: 1, Skipped: 0
```

Replace `semver-constraint: ">1.2.6-1"` with the first version you accept:
`">= 1.2.6-2"`, or `"> 1.2.6"` for any newer upstream version:

```yaml
--8<-- "examples/package-versions/migrate-rhel-after.yaml:spec"
```

```console
$ syver validate
..

Total Duration: 0.002s
Count: 2, Failed: 0, Skipped: 0
```

A list of known-bad versions under `not:` passes unless every version in the
list is installed, so it passes with a known-bad version installed. This
passes with `1.7.0-5` installed:

```yaml
--8<-- "examples/package-versions/migrate-list-before.yaml:spec"
```

```console
$ syver validate
..

Total Duration: 0.002s
Count: 2, Failed: 0, Skipped: 0
```

Replace it with the first fixed version. The same host fails, as it should:

```yaml
--8<-- "examples/package-versions/migrate-list-after.yaml:spec"
```

```console
$ syver validate
.F

Failures/Skipped:

Package: libpam-runtime: version:
Expected
    ["1.7.0-5"]
to satisfy version constraint (ordered by dpkg)
    ">= 1.7.0-6"

Total Duration: 0.002s
Count: 2, Failed: 1, Skipped: 0
```

A `command:` that pipes `rpm -q` through `sort -V` becomes a `package:` check
with a `version-constraint`: `sort -V` orders neither rpm's nor dpkg's way.

`semver-constraint` stays the right matcher for semantic versions outside
`package:`, such as an application's `--version` output under `matching:`.

## `pkg-baseline` uses the same ordering

[`pkg-baseline`](gossfile.md#pkg-baseline) with `version-match: newer` orders
versions with the same package manager tools and the same per-manager rules
as `version-constraint`, without the epoch and release rules: it compares the
recorded and installed versions as the package manager prints them.
