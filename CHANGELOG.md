# Changelog

## 0.25.0 based on krameff/goss v0.6.0 - macOS checks no longer pass unchecked, `port:` works on Windows

- macOS checks no longer pass when Syver cannot read the answer
  - `service:` on macOS now fails with an error saying it is not supported
    yet. Earlier releases read every service as disabled and stopped, so
    `running: false` passed for a running service and `enabled: false` for a
    name that does not exist. `syver add service` now fails instead of writing
    those values
  - `mount:` `opts` and `vfs-opts` on macOS now fail with an error. Earlier
    releases read them as empty, so a check that `/` is not read-only passed.
    `exists`, `source`, `filesystem` and `usage` are unchanged
  - `user:` `shell` works on macOS; it failed for every account. `groups`
    lists every group the account is in, as `id -Gn` does, including
    memberships held in Directory Services such as `admin` and groups macOS
    adds such as `everyone`. Earlier releases listed only the groups
    `/etc/group` names, so a `consist-of` list, or a negative check such as
    `not: {contain-element: admin}`, can now fail. A plain list, such as the
    ones `syver add user` wrote before this release, means "at least these"
    and still passes. A list `syver add user` writes now names every group,
    including ones specific to that Mac such as
    `com.apple.sharepoint.group.1`, so trim it to the groups you care about
    before using it on other Macs
  - `process:` on macOS finds processes with long names that belong to
    another user when Syver is not run as root. Earlier releases did not see
    them, so `running: false` passed for them
  - `kernel-param:` and `port:` still fail on macOS, now with a message that
    says so instead of a `/proc` path or four "not implemented yet" lines.
    See macOS in the documentation
  - On every platform, `syver add port` fails when Syver cannot read the
    host's listening sockets, instead of writing `listening: false`; on macOS
    that is every time. `syver autoadd <process>` now adds the
    process and warns when the sockets cannot be read, instead of stopping
    and writing nothing
  - `syver autoadd` no longer stops at a type the platform cannot read: on
    macOS it warns that ports and services are not supported yet and adds the
    rest
  - On Linux, `user:` `shell` works on a host whose `/etc/passwd` has comment
    or blank lines; it failed for every account listed after such a line. On
    Windows, `kernel-param:` `value` now fails with "kernel-param is not
    supported on this platform" instead of a path
- `mount:` can check that a path is not a mount point
  - `exists: false` on a path that is not a mount point now passes, on Linux
    and macOS, and on Windows for a drive letter that is not in use (Windows
    `mount:` checks drive letters only; a folder path is still an error).
    Earlier
    releases failed it with "mountpoint not found", so no spec could assert
    that a path is not mounted. `exists: true` on such a path now fails as an
    ordinary check, and the other attributes are skipped, as they are for a
    missing file. A mount that cannot be read still fails with an error
- Windows: `port:` works, and `autoadd` and account names of the other kind no
  longer fail
  - `port:` `listening`, `ip` and `pid` agree with `netstat -ano`, for an
    administrator or a standard user. Earlier releases failed every `port:`
    check with `not implemented yet`, `syver add port` wrote `listening:
    false` for every port, and `syver autoadd <process>` stopped and wrote
    nothing
  - A program listening on all addresses in both families counts for both
    `tcp:N` (`0.0.0.0`) and `tcp6:N` (`::`), as on Linux. Where a `tcp6:N` or
    `udp6:N` answer would depend on whether an IPv4 socket is really IPv6 on
    an IPv4-mapped address, which Windows does not say, the check fails with
    `unable to confirm`
  - A socket table Windows does not return fails every `port:` check with an
    error naming it
  - `syver autoadd` stopped for the name of every running process, such as
    `svchost.exe`, because it could not read the socket table, and for most
    other names that were not a Windows service with "service not found";
    either way it wrote nothing. A process name is now added with its
    listening ports, a group or account name is added as the kind of account
    it is, and a name that matches nothing reports that. A file path still
    fails; see Windows in the documentation
  - `user:` and `group:` read a name that belongs to the other kind of
    account as absent, so `user: Administrators: {exists: false}` and
    `group: Administrator: {exists: false}` pass. Earlier releases failed
    them with "should be user account type" or "should be group account
    type", and `syver add user` with a group name, or `syver add group` with
    an account name, failed instead of writing `exists: false`
- dependencies
  - `urfave/cli/v3` to 3.16.2 (was 3.15.2), the command-line parser. The
    script from `syver completion pwsh` completes the word at the cursor and
    offers only the completions that start with it. The earlier script ran
    the line typed so far through `Invoke-Expression` when Tab was pressed,
    so a `$(...)` on it ran. Help, flags and exit codes are unchanged
  - `tidwall/gjson` to 1.22.1 (was 1.21.3), which reads `gjson:` paths. A
    `%` or `!%` pattern in a path does less work before giving up on a
    pattern too complex to finish, and reads it as not matching
  - `onsi/gomega` to 1.47.3 (was 1.46.0), behind the matchers. Check results
    and output are unchanged
- The release build uses GoReleaser 2.20.5 (was 2.20.3), which keeps more
  kinds of secret out of its build logs. The released files are unchanged
- The FIPS 140-3 builds are unchanged: they are still built with the Go
  Cryptographic Module v1.26.0 (CMVP certificate #5581)

## 0.24.0 based on krameff/goss v0.6.0 - signing, FIPS builds, host identity and package versions

- `pkg-baseline` orders package versions correctly on every rpm
  - `version-match: newer` ordered rpm versions wrongly on rpm older than
    4.16 (RHEL 8, SUSE 15) when they differed in epoch or in the number of
    version parts, so an older installed package could pass and a newer one
    fail. Versions are now ordered the same way on every rpm release
  - A recorded Debian version that dpkg itself rejects is now an error
    instead of being compared
- FIPS 140-3 builds
  - New `syver-linux-amd64-fips`, `syver-linux-arm64-fips` and
    `syver-windows-amd64-fips.exe` binaries are built with the Go
    Cryptographic Module v1.26.0 (CMVP certificate #5581) and start in FIPS
    140-3 mode. In that mode an `https` check against a server that offers no
    FIPS 140-3 approved TLS settings fails, so a spec that passes with the
    ordinary binary can fail with these. `syver --version` reports the same
    version on its first line for both; the third line tells them apart.
    The ordinary binaries, `install.sh` and the container image are
    unchanged. `make release/syver-<os>-<arch>-fips` builds one for another
    platform, with Go 1.27.5 or later. See FIPS 140-3 in the documentation
- `package:` checks can require a version
  - `version-constraint:` under `versions:` requires a minimum or a range of
    versions, for example `">= 8.5.0"` or `">= 1.2 < 2"`, ordered the way the
    host's package manager orders them (rpm, dpkg, apk or pacman). Alpine's
    `8.5.0-r0`, RHEL's `el9_5` releases and Debian epochs compare correctly,
    which `semver-constraint:` cannot do. A package with an epoch needs the
    epoch written in the constraint, and a version written without a release
    matches any release of it. An older Syver reports the keyword as an
    unknown matcher; with `syver-version: 0.24.0` in the file, Syver 0.20.0
    and later say which release the file needs instead. See Package versions
    in the documentation
  - On a Linux host where no package manager is detected (no recognised
    distribution and none of rpm, dpkg, apk or pacman found), and on a Mac
    without Homebrew, `package:` checks now fail instead of reporting every
    package as not installed, so `installed: false` there no longer passes
    without checking anything. Pass `--package` where the host has one Syver
    did not detect
  - `syver autoadd` on Windows no longer stops with "could not detect
    Package type": Windows has no package backend, so autoadd now skips
    packages and tries the other types, and `syver autoadd Spooler` adds the
    service. Some names, such as file paths and account names, still stop
    it with other errors. A Linux or macOS host with no package manager
    skips packages the same way
- `package:` works on macOS through Homebrew
  - Formulae and casks, `installed` and `versions`, and `version-constraint:`
    for versions made of digits and dots with an optional `_<revision>`, such
    as `3.5.0_1`. Syver reads Homebrew's own directories and never runs
    `brew`, so it gives the same answers run as root. A Mac with Homebrew in
    `/opt/homebrew` or `/usr/local` uses it without `--package`; a `dpkg` or
    `rpm` that Homebrew installed is no longer taken for the package manager
  - A Homebrew alias such as `openssl` is an error naming the formula to
    write, so a check cannot move to another formula when Homebrew moves the
    alias. A name installed both as a formula and as a cask needs
    `formula/<name>` or `cask/<name>`. A version Syver cannot order, such as
    `10.2p1` or a cask's `latest`, is an error under `version-constraint:`
    and still works as an exact version
  - `--package brew` selects Homebrew, and is a usage error anywhere but
    macOS. `syver add package` on a Mac sets `syver-version: 0.24.0` in the
    file, because an older Syver does not read Homebrew and would report
    every package as not installed. `syver autoadd` leaves out a Homebrew
    alias with a warning. See Homebrew (macOS) in the documentation
- Output says which host and run it came from
  - `syver validate` json, structured and junit output now say which host and
    run they came from. A `host` block carries an id, the hostname, the OS and
    architecture, whether Syver ran in a container, a fingerprint for telling
    cloned machines apart, and any labels you set with `--label key=value` or
    `SYVER_LABELS`; a `run` block carries the Syver version, the spec and the
    run's start and end times. The id comes from `--host-id` or
    `SYVER_HOST_ID` if you set one, and otherwise from the machine's own
    identifier, never written raw
  - `validate` writes these by default in all three formats, so every
    consumer of them sees new output. `json` and `structured` gain top-level
    `host` and `run` keys; existing keys are unchanged. In `junit`, the
    `<testsuite>` element gains a `hostname` attribute and a `<properties>`
    element (`syver.host.*` and `syver.run.*` properties) before the first
    test case. A parser that rejects unknown keys or elements, or compares the
    output byte for byte, needs updating. `-o exclude_host` leaves out the
    host block, the `hostname` attribute and the `syver.host.*` properties;
    the run block and the `syver.run.*` properties stay. `syver serve`
    responses are unchanged unless you start it with `-o include_host`
  - Templates gain a `hostname` function. See Host identity in the
    documentation
  - When the machine's own identifier is there but cannot be read on a run,
    Syver logs one warning naming it and the id it used instead, because that
    run's id and fingerprint differ from the host's usual ones. On a Mac, the
    identifier is read with a 5 second limit and a second try. A machine with
    no identifier at all, as in most containers, falls back to the host name
    without a warning
- A resource that checks nothing no longer crashes `documentation` output
  or `-o sort`
  - A resource whose only attributes are empty lists, such as
    `runlevels: []`, or that sets no attributes at all, made
    `syver validate -f documentation` crash with a Go panic and exit 2. With
    `-o sort` it crashed every format that accepts the option, once the spec
    held other resources too, and `syver serve` dropped the connection
    instead of answering in those formats. Such a resource now adds nothing
    to the output and the count in every format, as `rspecish` already did:
    the run reports the other checks and exits 0 when they pass, and each
    empty list is still warned about once
- release signing
  - Releases are no longer signed with the Ed25519 key: there are no `.sig`
    files. Verify the `.rsa.sig` file with `krameff-syver-key-rsa.asc`, as
    `install.sh` does. `krameff-syver-key.asc` stays in the repository for
    checking 0.23.0 and earlier, but is no longer attached to releases: a
    script that downloads it from a release gets a 404
  - The checksum file and the SBOMs also carry a post-quantum signature,
    ML-DSA-87 (FIPS 204), in `.mldsa.sig` files. Check it with OpenSSL 3.5
    or later and `krameff-syver-key-mldsa.pem`; gpg cannot. The checksum
    file lists the key, so the RSA signature vouches for it
  - Nothing in the released binaries, packages or images changes
- dependencies
  - The container image carries Alpine's fix for CVE-2026-38753 in busybox
    and its `ssl_client` (1.38.0-r10). The 0.23.0 image has 1.38.0-r9
  - `urfave/cli/v3` to 3.15.2 (was 3.14.0), the command-line parser. Check
    results and output are unchanged. Some command lines behave differently:
    `syver help add file` and `syver -h add file` show the help for
    `add file`, not for `add`; `--help` followed by another word, as in
    `syver validate --help extra`, shows that command's help instead of
    failing with "No help topic"; a boolean flag given an empty value, such
    as `--no-color=` or `render --debug=`, is now a usage error (exit 2)
    where it used to mean true; and `--version=false` shows the help instead
    of the version. The script from `syver completion bash` now works
    without the bash-completion package
  - `moby/sys/mountinfo` to 0.8.0 (was 0.7.4), which reads the mount table.
    `mount` checks no longer fail with `bufio.Scanner: token too long` on a
    host whose mount table has an entry over 64 KiB, such as an overlay
    mount with hundreds of lower directories
  - `onsi/gomega` to 1.46.0 (was 1.45.0), behind the matchers. When a
    matcher's error message prints a map, the keys are now in sorted order
  - `golang.org/x/crypto` 0.62.0, `golang.org/x/net` 0.65.0 and
    `golang.org/x/text` 0.45.0

## 0.23.0 based on krameff/goss v0.6.0 - fixes

- `addr`, `dns` and `service` fixes
  - An `addr` check whose `local-address` is not an IP address, such as
    `yes` or a mistyped address, now fails with an error naming the value.
    So does an IP address this host cannot dial from: one not assigned to
    any of its interfaces (including one a host binds without listing it,
    such as through a Linux AnyIP route), a zone that names no interface, or
    an address of the other IP family to the target. Before, the first dialled from any
    address and the second read as not reachable, so either could pass.
    `true` and `false` keep dialling from any address, as they always have,
    and log a warning. Link-local IPv6 addresses with a zone, such as
    `fe80::1%eth0`, are now accepted and dial from that zone
  - A `dns` check with `server` asks again over TCP when the answer is too
    large for UDP, so a large record no longer reads as not resolvable.
    When one of the `A` and `AAAA` queries fails and the other has no
    answer, the check reports the error instead of not resolvable.
    Timeouts and errors reaching the server now name the record type, the
    name and the server
  - `service` checks, `syver add service` and `syver autoadd` on hosts
    without a `service` command (minimal containers, OpenRC without the
    compatibility wrapper) now ask the init script directly. On macOS,
    which has no init scripts, a service now reports not running instead
    of an error
- `user` and `group` checks find directory accounts
  - `user` and `group` checks on Linux and the BSDs now find accounts
    that only LDAP, SSSD or another directory service knows about. When
    the local files do not have an account, Syver asks the host's own
    lookup (`getent`). Before, the release binaries reported such accounts
    as not existing, and `syver add user` wrote `exists: false`. Local
    accounts give the same results as before. `exists: false` still
    cannot tell a missing account from an unreachable directory, and an
    account in `/etc/passwd` still takes its `groups` from `/etc/group`
    only. A directory that does not answer fails the check with an error
    after about 35 seconds for each lookup, and a `user` check with
    `groups` makes up to three. macOS and Windows are unchanged
- `json` and `structured` output, `--retry-timeout` and the regex warning
  - `--format json` and `structured` no longer drop a result whose expected
    value is infinite or not a number (`.inf`, `.nan`) inside a matcher such
    as `contain-element`, `consist-of` or `have-key`. Before, json left the
    result out of its list and its count, and structured printed nothing at
    all. Such values are now written as `"+Inf"`, `"-Inf"` or `"NaN"`. A
    result that still cannot be written appears as a failed entry naming
    the check and the reason
  - A passing check whose expected or found value is a map with keys that
    are not text, such as `{1: .inf}` or `{true: a}`, used to make `json`
    and `structured` fail the run (exit 1) even though every check passed.
    Such keys are now written as text (`"1"`, `"true"`), the check shows as
    passing, and the run exits 0
  - Failure messages in the text formats (`rspecish`, `documentation`,
    `junit`, `nagios`, `tap`) and the `summary-line` fields of `json` and
    `structured` now show `+Inf`, `-Inf` and `NaN` instead of an encoder
    error such as `json: unsupported value: +Inf`
  - `structured` now reports `"successful": true` for passing and skipped
    results. It was false on every result
  - `validate --retry-timeout` now keeps retrying until the timeout instead
    of stopping up to one `--sleep` early. The sleep before the last retry
    is shortened to the time left, so a retry can start at the timeout but
    never after it: with checks that finish quickly, `-r 3s` tries at about
    0, 1, 2 and 3 seconds. When `--sleep` is longer than `--retry-timeout`
    there is now one retry, at the timeout
  - The `goss_` and `syver_` `tests_run_duration_milliseconds` metrics in
    `--format prometheus` now always carry the same value
  - The warning for a pattern that reads like a regex with no closing `/`
    now also covers a `matching` check with `as-reader: true`
- `install.sh` checks the release signature
  - When `gpg` is installed, `install.sh` now checks the signature on the
    release's checksum file against the project's RSA key, which is built
    into the script, and installs nothing if the signature is bad, made by
    another key, or missing. An install that does not name a version
    refuses any release without a valid signature. A release from before
    v0.20.0, which has none, still installs on the checksum alone, with a
    warning, when you name it with `SYVER_VER`, and so does any release
    when `gpg` is not installed. `SYVER_SKIP_CHECKSUM=1` skips both checks
  - The installed binary must report the version that was asked for, or
    nothing is installed
  - Warnings are repeated at the end of the output
  - `dsyver` and `dgoss` now come from the same release tag as the binary.
    When no version was given, they used to come from `main`
- `install.sh` checks `dsyver` and `dgoss`
  - The release checksum file now lists the wrapper scripts and the public
    keys, so the release signature covers them
  - `install.sh` downloads `dsyver` and `dgoss` from the release and checks
    them before installing anything, against that file from this release
    on and against checksums built into the script for earlier releases.
    If any check fails, nothing is installed
  - `syver`, `dsyver` and `dgoss` are now always installed with mode
    `0755`, whatever the umask
- Clean output streams and exit codes
  - With `json`, `structured`, `junit`, `tap`, `prometheus`, `silent` and
    `discovery`, stdout now holds only the result. Errors, such as a spec
    that cannot be read, go to stderr. Audit scripts that keep only stdout
    now show the error on screen instead of in their output file
  - `validate --retry-timeout` with `json`, `structured`, `junit`, `tap`,
    `nagios` and `silent` prints only the last attempt's result, so the
    output is one valid document, and reports each earlier attempt in one
    line on stderr. `documentation` and `rspecish` are unchanged. Under
    `--retry-timeout`, a result that cannot be written now fails the run:
    255 with `prometheus` (as without `--retry-timeout`), 1 with the other
    formats
  - `nagios` under `--retry-timeout` prints one status line, from the last
    attempt. A spec that cannot be read or another error exits 3 (UNKNOWN)
    instead of 78 or 1, and a retry that runs out of time exits 2
    (CRITICAL), matching its status line
  - An interrupted `validate` or `render` exits 130 (Ctrl-C, SIGINT) or 143
    (SIGTERM) again, as it did before 0.9.0, and prints one
    `Error: interrupted` line. This fixes a regression in 0.9.0, which made
    Ctrl-C stop running commands. Since then an interrupted `validate`
    reported the stopped checks as failed and exited as a failed run (1, 2
    with `nagios`, 0 with `prometheus`), or 3 while waiting to retry; an
    interrupt while `discovery:` checks ran could exit 0, reporting
    `Count: 0`, and `--format discovery` printed the cut-short checks as not
    discovered and exited 0; an interrupted `render` printed the spec with
    its discovery cut short and exited 0. An interrupted `render`, an
    interrupted `--format discovery`, and a `validate` interrupted while its
    `discovery:` checks run now print no result, only the error line.
    `syver serve` still exits 0 when stopped
  - A mistyped flag, bad flag value or unknown command exits 2 instead of 1
    or 3, prints the error once on stderr with a pointer to `--help`, and no
    longer prints the help text. An unknown `--format` or `--log-level` is
    now one of these, reported before anything runs. A bad `SYVER_LOGLEVEL`
    or `GOSS_LOGLEVEL` now stops every command, `help` included, as a bad
    `SYVER_VARS_INLINE` already did. `serve --help` no longer lists
    `discovery`, which `serve` cannot use
  - An error that now goes to stderr is printed without colour, and
    `--color` and `--no-color` now also apply to an error printed before
    the checks run, such as a spec that cannot be read
- dependencies
  - `tidwall/gjson` to 1.21.0, behind the `gjson:` matcher. A path written
    as the literal `!nan` or `!inf` no longer evaluates to a number: `!nan`
    gives null and `!inf` matches nothing, so a check comparing it with a
    number now fails. Checks against a JSON body are unchanged, because a
    body containing NaN or Inf was already rejected as invalid JSON
  - `shirou/gopsutil` to 4.26.11, which reads processes and listening ports.
    On linux/s390x, `port:` now reports IPv6 addresses correctly: they were
    read byte-swapped, so `::1` appeared as `::100:0`, and a socket on an
    IPv4-mapped address was not listed under `tcp` or `udp`. On macOS,
    `process:` `user` (and `syver add process`) now reports the real user
    rather than the effective one, as on Linux; this differs only for a
    process whose two differ, such as a setuid program. Other platforms are
    unchanged
  - `miekg/dns` to 1.1.74 and `moby/sys/mountinfo` to 0.7.4. Their changes
    are in code Syver does not use (DNSSEC signature checks, and a faster
    "is this a mount point" test), so `dns:` and `mount:` checks are
    unchanged
- `process` checks that name the same program
  - On Linux, `process` entries that name the same program through `comm:`
    shared a single in-memory copy of its details, so two of them reading
    `status` or `user` at the same moment could corrupt it. A `user` check
    could then see an empty user, or `root` for a process not running as
    root, and pass or fail wrongly; a test reproduces both. Each check now
    reads its own copy, and results are what the entries give when run one
    at a time. Only Linux was affected
- release pipeline
  - The release signing keys are now available only to the job that signs a
    release, and that job runs only for a release tag and after the
    maintainer approves it
  - The release build now uses fixed versions of GoReleaser, the QEMU
    emulator image and the BuildKit image, instead of whatever was newest
    when the release ran
  - Releases from this one on are immutable on GitHub: once published, their
    files and tag cannot be changed. Earlier releases are not affected
  - This is the last release signed with the Ed25519 key (the `.sig` files
    and `krameff-syver-key.asc`). From the next release, verify the
    `.rsa.sig` file with `krameff-syver-key-rsa.asc`, as `install.sh`
    already does; it works on FIPS hosts too. `krameff-syver-key.asc` stays
    published for checking this and earlier releases
  - Nothing in the released binaries, packages or images changes
- Stopping a `command` check on macOS
  - On macOS, stopping a running `command` check, by Ctrl-C, SIGTERM,
    stopping `syver serve` or the check's own `timeout`, could rarely leave
    one process the check had started still running, and Syver then took
    up to one more `timeout` (10 seconds by default) to finish. The likely
    cause is a stop that lands while the check's shell is starting that
    process. Syver now repeats the kill for up to a second, so that process
    is stopped too. The same applies to the other commands Syver runs while
    checking. Linux was not affected
- Go 1.27.5 and dependency updates
  - Syver is now built with Go 1.27.5 (was 1.27.4), a security release with
    fixes to `net/http`, `mime`, `mime/multipart` and `encoding/json`. Syver
    uses all of these: `http:` checks, `syver serve` and the json output.
    Upgrading is recommended
  - `tidwall/gjson` to 1.21.3, behind the `gjson:` matcher. A path applied to
    a body that is a single JSON string, such as `"[1,2,3]"`, now finds
    nothing. Before, it read into the text of the string as if that were
    JSON, so `1` found `2`. Bodies that are an object or an array are
    unchanged
  - `golang.org/x/net` to 0.64.0, which fixes two security issues
    (CVE-2026-97044 and CVE-2026-97047) in code Syver does not call, and
    with it `golang.org/x/crypto` to 0.60.0
  - `onsi/gomega` to 1.45.0 and `golang.org/x/sys` to 0.51.0. Check results
    and output are unchanged
  - The container image is based on Alpine 3.25 (was 3.24)
- `syver add` output is checked as written (security fix,
  [GHSA-xmvc-vh2g-7q28](https://github.com/krameff/syver/security/advisories/GHSA-xmvc-vh2g-7q28))
  - `syver add` and `syver autoadd` now write any `{{` they record from the
    host, in a value or a resource name, as `` {{`{{`}} ``, which renders back
    to `{{`. Before, a `{{` in a symlink target, a line of command output, a
    mount source, a DNS record, a registry value or a package name was run as
    a template the next time the spec was validated, rendered or served. Such
    a template could read files and environment variables into the output, or
    rewrite the checks after it so they were skipped and the run passed.
    `syver render` output piped by hand into `syver validate` is rendered
    twice, so a `{{` in it still runs; validate the spec file directly.
    Specs written by earlier releases are not changed. To check
    one, look for `{{` you did not write on purpose (`grep -n '{{' <spec>`);
    run `syver add` again to rewrite an entry whose value holds it, and
    delete by hand any entry whose name holds it, then add it again
  - A spec that holds more than one YAML document after its templates are
    rendered is now refused, naming the file and line. Syver only ever read
    the first document, so the checks in the rest were ignored without a
    warning. A `---` at the start of a file and an empty document at the end
    are still accepted
  - `dcsyver` and `dcgoss` now run `syver validate` on the spec file, as
    `dsyver` does, instead of piping `syver render` output into it. The pipe
    rendered the spec twice, so a `{{` written as `` {{`{{`}} `` ran as a
    template on the second pass and a check for a literal `{{` failed.
    Template text inside a var value, a file read with `readFile` or an
    environment value is now checked as literal text, as under `dsyver`; a
    dcsyver spec that relied on it running fails until the template moves
    into the spec itself. Template options in `GOSS_OPTS`, such as
    `--vars-inline`, now take effect, where before they made the run fail,
    and a template error is reported as itself rather than as `found 0
    tests`. The fix is in the scripts, which `install.sh` does not install:
    replace your copy of `dcsyver` or `dcgoss` with the one from this
    release

## 0.22.0 based on krameff/goss v0.6.0 - FIPS 140-3 mode reporting, IPv4 listeners and regex warnings

- FIPS 140-3 mode reporting and fixes
  - `syver --version` prints a third line, `fips140: mode=... module=...`,
    so scripts can tell whether a binary was built with a frozen Go
    Cryptographic Module and whether it is running in FIPS 140-3 mode. The
    first two lines are unchanged. A plain build prints
    `fips140: mode=off module=none`. The mode is syver's own: a host in FIPS
    mode does not put syver in FIPS mode. The installation docs have a new
    "FIPS 140-3 mode" section
  - `--version` now works on every build. A binary built with `go build` or
    `go install` had no `--version` flag at all. Now `go install ...@v0.22.0`
    reports `0.22.0`, and a binary built from a git checkout reports
    `(devel)`
  - Under `GODEBUG=fips140=only`, a file check's `md5:` attribute and the
    `md5sum`, `md5Sum`, `sha1sum`, `sha1Sum` and `genPrivateKey "dsa"`
    template functions now fail with an error naming the function and a
    FIPS-approved alternative. Before, `md5:` on an empty file gave a
    `panic:` result that hid the file's other checks, and the template
    functions rendered an empty value without an error. Outside that mode
    nothing changes
- `port:` counts IPv6 listeners that accept IPv4 for `tcp:` and `udp:` on Linux
  - A `tcp:N` or `udp:N` check that says `listening: false` can now fail on a
    Linux host, including one written by `syver add port` on an earlier
    release, when the port's only listener is an IPv6 socket that accepts
    IPv4. IPv4 clients can connect to such a port, but syver used to report
    it under `tcp6:N` / `udp6:N` only. Two kinds of socket do this
  - A socket on `[::]` that also accepts IPv4 (dual-stack). Many servers
    open this kind of socket when told to listen on `0.0.0.0` or on a bare
    port, Go programs among them. Such a port now counts as listening for
    `tcp:N` / `udp:N`, with `ip` `0.0.0.0`, and is still reported under
    `tcp6:N` / `udp6:N` as before. So `tcp:N listening: true` now passes for
    it, and an `ip:` naming a single address, such as `127.0.0.1`, fails
    with `0.0.0.0`
  - A socket on an IPv4-mapped address, such as `::ffff:127.0.0.1`, which
    accepts IPv4 only. For example, a Java program listening on
    `127.0.0.1` on a host with IPv6 enabled opens one. It now counts for
    `tcp:N` / `udp:N` with its IPv4 address, so `tcp:N listening: true` and
    `ip: [127.0.0.1]` now pass for it. It is still listed under `tcp6:N` /
    `udp6:N`, although it accepts no IPv6 connections
  - `syver add port` now writes `listening: true` and the `ip` for both
    kinds, and adding a process that owns one writes both the `tcp:N` and
    the `tcp6:N` entry
  - A socket on `[::]` that accepts IPv6 only is not counted for `tcp:N`.
    Where the kernel cannot say whether a socket on `[::]` is dual-stack
    (some sandboxes and older kernels, or when `HOST_PROC` is set), the
    result for it is the same as before; IPv4-mapped sockets are counted
    either way. macOS and Windows are unchanged: `port:` is not implemented
    there
- warning for a pattern that looks like a regex but has no closing `/`
  - A text pattern is a regex only when it ends with `/` (optionally
    followed by `i`, `m` or `s`). One such as `/^PermitRootLogin\s+no`, with
    no closing `/`, is matched as plain text, slash and all, so it never
    matches, and `!/^PermitRootLogin\s+yes` always passes. syver now logs a
    `[WARN]` for each pattern that starts with `/` or `!/`, is not a regex,
    and contains regex syntax such as a leading `^`, `\s`, `.*`, `[...]`,
    `(?...)` or `a|b`. It names the file, resource and attribute, prints the
    pattern as written, and says how to make it a regex or keep it as text
  - It covers `file` `contents:` and `contains:`, `command` `stdout:` and
    `stderr:`, `http` `body:` and `headers:`, and any `have-patterns:`
    matcher, including under `matching:`. A plain path such as `/etc/passwd`
    never warns. Results and exit codes are unchanged, and `-L ERROR` hides
    the warning
- `dcsyver` and `dcgoss` now remove the service container when they exit,
  pass or fail. Before, it stayed running until the next run removed it
- `process:` checks report an error when the process list cannot be read.
  Before, only the first `process:` check in a run saw the error; the others
  saw no processes at all, so `running: false` passed on a host where the
  list could not be read
- documentation
  - The README is rewritten around what Syver checks and what it does not,
    with a demo, a quick start and a FIPS 140-3 section. The list of
    supported resources, the output formats, the community integrations and
    the limitations moved to the docs home page
- dependencies
  - `tidwall/gjson` to 1.20.7, behind the `gjson:` matcher, which fixes
    `@join` with `"preserve":true` producing invalid JSON when an element is
    an empty object. With it comes `tidwall/pretty` 1.3.1, which changes the
    output of the `@pretty` modifier: an object kept on one line loses the
    spaces inside its braces, so `{ "b": 1 }` is now `{"b": 1}`, and an empty
    object prints as `{}`. A `gjson:` check that compares `@pretty` output
    as exact text needs updating
  - `pmezard/go-difflib`, which is no longer maintained, is replaced by
    `sergi/go-diff` for the diff shown when a matcher fails. The diff output
    is unchanged
  - the security scan uses Trivy 0.76.2 (was 0.76.1), a security update of
    Trivy's own image and dependencies. It reports the same findings on
    this release

## 0.21.0 based on krameff/goss v0.6.0 - serve over HTTPS, discovery under render and serve

- discovery under `render` and `serve`
  - `render` and `serve` never ran discovery, so a spec reading
    `.Discovered`, from an inline `discovery:` block or in a file pulled in
    by `gossfile:`, failed under both with `map has no entry for key`. Only
    `validate` worked, and the way round it was to export discovery to a
    vars file first. Both commands now run discovery the way `validate`
    does: the inline block, or the file named by the new `--discover` flag,
    which wins over an inline block as it does for `validate`. `render`
    therefore shows the suite as `validate` would check it on the host it
    runs on. `serve` runs discovery once, at startup, and keeps the results
    until it is restarted. The vars-file way round still works. `validate`
    is unchanged
  - `render --no-discover` renders without running any discovery checks:
    every register the `discovery:` block declares is `false`, and a
    `.Discovered` key it does not declare is still an error
  - `render -g -` failed with a file error instead of reading the spec from
    standard input. It now reads it, as `validate -g -` does
- `serve` over HTTPS
  - `--tls-cert` and `--tls-key` (environment `SYVER_TLS_CERT` and
    `SYVER_TLS_KEY`; there are no `GOSS_*` names for these) serve the health
    endpoint and `/metrics` over HTTPS, TLS 1.2 or later. Both are needed. The
    certificate and key are read when `serve` starts, so a missing, unreadable
    or mismatched pair stops it with an error naming both files, before
    discovery runs; an encrypted key is reported as encrypted. Giving either
    flag an empty value is an error too, rather than quietly serving plain
    HTTP. At startup `serve` logs the certificate's subject, names and expiry
    date, and warns if it has expired or is not yet valid (it still starts).
    Restart `serve` to pick up a renewed certificate. HTTP/2 is offered to
    clients that ask for it. Sending a response is limited to 30 seconds
    once the checks finish; the checks themselves are not time-limited.
    Without the flags `serve` still listens on plain HTTP. Follows the
    proposal in goss-org/goss#1160
  - `serve`'s own web-server messages now carry a log level. A failed TLS
    handshake (a plain-HTTP client, or a load balancer that only opens a TCP
    connection) logs at DEBUG, a crashed request at ERROR, anything else at
    WARN. Before, these printed at every `-L`, so `-L ERROR` now hides the
    WARN ones
- dependencies
  - routine updates with no change to any flag, check or output:
    `tidwall/gjson` to 1.20.5 and `golang.org/x/net` to 0.63.0

## 0.20.0 based on krameff/goss v0.6.0 - repository tidy

- repository layout
  - the application code moved from the top of the repository into
    `internal/syver`. The `syver` command, its flags, its output and the
    gossfile format are unchanged. A Go program that imported
    `github.com/krameff/syver` as a library will no longer build; that was
    never a supported use, and no such importer is known.
  - `release-build.sh` moved to `ci/release-build.sh`; `make build` calls it
    from there.
- dependencies
  - routine updates with no change to any flag or rendered output.
    `tidwall/gjson` moves to 1.20.3, behind the `gjson:` matcher, which
    fixes a very large unsigned number being read as a wrapped, wrong value;
    `prometheus/common` to 0.74.0, behind `--format prometheus`; and
    `golang.org/x/sys` to 0.50.0, along with indirect modules.
  - `golang.org/x/crypto` moves to 0.59.0, which no longer contains the
    deprecated `openpgp` package. Syver never used it, but security scanners
    reported it (GO-2026-5932); they no longer do, and the suppression for it
    is gone.
  - built with Go 1.27.4, a security update for `net/http` (GO-2026-6859),
    which `serve` and the `http:` check both use.
- new in spec files
  - `syver-version:` at the top of a spec names the oldest Syver it needs,
    for example `syver-version: 0.20.0`. A released Syver older than that
    stops with an error saying which version is needed; development and
    snapshot builds skip that comparison. In a file that declares it, an
    unknown top-level key is an error instead of a warning, and so is one in
    any `gossfile:` the file includes. Keys starting `x-`, blocks that carry
    a YAML anchor, and a top-level `<<:` merge are still allowed. `syver
    serve` refuses to start on such an error, and `syver add` refuses to
    write the file. Files without the marker behave as before. Older Syver
    releases warn that they do not know the key and carry on, and goss ignores
    it, so the check starts with 0.20.0. `render` keeps the highest
    `syver-version:` it reads.
  - `pkg-baseline:` checks that a Linux host has exactly a recorded set of
    packages, using rpm, dpkg, apk or pacman. `syver add pkg-baseline`
    records every installed package by name (and sets `syver-version:
    0.20.0`). `validate` reports packages recorded but missing, and packages
    installed but not recorded. `ignore:` globs leave packages out entirely;
    `allow:` globs let packages be installed without being recorded.
    Versions are not checked by default; `--versions exact` or `--versions
    newer` records them, and `newer` allows upgrades but not downgrades.
    rpm's `gpg-pubkey` entries are always compared exactly. A baseline is
    keyed by package manager: one per host, and a later include replaces an
    earlier one rather than adding to it. A baseline for another package
    manager fails with a message saying so. On Windows and macOS
    `pkg-baseline:` is an error and never passes. Architecture is not
    recorded, so a second architecture of a recorded package is not reported.
- new commands
  - `syver add pkg-baseline [--versions name-only|newer|exact] [--ignore GLOB]... [--allow GLOB]...`.
    Re-running it refreshes the package list (and recorded versions, if the
    entry checks them) and keeps the entry's other settings.
- fixes
  - a top-level `<<:` merge of an anchor no longer logs an "unknown top-level
    key" warning.
- release signing
  - the checksum file and SBOMs are also signed with an RSA-4096 key,
    `krameff-syver-key-rsa.asc` (fingerprint
    `AC1C7F6FEC28F09F8DCF352DDBEADDD13E62F866`), in separate `.rsa.sig`
    files. A gpg running in FIPS mode rejects the existing Ed25519 key, so
    verify with this one on such a host. The `.sig` files and their key are
    unchanged.
- build pipeline
  - the GitHub Actions that build and release Syver are now recorded in a
    lockfile, `.github/workflows/actions.lock`, which pins every action to a
    commit, including the actions those actions use in turn. Previously only
    the actions named directly in the workflows were pinned. The workflows
    now name each action by its release tag, and GitHub runs the commit the
    lockfile records for that tag. A pull request whose workflows and
    lockfile disagree now fails. Nothing in the released
    binaries, packages or images changes.

## 0.16.1 based on krameff/goss v0.6.0 - fixes

- wrong results
  - a text pattern in `contents`, `stdout`, `stderr`, an `http` body or a
    `have-patterns` matcher lost
    every leading `/`, `\` and `!`, so `"/tmp"` matched a line containing
    `tmpfs` and `"!/tmp"` failed on it. Only the `!` that inverts a pattern
    and one escaping backslash are now removed, so `"/tmp"` means `/tmp` and
    `"\\!foo"` means `!foo`, as documented. Regex patterns are unchanged. This
    also affects specs written by `syver add command`, which escapes output
    lines starting with `/` as `\/...`: those lines are now checked with
    their slash. A check that passed only because the slash was ignored will
    now fail. Reported upstream as goss-org/goss#1152
  - a port whose network Syver does not know, such as `tpc:22`, could never
    be found, so `listening: false` passed without checking anything. It now
    fails with an error naming the valid networks, and `syver add port`
    refuses it. `tcp4` and `udp4` are now accepted as other names for `tcp`
    and `udp`, which already meant IPv4 only, so a `tcp4:80` check that
    failed on a listening port now passes. Reported upstream as
    goss-org/goss#1006

- dependencies
  - routine updates with no change to any flag or rendered output.
    `go.yaml.in/yaml/v2` moves to 2.4.5 and `go.yaml.in/yaml/v3` to 3.0.6,
    the libraries that write and read spec files, and `gopsutil` to 4.26.10,
    behind the `process:` and port checks. The upstream changes are in code
    paths Syver does not use: decoding with yaml v2, which Syver only writes
    with, and FreeBSD terminal listing in `gopsutil`

## 0.16.0 based on krameff/goss v0.6.0 - skip reasons, masked services, glob

- new in spec files
  - `skip-reason:` explains a `skip: true`, on every resource type and on a
    `gossfile:` include. The reason is shown on each of the resource's skipped
    results. Pairing `skip: {{ not .Discovered.x }}` with a reason keeps a
    discovery-gated test visible as a skip instead of a silent gap
  - `service:` gains `masked:` on systemd, true when the unit is masked,
    including a runtime mask. A masked unit can now be told apart from a
    disabled one, which `enabled: false` cannot do. `masked:` on any other
    service manager (sysv init, OpenRC, upstart, macOS, Windows) is an error
    and never passes; on Windows the error suggests `start-type: disabled`.
    `syver add service` writes `masked: true` for a masked unit and otherwise
    leaves the key out. Name a template unit by its instance, such as
    `getty@tty1`; a bare template name makes `masked:` report an error. The
    docs now also say that on systemd `enabled: true` is true for static
    units, which is unchanged
  - a `glob` template function, as requested in
    [goss-org/goss#1141](https://github.com/goss-org/goss/issues/1141):
    `{{ range glob "/etc/cron.d/*" "/etc/crontab" }}` gives the sorted,
    de-duplicated paths matching each pattern. A pattern that matches nothing,
    including a plain path that does not exist, logs one warning naming it and
    the render continues; a malformed pattern, or `glob` with no pattern, fails
    the render. It reads the filesystem where the template is rendered: inside
    the container under `dsyver` and `dcsyver`, and once at startup under
    `serve`

- output changes
  - a skipped result now says why whenever there is a reason: `skipped
    (<reason>)` in documentation, rspecish and TAP, a `skip-reason` field in
    json and structured, and a `message` on JUnit's `<skipped>`. Syver gives
    its own reasons for the skips it makes: a `depends-on` skip shows
    `dependency "<ref>" failed`, or `dependency "<ref>" was skipped` when the
    prerequisite was itself skipped because one of its own prerequisites did
    not pass, naming the first listed prerequisite that did not pass (a
    prerequisite turned off with `skip: true` still counts as passing, and its
    dependents run, as before); and when a resource's first check fails the checks skipped
    after it show `<attr> did not pass`, or `<attr> is false` when that check
    passed with a false value. A reason written over several lines is shown on
    one. nagios, prometheus and silent are unchanged
  - `--format junit` carries a resource's `meta:` as `<properties>` on each of
    its test cases, one `<property>` per value in sorted order, with nested
    values flattened to names such as `owner.team` and `tags[0]`. Tests without
    `meta:` produce the same output as before. Parsers that validate strictly
    against the Ant JUnit schema reject properties inside a test case, and some
    CI systems ignore them

- behaviour changes
  - skipped lines in documentation, rspecish and TAP, json and structured's
    `summary-line` and JUnit's `<system-out>` now end in ` (<reason>)` whenever
    a reason exists, which includes every `depends-on` skip and every check
    skipped after a failing first check. Anything that matches a line ending
    exactly in `: skipped` needs updating. Passing and failing results are
    unchanged in every format, and a skip with no reason looks as before
  - in a `depends-on` chain, where one check depends on another that was
    skipped because its own prerequisite failed, the last check was sometimes
    reported as an unsatisfied dependency, depending on the order of the spec.
    It is now always skipped with an accurate reason. Pass and fail results
    and the counts were already right and are unchanged
  - `--vars <(command)` now works, as the docs have always shown, including
    `--vars <(syver validate --format discovery)`, `<(ohai)` and
    `<(facter -j)`. The vars file was read more than once per run and a pipe
    can only be read once, so templates using `.Vars` failed with `map has no
    entry for key`. A pipe or other non-regular vars file is now read once per
    run; regular files are read as before
  - `syver autoadd` on systemd now matches service names exactly. It used to
    match a name that was only the end of another unit's name: `autoadd cron`
    found `anacron.service`, and `autoadd root` wrote a `service: root` entry
    on most systemd hosts. Those entries are no longer written, and where
    nothing else matched, autoadd exits non-zero. Aliases still match, and
    `syver add` is not affected
  - an unknown `-o`/`--format-options` value now warns once per run however
    often it is repeated, under both `validate` and `serve`. Under `validate`,
    a repeated option that the format ignores is also reported once. It is
    still a warning, not an error
  - the `prometheus` format exits 0 even when checks fail, as it always has;
    this is now documented. The outcome is in the metrics, and a non-zero
    status would break collectors that read it as a failed write

- Windows
  - `user:` `groups` now works for the account running Syver. Before, `syver
    add user` silently left groups out for that account and a `groups:` check
    on it failed with `lookupGroupId: should be group account type, not 10`.
    Every account now reports its local group memberships, nested ones
    included, plus its primary group, without a domain prefix, and the list is
    the same whether Syver runs elevated or not. Domain groups and logon
    groups such as Everyone are not reported
  - `user:` `shell` is documented as unsupported on Windows, which has no
    login shell. It still fails with `unsupported operating system`
  - `glob` treats `\` as a separator rather than an escape, matches wildcards
    case-sensitively even on NTFS, and returns paths with `\` separators

- content that needs 0.16.0. Each of these fails on 0.15.x and earlier, so
  content using them should require 0.16.0
  - `skip-reason:`, rejected with `invalid Attribute` and exit 78
  - `masked:` on a service
  - `glob` in a template, which fails to render with `function "glob" not
    defined`
  - a Windows spec from `syver add user` for the running account, which now
    includes `groups`

- Go API, for code that imports Syver as a library
  - breaking for out-of-tree implementations only: the `system.Service`
    interface gains `Masked() (bool, error)`; return
    `system.ErrServiceMaskedUnsupported` where masking has no meaning
  - additive: `resource.Service` gains `Masked`, `system` gains
    `ErrServiceMaskedUnsupported`, `resource.TestResult` gains `SkipReason`,
    and `resource.DiscoveryMeta` gains `SkipReason` and `GetSkipReason()`.
    Reasons are filled in by `resource.ValidateSafe`, not by a bare
    `Validate()`

## 0.15.3 based on krameff/goss v0.6.0 - fixes

- crashes
  - a reverse DNS check answered with a CNAME, as classless reverse delegation
    does, crashed Syver, including a running `syver serve`. CNAME answers are
    now skipped, and a panic inside a DNS or mount lookup is reported as that
    check's error instead of stopping the process
  - an `http:` check with a `request-headers` entry that has no space after the
    colon, such as `X-Foo:bar`, crashed under `discovery:` and failed
    elsewhere. It now works. An entry with no colon at all is reported as an
    error that gives its position but never its value
  - a check under `discovery:` that panics now fails like any other check
    instead of crashing the run

- wrong results
  - `serve --cache 0s` cached the first result forever, so `/healthz` never
    changed. A cache of 0 or less now runs the checks on every request
  - the `prometheus` output could report a run with failures as `pass` when
    its results arrived in several groups. It now reports `fail` whenever any
    check fails
  - `udp4://` and `udp6://` addresses always reported unreachable. They now
    behave like `udp://`: reachable once the address can be dialled, since UDP
    has no connection to refuse. A `reachable: false` check on one of these
    will now fail
  - mount `usage` on a filesystem with no blocks, such as `/proc` or sysfs, was
    a huge negative number that let `lt:` checks pass. It is now 0
  - json and structured output lost a result whose value was NaN or infinite.
    Those values are now written as `NaN`, `+Inf` or `-Inf`
  - every `file:` `contents` check left a file open, which a long-running
    `serve` could eventually run out of

- behaviour changes
  - a DNS check whose resolver fails is now an error instead of passing as
    `resolvable: false`. That covers a timeout, an unreachable resolver and,
    with `server:` set, an answer of SERVFAIL, REFUSED or any other error
    code. A name that does not exist is still `resolvable: false` with no
    error. A `resolvable: false` check on a host with no working resolver, such
    as an air-gapped one, will now fail. The check's `timeout` now covers the
    whole lookup including its retries, so a dead resolver fails within the
    timeout rather than up to three times it
  - an `addr:` that can never be dialled as written, such as one with no port,
    is still `reachable: false` but now logs a warning naming the address and
    the reason
  - `syver autoadd` now exits non-zero when a name matches nothing. Any names
    that did match are still written
  - an unknown `--format-options` name was silently ignored. It now logs a
    warning listing the valid options, and the run continues. Under
    `validate`, an option that the chosen format ignores also logs a warning.
    Spaces around options, as in `SYVER_FMT_OPTIONS="pretty, sort"`, are now
    trimmed, so the padded option takes effect. `--help` now lists
    `exclude_raw`
  - `syver render --debug` printed the rendered template on stdout, mixed into
    the rendered spec. It now logs it to stderr at INFO level, so `-L WARN`
    silences it. `render` now honours `-L` like the other commands, including
    rejecting an unknown level
  - on v0.15.1 and v0.15.2, `syver serve` rejected `--log-level`, `--loglevel`
    and `-L` with "flag provided but not defined". They work again. Under
    `serve`, `-l` still means `--listen-addr`
  - the DEBUG log of a command's output labelled each line `%!s(<nil>)`. It now
    carries a run number, and never the command text, which can hold
    credentials

- installation
  - `install.sh` now checks the downloaded binary against the release's
    `SHA256SUMS` file and refuses one that does not match or is not listed.
    This proves the download is complete and unaltered since publication, not
    who published it; the installation docs cover GPG verification. Set
    `SYVER_SKIP_CHECKSUM=1` to install without the check
  - a failed download, such as a mistyped `SYVER_VER`, installed the server's
    error page as `syver`. It now stops with an error, and nothing is moved
    into place until it has downloaded completely, so a failed upgrade keeps
    the previous binary. An install path that is a symlink is now replaced by
    the binary rather than written through
  - `dsyver` and `dgoss` with several directories in
    `SYVER_ADDITIONAL_COPY_PATH` copied them but did not make their files
    readable in the container. Each directory is now copied and made
    readable, and a path containing spaces works. Each entry is now taken
    literally, so an undocumented glob such as `/x/*.yaml` no longer expands
  - `ksyver` and `kgoss` printed `$(basename $0)` literally in their usage
    text, and exited silently when run with no arguments. Both now print their
    own name and the usage

- Go API
  - exported functions that nothing in Syver called have been removed:
    `util.NewCommand`, `NewCommandForWindowsCmd`,
    `NewCommandForWindowsPowershell` and `NewCommandForWindowsPowershellContext`,
    `util.WithSleep`, `WithRetryTimeout`, `WithPackageManager` and `WithDebug`,
    `outputs.RegisterOutputer` and `resource.Resources`. This is a breaking
    change only for code that imports Syver as a Go library; the CLI is
    unchanged

- documentation
  - the command reference now covers `--log-level`, `--vars-inline`,
    `serve --format-options` and what `exclude_raw` removes in each format, and
    has a table of every flag with its `SYVER_*` and `GOSS_*` variable and
    default
  - corrected statements that were wrong: `serve`'s log level flags, the `addr`
    `timeout` being required in the schema, the DNS `timeout` applying only
    with `server:`, every flag having an environment variable, `--version`
    existing in every build, the `ksyver` container path, and several gossfile
    examples that were invalid YAML or did not do what they said
  - the `have-patterns` matcher is documented, the JSON schema accepts every
    resource type under `discovery:` along with `skip`, `depends-on` and the
    per-type name fields, and the quickstart is a full walkthrough
  - the README, quickstart and container wrapper pages link to the demo videos

- development
  - the distro, package manager and service manager detection is tested
    against fixture trees for Ubuntu, Debian, RHEL family, Amazon, Alpine and
    Arch; the old tests accepted an empty answer and could not fail. Matcher
    failure messages, `to-numeric`'s whitespace trimming and the autoadd
    helpers are now pinned by tests, and several timing-dependent tests wait
    on a condition instead of sleeping
  - `make check` also vets the host build, every GitHub Actions step is pinned
    to a commit SHA, and the golden-output harness masks RFC3339 timestamps in
    error output

## 0.15.2 based on krameff/goss v0.6.0 - Go 1.27.3 security update

- installation
  - `install.sh` on macOS downloaded the Linux binary, so the `syver` it
    installed could not run. It now installs the darwin binary for the
    machine's architecture, refuses an OS it has no binary for instead of
    installing the Linux one, and on macOS prints how to point `dsyver` and
    `dgoss` at a Linux binary, which they need to copy into the container
  - the `dsyver` README's macOS steps pointed `SYVER_PATH` at the darwin
    binary, which cannot run inside a Linux container. They now use the Linux
    one

- dependencies
  - built with Go 1.27.3, up from 1.27.2, a security update. It fixes
    GO-2026-6809 in `crypto/x509`, which now distrusts compromised
    intermediate certificates; syver reaches it through the `http:` check and
    `serve` over TLS. Building from source still needs Go 1.27 or later
  - routine updates with no change to any flag or rendered output.
    `prometheus/common`, behind the `prometheus` output and `/metrics`, moves
    to 0.73.1, and `prometheus/procfs`, `moby/sys/mountinfo` and
    `golang.org/x/net` to their current releases

## 0.15.1 based on krameff/goss v0.6.0 - fixes

- validation
  - `--max-concurrent 0`, or any value below 1, ran no checks at all: a failing
    spec reported `Count: 0, Failed: 0` and exited 0, and `serve` answered 200.
    A value below 1 is now rejected with an error naming the flag, whether it
    comes from `--max-concurrent`, `SYVER_MAX_CONCURRENT` or
    `GOSS_MAX_CONCURRENT`, on both `validate` and `serve`. Library callers get
    the same from `util.WithMaxConcurrency`, and a run always starts at least
    one worker even when `MaxConcurrent` is set directly

- matchers
  - an empty `and`, `or`, `contain-elements` or `gjson` group is now a syntax
    error. Each asserts nothing: `and: []` passed without looking at the value,
    and so did `not:` around `or: []`. `consist-of: []` and a bare `[]` such as
    `stderr: []` are unchanged
  - `not:` around an `or:`, or an `and:`, whose children never ran (the gjson
    path does not exist, or a child errored, such as `have-key` on a string)
    printed a recovered panic and stack trace in place of the failure. It now
    fails normally, reporting the error and the group

- the container wrappers
  - `edit` now copies the spec back to the file it was read from. Every wrapper
    hands the spec to the container as `goss.yaml`, so `syver add` writes there,
    and `edit` used to copy that out as `goss.yaml`: edits to a `syver.yaml`
    landed in a new `goss.yaml`, and the unchanged `syver.yaml` still won on the
    next run. On a new project, the `syver.yaml` that `syver add` creates was
    never copied out at all. Wait files follow the same rule. Applies to
    `dsyver`, `dcsyver`, `ksyver` and their goss-named shims
  - `dcsyver edit` and `ksyver edit` (and `dcgoss`, `kgoss`) exited 1 after a
    successful edit unless `GOSS_VARS` was set. They now exit 0

- goss compatibility
  - the goss names are now covered by a written policy, in
    `docs/goss-vs-syver.md`: there are no current plans to remove them, they
    are maintained but get no new features, and any removal will be announced
    in the changelog at least one minor release beforehand. This replaces
    "kept for one major version" in some pages and "permanent" in others
  - `dgoss`, `dcgoss` and `kgoss` print a one-line INFO notice saying so and
    naming the syver script to use. The syver binary prints nothing. A new
    test holds each goss-named script identical to its syver twin apart from
    the intended differences, and it found `kgoss`'s usage text still saying it
    looks for a `goss` binary first, which it has not done since the rename

- documentation
  - removed the claim that goss-named release binaries are still published;
    they were last published with v0.9.1
  - the `ksyver` install instructions downloaded an archive no release has ever
    had; they now download the Linux release binary
  - `docs/schema.yaml`: `group` no longer lists `uid` and `groups`, which the
    code does not have, `service` no longer requires `enabled` and `running`,
    and `http.request-query-params`, `mount.vfs-opts` and `service.runlevels`
    are added
  - `docs/platforms.md` now agrees with `docs/windows.md` that Windows
    `process: status` errors rather than passing
  - the install page's `sha256sum -c` example now passes `--ignore-missing`,
    without which checking one downloaded binary reports every other asset
    as missing
  - the help text for `--log-level` no longer says "Goss"
  - smaller fixes: `goss` commands in `testing.md` and the examples now run
    `syver`, the run steps in the wrapper READMEs name all four spec files,
    "this release" now names the release, and the goss v0.3 to v0.4 migration
    section is gone
  - moving from goss is now one page, `docs/goss-vs-syver.md`: the upgrade
    steps for `krameff/goss` v0.6.0 and for upstream `goss-org/goss` moved
    there from `docs/migrations.md`, which is removed. Spec files need no
    conversion, so there is no converter

- CI
  - pull requests that touch the docs now build them with `mkdocs build
    --strict`, so a broken link, heading anchor or snippet fails the pull
    request rather than the next Read the Docs build. Broken anchors now fail
    the strict build at all; mkdocs only reported them at INFO before. The
    never-run GitHub Pages build job and the disabled preview-link workflow are
    removed
  - the Linux unit test run now uses the race detector, as the macOS, Windows
    and release runs already did. It ran `make cov`, which has no `-race`, so no
    Linux job had ever run it
  - the security scan uses Trivy 0.75.0 (was 0.74.0). The version is now
    pinned once, in `ci/lib/trivy.sh`, and CI installs the same version the
    local scripts run

- library API (only if you import syver as a Go module)
  - removed exported items nothing used: `resource.HumanOutcomes()`, the
    `resource.Value`, `Values` and `Contains` constants, the
    `resource.Discoverable` and `resource.Dependent` interfaces (both subsets
    of `resource.Resource`, which still declares their methods), and
    `outputs.Discovery.ValidOptions()`

- housekeeping
  - removed scripts and a workflow nothing ran: `ci/build.sh`,
    `integration-tests/run-tests-alpha.sh`, `novendor.sh`,
    `development/push_images.sh` (it pushed nothing: it looked for images named
    `goss_*`), and the manual `docker-integration-tests` workflow, whose pushed
    images nothing pulled because the integration tests build their own.
    `make bench` now runs the benchmarks in every package; it ran none

- release binaries
  - 32-bit binaries (`syver-linux-386`, `syver-linux-armv6`) are no longer
    published. Nothing tested them, and `install.sh` could not install the ARM
    one. Release binaries are now 64-bit only, and `install.sh` refuses a 32-bit
    machine with an error instead of downloading the wrong file. 32-bit systems
    can still build from source
  - a `syver-linux-ppc64le` binary is now published, and `install.sh`
    installs it on a ppc64le machine. CI already ran the integration tests on
    ppc64le under emulation; it now does the same for s390x, which was
    published but never tested

- dependencies
  - built with Go 1.27.2, up from 1.27.1, a security update. It fixes five
    vulnerabilities in `net/http` and its HTTP/2 support (GO-2026-6610 to
    6613 and GO-2026-6617), which syver reaches through `serve` and the
    `http:` check. Building from source still needs Go 1.27 or later
  - routine updates with no change to any flag or rendered output.
    `urfave/cli`, the command line framework, moves to 3.14.0;
    `prometheus/client_golang`, behind the `prometheus` output and `/metrics`,
    to 1.25.0; `gjson`, behind the `gjson` matcher, to 1.20.0; and the
    `golang.org/x` libraries to their current releases

## 0.15.0 based on krameff/goss v0.6.0 - agent sandbox profiles and sbxsyver

- documentation
  - a reference profile for checking the Docker container a coding agent runs
    in, under `examples/agent-sandbox/`, with a guide in
    `docs/containers/agent-sandboxes.md`. Run with `dsyver`, it checks that the
    agent has its tools and workspace and does not run as root, and that the
    operator's credential files and variables, the Docker socket and unfiltered
    egress are NOT in reach, along with the usual hardening flags. It needs
    nothing new in syver

- the container wrappers
  - `dgoss`, `dcgoss` and `kgoss` now find a spec the same way `dsyver`,
    `dcsyver` and `ksyver` do: the first of `syver.yaml`, `syver.yml`,
    `goss.yaml` and `goss.yml`, and the same for the wait file. They only ever
    looked for `goss.yaml`, so on a spec written by `syver add`, which creates
    `syver.yaml`, they staged nothing and the run failed inside the container
    with `open /goss/goss.yaml: no such file or directory`. A directory holding
    only `goss.yaml` behaves exactly as before
  - a `syver_wait.yaml` is now waited on by the goss-named wrappers too, where
    before it was silently skipped
  - the wrapper READMEs called the goss-named scripts forwarding shims that
    behave identically. They are separate copies that differ inside the
    container, where they use `/goss` and a binary named `goss`, and the READMEs
    now say so
  - new `sbxsyver` runs syver inside a Docker Sandboxes sandbox, the `sbx`
    microVMs coding agents run in. It copies syver and the spec in with
    `sbx cp`, runs them with `sbx exec` and removes them again, leaving the
    workspace untouched. A reference profile under
    `examples/agent-sandbox-sbx/` checks that a sandbox is fit to hand to an
    agent: its tools and workspace work, its credential variables hold the sbx
    placeholder rather than a real key, no credential directory is mounted
    in, and its network policy allows and denies what you expect. Released
    alongside the other wrappers

- toolchain
  - built with Go 1.27.1, up from 1.26.8, and `go.mod` now declares `go 1.27.0`,
    so building syver from source needs Go 1.27 or later. Released binaries and
    the container image need nothing new. No check, flag or rendered output
    changes

## 0.14.0 based on krameff/goss v0.6.0 - syver-named variables in the Docker wrappers

- documentation
  - a new step-by-step guide to testing a container image with `dsyver`, in
    `docs/containers/testing-images.md`: write a spec for an image, run it,
    read a failure, and put it in CI so it runs on every image build. The
    container image page now points to it

- the Docker wrappers
  - `dsyver` and the `dgoss` shim beside it gain `SYVER_TEMP_DIR`, so every
    variable they read now has a syver-named form. It pairs with `DGOSS_TEMP_DIR`
    rather than a `GOSS_*` name, because that variable is named after the script
    rather than the product and `GOSS_TEMP_DIR` has never existed.
    `DGOSS_TEMP_DIR` is still honoured, a non-empty `SYVER_TEMP_DIR` wins, and an
    exported-but-empty one cannot shadow it -- the same contract as every other
    pair
  - this fixes the macOS workflow the wrapper README already documented, which
    exports `SYVER_TEMP_DIR` and then runs `dgoss`. `dgoss` ignored the variable
    and fell back to `/tmp`, which is the private directory that example exists
    to work around
  - the wrapper's documentation now leads with the syver-named variables and spec
    filenames throughout. Every `GOSS_*` equivalent still works and `goss.yaml`
    is still read, so no existing setup needs changing

- dependencies
  - routine updates with no change to any flag or rendered output.
    `urfave/cli`, the command line framework, moves to 3.13.0; `gopsutil`,
    which reads process and system information, to 4.26.9; `prometheus/common`,
    behind the `prometheus` output and `/metrics`, to 0.72.0; and `gomega`, the
    matcher library behind every assertion, to 1.44.0
  - `sprout`, the template function library, moves to 1.1.2. Templated specs
    render as before
  - built with Go 1.26.8, up from 1.26.6, which brings the upstream fixes to
    `net/http`, behind `serve` and the `http:` check, and to the runtime and
    compiler

## 0.13.0 based on krameff/goss v0.6.0 - file owners and permissions on Windows

- file owners and permissions on Windows
  - `file:` reports a real `owner` and `group` on Windows. Both previously
    errored as unsupported, and before that they wrote a fabricated `"-1"`, so a
    generated spec asserted an owner nobody had checked
  - two new attributes report the file's permissions: `acl` lists the DACL one
    entry per ACE with principals as `DOMAIN\Name`, and `acl-sid` lists exactly
    the same entries with principals as SIDs. Each entry is spelled the way
    `icacls` prints it, so a failing assertion can be compared against
    `icacls <path>` without translating anything
  - **prefer `acl-sid` for a spec that runs on more than one Windows locale.**
    `BUILTIN\Administrators` is a localised name and a German host calls the same
    account something else, whereas `S-1-5-32-544` is the same everywhere.
    `syver add file` writes `acl`, the readable form; switching is a key rename
  - both are ordinary lists, so the existing array matchers do the work: a bare
    list means those entries are present, `consist-of` means these and no others,
    which is what a hardening control usually intends. The same principal can
    appear twice, which is normal -- on `C:\Windows`, `BUILTIN\Administrators`
    holds `(M)` on the directory and `(OI)(CI)(IO)(F)` for what is inside it
  - `mode`, `uid` and `gid` remain unsupported on Windows and now say why in the
    documentation. `uid` and `gid` are a category mismatch, since Windows
    identifies accounts by SID and those attributes are integers. `mode` is a
    decision: a POSIX mode could only be derived from an ACL lossily, and a
    plausible `0644` computed from a DACL would let a cross-platform spec pass on
    Windows for the wrong reason. `acl` answers what `mode` asks
  - off Windows both attributes error rather than reporting an empty list, so a
    cross-platform spec fails loudly instead of quietly agreeing with itself
  - `docs/windows.md` gains a section on privileges, which it never had: syver on
    Windows is run as an administrator, and the page now says which checks depend
    on that and which deliberately do not

- Windows services read the Service Control Manager
  - `service:` no longer shells out to PowerShell. It reads the SCM directly,
    which removes a subprocess per attribute and fixes a service name containing
    a space -- that never worked through the old command line
  - **`enabled: true` now holds for a service whose start type is `boot` or
    `system`.** Both previously reported as not enabled, because the old
    implementation matched the word "Automatic" and neither of those contains it.
    Every kernel driver and much of the early boot chain is in that category, so a
    spec asserting `enabled: false` against one was passing on a wrong answer
  - six new attributes: `start-type` (`boot`, `system`, `automatic`, `manual`,
    `disabled`), `delayed-start`, `run-as`, `dependencies`, `display-name` and
    `pid`
  - `run-as` is the account as the SCM stores it and is not normalised: Windows
    itself reports `LocalSystem`, `localSystem` and `NT AUTHORITY\LocalService`
    in different places, and syver reports what the machine says. `display-name`
    is localised, so assert the service key name in a spec that must run on more
    than one Windows language
  - `pid` is 0 when the service is not running, and `syver add service` does not
    emit it: a pid changes at every restart, so a generated spec pinning one would
    fail at the next reboot. Assert a range such as `gt: 0`
  - `syver add service` now also writes `start-type`, `delayed-start`, `run-as`,
    `display-name` and, where the service has any, `dependencies`
  - **the check still works without administrator rights**, and is verified that
    way rather than assumed. The service control manager is opened with
    `SC_MANAGER_CONNECT` alone and each service with
    `SERVICE_QUERY_CONFIG|SERVICE_QUERY_STATUS`. The obvious library for this asks
    for all-access on both, which requires elevation, so a read-only check would
    have started demanding it
  - all six attributes error on every other platform rather than comparing against
    an empty value, so a Windows-only attribute in a Linux spec fails loudly

- what a release is verified against
  - lint and the vulnerability scan now run for Windows and macOS as well as the
    host. Both tools resolve per-platform, so until now neither had ever examined a
    Windows-only or macOS-only source file, and a release whose headline is Windows
    support had been tagged without one being linted. They run on the release gate
    and on pushes to the integration branch; pull requests keep the faster
    host-only checks

- container image metadata
  - the published image description now matches the project's own one-line
    description everywhere it appears. The release images and the branch image
    previously carried different text, because one is baked into the release
    configuration and the other is taken from the repository description

## 0.12.2 based on krameff/goss v0.6.0 - mount support on Windows

- version reporting
  - a binary built from source with `make build` now reports the release it
    contains, such as `v0.12.1-3-g<commit>`. It reported `v0.9.4-<n>-g<commit>`
    long after 0.9.4, because releases are tagged on a merge commit that the
    development branch never sees, so the newest tag it could find was an old
    one. Released binaries were never affected, only ones built locally. Set
    `RELEASE_TAG` to override the stamp as before

- dependencies
  - the `go-sysctl` library is gone. `kernel-param:` reads `/proc/sys`
    directly, which is what that library did for the single call syver made,
    and it brought several lint and analysis tools into the dependency graph as
    requirements. No check behaves differently
  - `urfave/cli`, the command line framework, moves to 3.12.0. Every flag,
    command and environment variable behaves as before, and rendered output is
    byte-identical either side of it. One cosmetic change comes with it, from
    upstream: `syver serve --help` no longer lists the global
    `--log-level`/`-L` flag. **The flag still works on `serve`**, in both
    spellings, and `syver --help` and `syver validate --help` are unchanged
  - the container build actions used by CI move to `docker/build-push-action`
    7.4.0 and `docker/setup-buildx-action` 4.4.1. Nothing in a published image
    changes

- windows mount
  - `mount:` now works on Windows for drive letters. `exists`, `filesystem` and
    `usage` are checked against the real volume, where every `mount:` assertion
    previously errored with "not supported on this platform"
  - write the mountpoint as a drive letter: `c:`, `C:`, `C:\` and `C:/` all mean
    the same drive. A volume mounted at a folder path is not covered, and
    asking for one errors saying only drive letters are supported, rather than
    reporting it missing
  - `filesystem` is reported as Windows names it, such as `NTFS`, so a value
    copied from any Windows tool matches
  - `opts`, `vfs-opts` and `source` have no Windows meaning and error there
    rather than answering with an empty value that an empty assertion would
    pass against
  - mapped network drives belong to a logon session, so an audit run as a
    service or over WinRM sees the drives that session sees, not a user's
    mapped drives. Documented on the Windows page

## 0.12.1 based on krameff/goss v0.6.0 - quieter serve logs and nerdctl support

- serve
  - `syver serve` no longer writes `Stale cache[...], running tests` every time
    its result cache expires. The line carried no log level, and a line without
    one passes the log filter at every setting, so even `-L WARN` or `-L ERROR`
    could not silence it; a health endpoint probed every few seconds filled its
    logs with it. It is now a `DEBUG` message, shown with `-L DEBUG` or
    `-L TRACE`. Upstream goss made the same change in goss-org/goss#1092

- dsyver and the dgoss shim
  - `CONTAINER_RUNTIME=nerdctl` is accepted alongside `docker` and `podman`.
    Follows the proposal in goss-org/goss#1048. `dcsyver` is unchanged: its
    compose handling only knows Docker Compose
  - with rootless `nerdctl`, `GOSS_FILES_STRATEGY=cp` now stops at once with an
    error pointing at `mount`. Rootless `nerdctl` cannot copy files into a
    container before it starts, which is exactly what that strategy does, so it
    previously failed partway through with a container already created

- dependencies
  - `golang.org/x/sys` moves from 0.47.0 to 0.48.0. This is the library syver
    uses for Windows system calls, including the registry and the Job Objects
    that end a timed-out command's whole process tree, so it matters most on
    Windows. It is a routine update with no expected change to any check

- container image
  - release images now carry their descriptive metadata on each
    per-architecture image as well as on the multi-architecture index. 0.12.0
    said this was already so for both image kinds; it was true of the moving
    `main` image only, and the release images had it on the index alone. The
    package page read the index either way, so its description was never
    affected

- docs
  - `RELEASES.md` records v0.12.0, including that its tag was re-created on the
    same commit after first being pushed. If you fetched `v0.12.0` before then,
    run `git fetch --tags --force`; the released contents are unchanged

## 0.12.0 based on krameff/goss v0.6.0 - Windows registry grammar and process trees

- windows registry
  - hive names accept the spellings Windows tools actually print. `regedit`'s
    address bar shows `HKEY_LOCAL_MACHINE\...` and `Get-ItemProperty` shows
    `HKLM:\...`; both, and the long forms with the PowerShell colon, now parse
    alongside the short names, case-insensitively. Previously a path copied out
    of either tool had to be hand-edited before syver would take it
  - **new attribute `view:`** -- `32`, `64` or `native`, selecting the WOW64
    registry view a check reads. On 64-bit Windows some keys exist twice, and a
    spec had no way to say which copy it meant: it got whichever syver's own
    architecture saw. `native` is the default and behaves exactly as every
    existing gossfile did, which a test pins rather than assumes
  - `type:` reports the **full** `REG_*` set. `REG_NONE`, `REG_LINK`,
    `REG_DWORD_BIG_ENDIAN` and the three `REG_RESOURCE_*` hardware descriptor
    types previously came back as `UNKNOWN(n)`, so a type assertion against
    them could not be written. `REG_DWORD_BIG_ENDIAN` is deliberately not read
    as an integer: doing so would return a confidently wrong number in the
    wrong byte order, so it renders as hex like the other opaque types
  - a value lookup that misses while a **key of that name exists in the same
    place** now says so. This is the one shape where a truthful answer reliably
    answers a different question from the one asked: `HKLM\...\ProfileList`
    asks about a value and is false, `HKLM\...\ProfileList\` asks about the
    key and is true. Asserting `exists: false` against the first therefore
    PASSES while testing nothing the author intended. The trailing backslash is
    still not guessed at or made optional -- guessing moves the ambiguity
    somewhere you cannot see it -- but the confusable case is no longer silent
  - `REG_EXPAND_SZ` is documented as compared **unexpanded**: a value holding
    `%SystemRoot%\System32` is matched as that literal text. Unchanged
    behaviour, previously unstated

- windows command timeouts
  - a `command:` that timed out killed the process syver started and left
    anything that process had spawned running. `command:` runs through
    `cmd /c`, so the thing syver starts is a shell and the thing that hangs is
    the shell's child -- meaning the leak was the normal case on Windows, not
    an edge one. The process now runs inside a **Job Object** whose closure
    terminates the whole tree
  - this makes Windows **stronger** than Linux and macOS here, which is worth
    stating because the documentation said the opposite. A process that calls
    `setsid` leaves the POSIX process group and is permanently out of reach; a
    process cannot leave a job unless it was created to break away and the job
    permits it. The daemonising case that escapes on POSIX does not escape on
    Windows
  - a command that **succeeds** is untouched. Only a timeout terminates the
    tree, so a check that deliberately starts a background process and exits
    zero still leaves it running
  - the Windows PowerShell probe path used by `service:` had no process-group
    protection at all, and now shares the same mechanism

- container image
  - the package page for the published image showed **no description**. The
    image carried `org.opencontainers.image.description` as a label on each
    per-architecture image, but a multi-architecture image is published behind
    an index, the index carries no labels, and the index is what GitHub
    Packages reads. The same values are now attached as OCI **annotations** as
    well, on the index and on each manifest, for both the release images and
    the moving branch image. Nothing about the images themselves changed, only
    what a registry can read about them without pulling one

- docs
  - the Windows support matrix now records what was **measured** rather than
    what was assumed. `port:` errors with `not implemented yet` on Windows:
    gopsutil ships a Windows backend for connection enumeration, so the row had
    recorded an assumption nobody had checked. `process: status` reads *not
    implemented* rather than *broken*, because that is what the library reports.
    `process: user` **works**, and had read *no data*. The page says where each
    came from, and notes that the `port:` and `mount:` fixtures are skipped, so
    a green Windows suite does not cover them
  - three documentation pages existed but were unreachable from the
    documentation index: **goss vs Syver**, **Windows** and **Testing**. They
    are now listed. Navigation on the published site was unaffected, since it is
    generated from the directory rather than from that list, but anyone reading
    the index as the table of contents was missing them
  - the README now points at **<https://syver.readthedocs.io/>** for full
    documentation rather than at the `docs/` directory, and says plainly that
    the site is built from `main`, so it shows the latest release rather than
    unreleased work
  - `RELEASES.md` gained a **Re-cut tags** section. Two entries pointed at "the
    note below" for the detail of why their tag was re-cut, and those notes had
    been moved out of the file, so both references led nowhere. The section
    names the four tags that were deleted and re-created after first being
    pushed, and says what a clone that fetched one of them beforehand has to do:
    `git fetch --tags --force`, since git will not correct a stale tag on its own

- tests
  - the platform fixture harness asserted the **exit code and nothing else**,
    so a suite that quietly got smaller still reported a clean pass. It could
    not see an assertion that stopped existing, nor one that turned into a skip,
    because a skipped assertion never fails and over a third of these fixtures
    use `skip: true`. Fixtures now declare `# expect-count:` and
    `# expect-skipped:` alongside the existing `# expect-exit:`, in the same
    inline form, and every one of them has been seeded. `Failed` is deliberately
    not pinned, since it depends on the host, which is what the exit code is for
  - each platform run now ends with a line naming the platform, the fixture
    count, the total assertions and the total skipped. The per-platform CI jobs
    are named identically and all render as an identical green tick, while the
    suites behind them differ by close to an order of magnitude
  - the Docker distro suite checked its expected assertion counts with a quiet
    `grep -q`, so a mismatch aborted the run with no message: the operator saw a
    non-zero exit and had to scroll back through the validate output to work out
    which of the three numbers had moved. It now names both sides, and prints
    the counts it matched on a pass. The pass condition itself is unchanged

- docs
  - the Windows coverage table in `docs/windows.md` had drifted from the
    fixtures it describes. It said `interface` asserted nothing, when that
    fixture has two live entries including an absent-adapter case, and it
    omitted `autoadd`, which is the fixture that really asserts nothing. Four
    other rows undercounted. Every row is now measured, an assertion column has
    been added, and the re-derivation instructions point at the
    `# expect-count:` directive each fixture now carries, which is checked on
    every run and so cannot drift silently
  - both `docs/windows.md` and `docs/testing.md` now explain the **skip
    cascade**: a resource whose existence check fails has its remaining
    attributes reported as skipped rather than failed, so one missing file turns
    five further assertions into skips. That is why the same fixtures skip 33
    assertions driven from Linux and 19 on a real Windows host, and it is why a
    resource quietly disappearing shows up as a rise in skips rather than a
    failure
  - the command support matrix in `docs/platforms.md` understated macOS and
    Windows. It marked `serve` on Windows as never tried, and `serve` and
    `validate` on macOS as working but without automated tests. All three run on
    every push and pass, as do `add` and `help` on both platforms. The cells are
    now measured from CI job logs rather than estimated, and the page says which
    log lines prove them, because the workflow derives its target from `go env`
    and so tells you a lane is wired up rather than that it ran. `autoadd` and
    `render` are unchanged: `autoadd`'s fixture is skipped on both platforms and
    `render` has no fixture anywhere


- windows
  - a `mount:` check on Windows said the **mountpoint was not found**, blaming
    the path the operator wrote for what is actually a missing implementation.
    It now says it is not supported on this platform. This is Windows-only:
    `mount:` is already fully supported on macOS, through the same POSIX lookup
    Linux uses, so neither platform's behaviour changes. The fix is a platform
    capability check placed before the shared lookup rather than a reordering
    of it, so supported platforms take exactly the path they did
  - `process: status` returned an **empty list and no error** on Windows, where
    the underlying library cannot read process state at all. The check ran,
    found the process, reported nothing about it and passed. It now errors when
    every matching process fails to read, while still tolerating a process that
    exits between being listed and being read when others were read
    successfully. **Note the boundary:** where exactly one process matches,
    which is the common case for a single-instance daemon, those two are the
    same event and the check errors rather than tolerating it. That is the
    intended trade: an error naming the cause is better than an empty result
    reported as success for a process that demonstrably exists.
    `process: user` had the same shape and gets the same rule
  - `syver add mount` on Windows now **fails** instead of silently writing an
    `exists: false` entry it never verified. It is the same fix seen from the
    `add` side: the old mountpoint-not-found error was excluded from
    propagation as an ordinary "not a mount" answer, and the honest
    not-supported error is not
  - a gossfile include written as an absolute Windows path (`C:\...`) was
    resolved relative to the including file instead, because the absoluteness
    test was a literal check for a leading `/`. Paths beginning `/` still behave
    exactly as before on every platform. **A UNC path (`\\server\share\...`)
    now resolves too**, where it was previously joined onto the including file's
    directory and silently failed to resolve. That follows from using the
    platform's own definition of absolute, and makes a gossfile on a Windows
    file share usable as a shared include
  - `~\Documents\x` did not expand on Windows. Home-directory expansion split
    the path on `/` only, so the whole string was read as an account name

- autoadd
  - `syver autoadd` now honours `--log-level` / `SYVER_LOGLEVEL`, and its
    output carries the same timestamped format as every other subcommand. It
    was the one verb that never installed the level filter, which did not matter
    while nothing in that path logged. The warning below made it matter
  - `syver autoadd` **silently skipped** any resource whose existence check
    failed, making an unreadable resource indistinguishable from one that is
    genuinely absent. It now reports the reason and carries on, rather than
    either hiding it or aborting the whole run over one entry. Lookups that ran
    and found nothing, such as a path that is not a mount or a service that is
    not registered, stay quiet: those are answers, not failures

## 0.11.2 based on krameff/goss v0.6.0 - signed SBOMs and a patched base image

- supply chain
  - every release now publishes a **software bill of materials**, one SPDX 2.3
    document per binary, named to match the binary it describes
    (`syver-linux-amd64.spdx.json` beside `syver-linux-amd64`). SPDX was chosen
    over CycloneDX because it is the format most compliance consumers expect,
    and the format is what downstream automation binds to
  - the SBOMs are **GPG-signed with the same key as the checksum file**, so
    everything in a release carries a signature from one key rather than
    leaving you to guess which artifacts are authoritative. The published key
    is unchanged and verification is documented as before

- container image
  - the published image now upgrades its Alpine packages at build time. The
    base image is republished infrequently, so building alone shipped whatever
    package set had been baked into it months earlier, and the container scan
    was reporting OpenSSL advisories against the published image as a result.
    Syver's own binary is statically linked with cgo disabled and calls none of
    those libraries, so nothing syver does was exploitable through them, but
    this image is documented as a base image and an unpatched package here is
    inherited by every downstream `FROM`

- docs
  - `RELEASES.md` said Syver "continues goss's version numbering... so that
    `v0.6.0` means the same lineage point in both projects". Read cold, that
    implies upstream `goss-org/goss` released a v0.6.0. It did not; its versions
    run to v0.4.x. This project released v0.5.0 and v0.6.0 itself, under the
    name `krameff/goss`, before the rename. The lineage section now says so,
    and says plainly that `krameff/goss` and Syver are one project under two
    names rather than two projects. It also listed a `v0.4.0` tag that has
    never existed in this lineage

## 0.11.1 based on krameff/goss v0.6.0 - documentation site corrections

- docs and CI, committed directly to `devel`
  - `docs/schema.yaml` sent you to another project's documentation. Its field
    descriptions linked to `goss.rocks` in nine places, and that schema is what
    README and `docs/gossfile.md` tell you to load into your editor from
    `raw.githubusercontent.com`, so hovering a field opened upstream goss's site
    rather than Syver's. They now point at Syver's own pages. The two
    `#patterns` links have no Syver equivalent and go to
    `gossfile.md#matchers`, which is where `docs/gossfile.md` itself sends a
    reader looking for the same thing
  - `docs/windows.md` was absent from the nav and unreachable from the published
    site. It is the page 0.11.0's own notes tell you to read, so it was reachable
    only by typing the URL
  - every "Edit this page" link on the documentation site returned a 404.
    `edit_uri` named a `master` branch that this repository has never had
  - `docs/goss.yaml` linked twice to a README section whose heading the rename
    had changed, so both links landed at the top of the page instead of at
    "Manually editing Syver files"
  - the documentation footer now carries Krameff Solutions Ltd's copyright
    alongside the original author's. The footer's Medium icon, which pointed at
    the upstream author's blog, has been removed; the post itself is still
    linked from README where it is cited
  - Dependabot targets `devel` explicitly. It had set no `target-branch`, so it
    followed the repository default, and that default moved from `devel` to
    `main`; dependency pull requests would have opened straight against the
    release branch. Nothing about syver itself changes
  - two step names in the container image workflow still said goss
  - README and [goss vs Syver](https://github.com/krameff/syver/blob/main/docs/goss-vs-syver.md)
    now say plainly that Syver has diverged from upstream and does not track it.
    Neither said so, and a reader could reasonably have assumed the fork stays in
    step with `goss-org/goss`. The gossfile format is a separate promise and is
    still held stable

## 0.11.0 based on krameff/goss v0.6.0 - Windows: stop returning confident wrong answers

- feature/windows-truthfulness branch
  - **Windows specs that passed before this release may now fail.** That is the
    point of it: they were not being checked. Re-run your Windows specs after
    upgrading, and read
    [the Windows page](https://github.com/krameff/syver/blob/main/docs/windows.md)
    for the full list and what to do instead
  - `package: <name>: {installed: false}` used to pass for every package name on
    Windows, having checked nothing at all. Windows has no package-manager
    backend, so syver fell through to the RPM one, and a missing `rpm` was read
    as "not installed". It now reports an error naming the problem. `syver add
    package` fails the same way, because there is no honest "installed: unknown"
    to write
  - `registry: <key>: {exists: false}` used to report a key that exists but
    cannot be read as absent, which is backwards for the hardening specs
    registry checks are usually written for. Access denied and genuinely absent
    are now told apart
  - `service: <name>: {enabled: false}` / `{running: false}` used to pass for a
    service that does not exist, so a typo in a service name looked like a
    disabled service. It now errors. Detection no longer depends on
    English-language Windows output, so it behaves the same in every locale
  - `syver add service <name>` fails for a service that does not exist rather
    than writing a plausible block for a name that was never there
  - `syver add file <path>` omits `mode`, `owner` and `group` on Windows rather
    than writing `"-1"` for each. It still exits 0
  - `user:`, `group:` and `interface:` now tell "the lookup ran and found
    nothing" apart from "the lookup could not run". A genuinely absent account
    still reports `exists: false` exactly as before. A lookup that failed, such
    as an unreachable domain controller on a domain-joined host, now errors
    instead of being reported as absent
  - **security:** a service name from a gossfile was interpolated into a
    PowerShell command line using Go string quoting, which is not PowerShell
    quoting. A name containing a PowerShell subexpression was executed rather
    than treated as text. Anyone who could write or generate your gossfile could
    run commands as syver on Windows. Names are now quoted so that nothing in
    them is evaluated. This affects Windows only, and the defect predates this
    release
  - `user: <name>: {groups: ...}` does not work on Windows and is now documented
    as broken rather than partially working. It fails for every user, because
    every Windows access token carries an entry that is not a group. It fails
    loudly rather than returning a wrong list
  - `uid` and `gid` are documented as unavailable on Windows rather than
    unimplemented. Windows identifies accounts by SID, and these attributes are
    integers, so there is no value to report
  - a malformed `--vars-inline` value is now rejected while the flag is parsed,
    and the error names the flag and quotes the value syver actually received.
    It previously failed later, while loading vars, by which point a
    shell-mangled command line has usually left a stray argument that gets read
    as a subcommand, so the error pointed nowhere near the flag. This is not
    Windows-only, but `cmd.exe` is where it bites: it does not treat `'` as a
    quote character, so `--vars-inline '{inline: bar}'` is split and the flag
    receives only `{inline:`. Seeing that fragment quoted back is what tells you
    the shell split it. The `SYVER_VARS_INLINE` and `GOSS_VARS_INLINE`
    environment variables are validated the same way and name the variable
  - three dependencies moved: `golang.org/x/crypto` to v0.56.0,
    `github.com/shirou/gopsutil/v4` to v4.26.8 and
    `github.com/prometheus/common` to v0.71.0. Nothing changes for a gossfile.
    The x/crypto advisories are in its SSH code, which syver does not use;
    gopsutil backs `process:` and `port:`, so both were re-run on Windows and
    Linux against the versions that ship
  - `port:` is documented as not implemented on Windows rather than untested.
    It was measured, and every assertion returns "not implemented yet", so the
    matrix now says so instead of leaving a reader to find out
  - new [Windows page](https://github.com/krameff/syver/blob/main/docs/windows.md)
    covering what works, what does not and why, which limits are permanent, and
    what the Windows test suite actually exercises
  - `syver serve` documentation now records that the endpoint is
    unauthenticated and that a failing check carries the underlying error text

## 0.10.0 based on krameff/goss v0.6.0 - gossfile templating moved from sprig to sprout

- feat/sprig-sprout-change branch
  - the template function vocabulary available inside `{{ }}` blocks in a
    gossfile changed. `github.com/Masterminds/sprig/v3` has gone quiet since
    its last release; `github.com/go-sprout/sprout` is the maintained
    community successor, and its `sprigin` package is a near drop-in
    replacement
  - no function is lost. Sprig had 211 functions, sprout has 293; the extra
    82 are new names (`toYAML`, `base64Encode`, `pathBase`, `uuidv7`, hash
    functions, case-conversion helpers) rather than replacements
  - five functions render differently than before, all because sprout fixed
    a sprig bug rather than introduced one: `snakecase`, `camelcase` and
    `kebabcase` no longer produce doubled separators on multi-space input,
    and `plural`/`reverse` return a value instead of erroring on inputs they
    previously couldn't handle. A gossfile that leaned on the old buggy
    output will render differently now. See
    `go-sprout/sprout`'s `SPRIG_TO_SPROUT_CHANGES_NOTES.md` for the full list
    if a gossfile uses less common functions
  - sprout prints a deprecation warning at render time for some function
    names, which sprig never did. It applies to 55 of the 95 names sprout
    marks as deprecated, mostly the `must*` and `regex*` families and the
    older hash spellings such as `sha256sum`. The remaining 40 are silent,
    and those include the case-conversion aliases `upper`, `toupper`,
    `uppercase` and their lower equivalents. A gossfile using a warned name
    still works; the warning tells you the name has a newer spelling
  - `toUpper` and `toLower` never warn, whichever library is underneath.
    They are the names sprout recommends, and syver defines its own versions
    that take priority over sprout's, so a gossfile using them is unaffected
  - worth knowing if you read Sprout's own documentation: three function
    names there are not the ones syver uses. `toUpper`, `toLower` and
    `regexMatch` are syver's own and take priority. The behaviour is
    unchanged from previous releases, but it differs from what Sprout
    documents. `toUpper` and `toLower` accept a string and nothing else, so
    `{{ toUpper 42 }}` stops the run with an error naming the line, where
    Sprout's own versions accept any value and render nothing for one they
    cannot convert. A check that renders nothing would otherwise pass having
    asserted nothing, so the stricter form is deliberate
  - `toupper`, `tolower`, `uppercase` and `lowercase` now work where they
    previously failed to parse. Sprig had no such functions, so a gossfile
    using one would have failed to render; under sprout they resolve. This
    is additive and changes nothing for an existing gossfile
  - `docs/gossfile.md`'s `get` examples were updated to the pipe form
    (`{{ $dict | get "key" }}` instead of `{{ get $dict "key" }}`), because
    unlike `upper`, `get` does warn on the old argument order under sprout.
    Both forms still work; only the dict-first one now prints a warning
  - a long-stale `docs/goss.yaml` example that sprig genuinely could not
    parse (a stray space inside `{{ }}`, not a sprig limitation as its TODO
    comment claimed) is restored and renders correctly
  - `github.com/Masterminds/goutils`, `github.com/huandu/xstrings` and
    `github.com/shopspring/decimal` drop out of the dependency tree along
    with sprig; `github.com/go-sprout/sprout` is the only addition.
    `golang.org/x/crypto` and its `.trivyignore.yaml` openpgp suppression
    both stay, since sprout needs the same bcrypt template functions sprig
    did
  - `golang.org/x/crypto` moved to v0.56.0. It arrives indirectly through
    sprout's bcrypt functions, and the two advisories fixed in that version
    are in its SSH code, which syver does not use. The bump keeps the
    dependency scanners quiet rather than fixing anything reachable

## 0.9.4 based on krameff/goss v0.6.0 - housekeeping

- fix/docker-image-branch-triggers branch
  - the `:devel` container image is no longer published. It was never documented
    and nothing referenced it, while building it cost a full two-architecture
    image build and push on every commit to `devel`, documentation-only ones
    included. If you found and pinned `ghcr.io/<owner>/syver:devel`, move to
    `:latest` for releases or `:main` for the current release branch. The stale
    `:devel` tag will be removed from the registry rather than left to resolve
    silently to old code
  - the `:main` image is no longer rebuilt for documentation-only changes, so it
    now stays at the last commit that actually changed code
  - the release images are unaffected. `:latest` and the versioned tags are built
    by goreleaser on the tag push and never came from this workflow

- fix/gofmt-and-modtidy branch
  - no functional change: source formatting tidied, and `go.mod` now records
    `go 1.26.0` rather than `go 1.26`, so `make fmt` and `make lint` both run
    clean

- fix/release-gate-lint branch
  - the gate that runs before a release is built now lints as well as testing,
    so every release from here on has been linted rather than assumed clean.
    Nothing about syver itself changes

## 0.9.3 based on krameff/goss v0.6.0 - dependency maintenance

- deps/update-2026-08-29 branch
  - a routine refresh of fifteen dependencies. Nothing changes for anyone
    running syver: no check behaves differently, no output moved, and the CLI
    and gossfile format are untouched
  - this is maintenance rather than a security fix. The vulnerability scanners
    were already reporting nothing before the update, and still are
  - of the four direct dependencies that moved, two are the DNS client behind
    the `dns` resource and the command line framework. The rest are indirect
  - syver now builds against one YAML library family rather than two. The test
    assertion library was the last thing pulling in the unmaintained
    `gopkg.in/yaml.v3`, and it has moved to the same maintained fork syver
    itself adopted in 0.9.1, so that package is gone from the build entirely

## 0.9.2 based on krameff/goss v0.6.0 - timeout reporting, unknown key warnings and release plumbing

- fix/drop-legacy-artifacts branch
  - releases no longer build duplicate `goss-` named binaries. Nothing used them
  - a scratch tag such as `vtest` can no longer trigger a signed release

- feat/command-output-ownership branch
  - `serve` no longer hangs forever when a check starts a background process. It
    now gives up on that check after about 35 seconds instead
  - documented that a command which detaches itself survives its own timeout
  - documented the fixed 30 second bound on the checks syver runs for you

- fix/ci-concurrency branch
  - pushing again to a branch now cancels the CI run still in flight for the
    previous push, so results arrive sooner and only the newest commit is
    reported on

- fix/add-swallows-timeout branch
  - `syver add` no longer records a package as missing when the package manager
    stops responding. It reports the failure instead
  - `syver add` no longer drops file owner and group when the directory service
    stops responding. It reports the failure instead

- fix/windows-powershell-timeouts branch
  - raised the Windows powershell timeouts, which were failing CI on slow runners
  - Windows integration tests no longer fail on a slow CI runner

- feat/toplevel-key-guard branch
  - a gossfile with a typo'd or unrecognised top-level key -- `prot:` instead
    of `port:`, or a key from a newer syver than the one running -- now gets a
    warning naming the file, the line, and a suggestion when one is close
    enough. It used to be dropped without a word, and the run would report a
    clean pass having checked less than it claimed
  - this warning does not fail the run or change its result. A top-level key
    beginning `x-`, and any block that exists only to carry a shared YAML
    anchor, is exempt and never warns
  - covers YAML gossfiles only; JSON gossfiles have the same gap and are not
    covered yet. `--vars` files are never checked, since they have no fixed
    vocabulary to check against
  - breaking change for library users only, not for the CLI: the exported
    `ReadJSONData` function takes an additional `path string` argument, naming
    the spec the data came from (used only to say which file a warning above
    came from). Nothing shells out to `syver` differently, and gossfile
    behaviour is unchanged either way. If you call `ReadJSONData` directly as
    a library, pass the file path if you have one, or `""` if you don't

## 0.9.1 based on krameff/goss v0.6.0 - Correctness fixes and CI gating

- feat/yaml-fork branch
  - YAML handling moved to the maintained fork of go-yaml. Output is unchanged
  - a gossfile that mixes a `<<:` merge with an unusual key now reports a parse
    error instead of crashing

- feat/trivy-gate branch
  - security scanning now fails the build on findings. It used to print them and
    pass anyway
  - updated a dependency, clearing two high severity advisories
  - the scanner is pinned, also checks for committed secrets and Dockerfile
    problems, and can tell "found something" from "could not run"
  - fixed a check that kept advising us to remove suppressions still in use

- feat/trivy-ignore-yaml branch
  - accepted risks now record why they were accepted, in a form tooling can read
  - the Dockerfile is scanned too. It runs as root, which is deliberate and now
    written down

- fix/timeout-message branch
  - a command that times out now says how long it waited
  - a command that failed to start could report success, so a check expecting
    exit status 0 would have passed for a command that never ran
  - a negative `timeout:` left a command running with no limit. It now warns and
    uses the default
  - fixed a race that could corrupt what a timed-out command reported
  - warnings about a spec now appear once, instead of on every check

- fix/ci-branch-filter branch
  - removed a workflow filter that had never matched anything
  - a test that failed because of its own setup now says so, instead of looking
    like a timing problem

- fix/release-path-gating branch
  - releases are now gated. Nothing previously checked the commit a release tag
    pointed at
  - code analysis runs on the release branch, not just the development branch

## 0.9.0 based on krameff/goss v0.6.0 - Correctness and shutdown fixes

- feat/patches branch
  - **breaking:** `--format structured` now exits non-zero when checks fail. It
    always exited 0, so a failing run reported success to anything reading the
    exit code
  - **breaking:** `/healthz` no longer reports a failing host as healthy. Its
    status comes from the results, so no `Accept` header can override it.
    `--format prometheus` still exits 0 by design: it renders metrics, not a
    verdict
  - **library API:** `Validate` and the top-level entry points now take a
    `context.Context` as their first argument
  - an empty matcher such as `stdout: {}` now reports a syntax error instead of
    crashing, and a panic in one check fails that check rather than the process
  - `syver add` no longer writes empty list matchers, and `render` no longer
    prints `contents: null`. None of them asserted anything. Writing one
    yourself now warns
  - Ctrl-C stops commands that are already running instead of orphaning them,
    and `syver serve` shuts down cleanly on SIGTERM
  - a cancelled run reports `context canceled` instead of exit status -1, which
    was indistinguishable from a process killed by a signal
  - a hung `systemctl`, `rpm`, `apk` or `getent` no longer wedges `serve`
    forever
  - warnings appear once per attribute instead of once per check, so they no
    longer flood the log under `serve`

## 0.8.0 based on krameff/goss v0.6.0 - Registry-driven dispatch

- modularization branch
  - FEAT-007: registry-driven dispatch (Modularisation, Phase 1). Verified
    no-op internal refactor -- `./ci/golden-baseline.sh verify` passes
    against all 204 pre-refactor goldens -- with exactly one deliberate
    behaviour change (see below)
  - new `resource.Descriptor`/`Register`/`Descriptors()` (`resource/descriptor.go`)
    replaces the old `registerResource`/`Resources()` registry; a
    mutex-guarded, panic-on-duplicate table mirroring
    `outputs.RegisterOutputer`
  - `matching` is registered for the first time -- it had no `init()` at
    all before this. goss-modular (the prior-art branch this spec's design
    was informed by) couldn't register it without colliding with a
    `MatchingResourceKey = "mount"` copy-paste bug it never fixed; Syver
    fixed that bug in `802454a` and can register cleanly
  - `resource/resource_list.go` (1,629 generated lines) and
    `resource/resource_list_genny.go` deleted outright, along with the
    `genny` dependency and the Makefile `gen` target. Replaced by one
    generic `ResourceMap[T, ST, PT]` (`resource/resource_map.go`) carrying
    `AppendSysResource`/`AppendSysResourceIfExists`/`UnmarshalJSON`/
    `UnmarshalYAML` for all 17 types via type aliases (`type PortMap =
    ResourceMap[Port, system.Port, *Port]`, etc.)
  - new `dispatch.go` (root package): one `configAccessors`/
    `discoveryAccessors` table replaces the switch/list/map literals
    that used to be duplicated once per type across `syver_config.go`,
    `discovery_config.go` and `add.go`. An `init()`-time guard panics if
    the accessor tables and the resource registry ever fall out of sync
    (the resolution of `syver_config.go`'s old `// FIXME: Can this be
    moved to a safer compile-time check?`)
  - `syver add`'s 16-case switch (`add.go`) replaced with a descriptor
    lookup by name; a live-field accessor (not a copy) keeps newly-added
    resources actually landing in the written file
  - `cmd/syver`'s ~180-line hand-written `add` subcommand list replaced
    with a loop over the resource registry
  - fixed `resource/validate.go` deriving a resource's printed type via
    `reflect.TypeOf` instead of calling `TypeName()` -- the reflect-based
    version breaks for any out-of-package type, which matters once
    external types exist (see below)
  - **the one deliberate behaviour change:** `Matching.SetSkip()` was a
    no-op, so `util.WithDisabledResourceTypes("matching")` silently failed
    to disable it (`total=1 skipped=0 failed=1` instead of `total=1
    skipped=1 failed=0`). Fixed; no golden exercises
    `DisabledResourceTypes` (there is no CLI flag for it), so this changes
    no golden. Regression test:
    `TestMatchingSetSkipDisablesValidation`
  - new conformance suite (`resource/conformance_test.go`), driven by the
    descriptor registry, gives the 15 previously-Go-untested resource
    types (of 17) real coverage for the first time
  - test floor: 339 -> 365 cases, still 7 packages, `-race` clean;
    `make check` clean (vet, lint, lint-markdown, gofmt), and the Docker
    integration suite passes 7/7 with its three hardcoded per-distro
    assertion counts (106/127/126) unchanged -- which is the no-op proof

## 0.7.0 based on krameff/goss v0.6.0 - Rename to Syver
# Keeping versioning due to goss legacy compatability

**Renaming release.** goss becomes Syver. Your gossfiles need no changes:
`gossfile:`, `goss.yaml`, the `GOSS_*` environment variables, `-g`, and the
`dgoss` / `dcgoss` / `kgoss` wrappers all keep working.

The breaking changes are limited to things that referenced the product by name
(the binary is now `syver`, plus the User-Agent, checksum filename, container
image and Go module path).

- **Upgrading:** [docs/goss-vs-syver.md](docs/goss-vs-syver.md#upgrading-from-krameffgoss-v060)
- **Full side-by-side of what did and did not change:** [docs/goss-vs-syver.md](docs/goss-vs-syver.md)

### Detail

- syver_initial branch
  - `/metrics` now serves the `outputs` private registry, not the default global one
  - added `outputs.MetricsRegistry()` accessor
  - registry initialised eagerly at `serve` startup from process-level format options
  - fixes `integration-tests/run-serve-tests.sh:102`; test assertion unchanged
  - module path `github.com/krameff/goss` -> `github.com/krameff/syver`
  - `package goss` -> `package syver`; 138 import lines across 85 files
  - `GossConfig`/`GossMatcher`/`Gossfile` and compounds -> `Syver*`
  - `cmd/goss/goss.go` -> `cmd/syver/syver.go`
  - genny source `resource/resource_list_genny.go` updated, not the generated file
  - wire contracts unchanged: nagios prefix, junit suite name, `goss_tests_*` metrics, `gossfile:` keys and struct tags, `GOSS_*` env vars, User-Agent, media type
  - `Makefile` `release/goss-%` -> `release/syver-%`; `make build` works again
  - `.goreleaser.yaml` gains `project_name: syver`; binary, main, ldflags and image repo renamed
  - second archives entry `archives-legacy` still emits `goss-<os>-<arch>`
  - `Dockerfile` installs `syver`; `/goss` kept as a second volume
  - `install.sh` and `release-build.sh` repointed at `krameff/syver`
  - `syverfile:` accepted as an input alias for `gossfile:`, never emitted on write
  - `gossfile:` wins on collision, with one warning
  - config filename probe: `syver.yaml`, `syver.yml`, `goss.yaml`, `goss.yml`
  - `add` writes back to whichever file the read resolved to
  - CLI name `syver`; `--syverfile` aliases `gossfile`/`g`; `add syver` aliases `add goss`
  - 16 `SYVER_*` env vars paired with `GOSS_*`; an exported-empty one no longer shadows
  - `syver_tests_*` metrics emitted alongside `goss_tests_*`
  - `vnd.goss-` and `vnd.syver-` both accepted, the client's own prefix echoed back
  - no Accept header still answers `vnd.goss-`
  - first valid Accept candidate honoured, not discarded by a later invalid one
  - User-Agent -> `syver/` (intended break)
  - new wrappers `dsyver`, `dcsyver`, `ksyver`; `dgoss`, `dcgoss`, `kgoss` kept as shims
  - wrappers resolve the binary as `which syver` then `which goss`
  - wrappers stage `syver.yaml` before `goss.yaml`, wait step gated on the same set
  - `ksyver` in-pod exec pointed at the files it actually stages
  - tests 282 -> 325
  - renamed docs, site branding (mkdocs.yml), and repo-hygiene references from goss to Syver
  - wrappers now honour `SYVER_*` env vars too, same precedence as the binary
  - `dgoss`, `dcgoss`, `kgoss` shims paired as well, so both names behave identically
  - harness variables `GOSS_BINARY`/`GOSS_ARGS` -> `SYVER_BINARY`/`SYVER_ARGS`
  - windows validate fixture repointed at `release\syver-windows-amd64`
  - `docs/installation.md` checksum file corrected to `syver_<ver>_SHA256SUMS`
  - new `docs/goss-vs-syver.md`: side-by-side comparison, linked from README and nav
  - `docs/migrations.md` restructured into tables; content unchanged
  - serve integration tests now report failures: `cleanup()` captured no exit code, so every failure passed
  - same script's `[[ ]] && log_fatal` tail meant a passing run's natural status was 1, also masked
  - `killall` in that trap guarded, so reaping nothing cannot fail a clean run
  - Go toolchain 1.26.5 -> 1.26.6 for the stdlib fixes; `go.mod`/`go.sum` already tidy
  - `install.sh` wrapper branch `master` -> `main`; the old value 404'd unless `GOSS_VER` was pinned
  - `install.sh` now installs `dsyver`, keeping `dgoss` alongside as a shim
  - dead `Dockerfile_*.md5` cache branch removed from `test.sh`; no such file ever existed
  - `build_images.sh` labels `image.title` and `rocks.goss.dockerfile-md5` renamed to syver
  - docker object names renamed: image `goss_<os>` -> `syver_<os>`, container `goss_int_test_*`, network `goss-test`
  - the `/goss` bind mount and the `goss/` fixture tree keep their names, matching the file-format rule
  - `install.sh` takes `SYVER_VER`/`SYVER_DST`, still honouring `GOSS_VER`/`GOSS_DST`
  - an exported-but-empty `SYVER_VER` falls through to `GOSS_VER` rather than shadowing it
  - `docs/installation.md` manual-install block now names the `syver-<os>-<arch>` assets
  - signing key updates
  - new release signing key, fingerprint `CD218D529C95DC65A71F18D84C9E5095CABE5092`
  - key file `krameff-goss-key.asc` -> `krameff-syver-key.asc`; import the new one to verify 0.7.0+
  - `.goreleaser.yaml` and `docs/installation.md` repointed at the new filename
  - serve integration tests now wait for the server to bind before asserting
  - previously only darwin slept; on linux the first curl raced the listener
  - cross-arch runs never won that race: ppc64le needs ~500ms to bind under qemu
  - serve tests also assert the `vnd.syver-` and `syver_tests_*` side, not just `goss`
  - `ci/security-scan.sh` accepts podman, not just docker, so trivy runs on this sandbox
  - a skipped trivy scan now says so in a summary line instead of exiting 0 silently
  - removed the goss-era asciinema demo from the README
  - `serve` no longer runs on a zero-value `http.Server`: read, read-header and idle deadlines set
  - `WriteTimeout` deliberately left unset; validation runtime is set by the spec, and a `command` resource can legitimately run for minutes
  - `serve` registers on its own `ServeMux` instead of `DefaultServeMux`
  - `syverMu` is now actually taken: concurrent cache misses collapse to one validation instead of one per request
  - the mutex had been allocated and never locked since upstream, so a burst of probes ran N full sweeps of the system
  - `color.NoColor` writes collapsed onto a `sync.Once` in `outputs` and `serve`
  - that was a genuine write-write data race in `serve` mode, where JSON/JUnit responses render concurrently; `go test -race` reports it against the previous code
  - wrapper staging directory is no longer world-writable at the top level
  - the 0777 directory the container mounts now nests inside the 0700 directory `mktemp -d` creates, so other local users cannot reach the staged `syver` binary the container then executes
  - applied to all six wrappers: `dsyver`/`dgoss`, `dcsyver`/`dcgoss`, `ksyver`/`kgoss`
  - `docs/schema.yaml` gains `contents`; `contains` kept but described as deprecated
  - `serviceTest` no longer requires `skip`: it was the only definition that did, and it rejected the output of `syver add service`
  - `contents` accepts null as well as an array, which is what `syver render` emits for a file resource that does not set it
  - `docs/goss.yaml` example switched from the deprecated `contains:` to `contents:`
  - `docs/rendered_syver.yaml` regenerated from the current binary; it had drifted, and now validates cleanly against the schema
  - README's yajsv sample output corrected; it showed a duplicated block and two failures that the schema no longer produces
  - `docs/platforms.md` documents `SYVER_USE_ALPHA` alongside the legacy `GOSS_USE_ALPHA`
  - the alpha bypass hint printed on macOS/Windows now names `SYVER_USE_ALPHA`; `GOSS_USE_ALPHA` still works
  - `docs/installation.md` GoReleaser output path corrected; it still named a `goss` build id and binary
  - a `command:` resource that times out now has its process group killed
  - previously only the timeout error was returned: the child kept running, reparented to init, with its goroutine parked in `Wait`. Under `serve` that leaked one process per cache refresh against a hanging command
  - killing the direct child is not enough, because commands run through `sh -c` and the hang is usually the shell's own child; the whole group is signalled instead
  - Windows keeps `exec.CommandContext`'s default (the started process only): a process tree there needs a Job Object, which is out of scope while Windows support is alpha
  - `go test -race ./...` is clean, and `ci/go-test.sh` now runs it
  - the suite could not pass under the detector before, which is why the `color.NoColor` write-write race above went unnoticed for the project's entire history
  - the cause was two `t.Parallel()` tests in serve_test.go both retargeting the process-global logger via `log.SetOutput`; every race the detector reported came from test parallelism, none from the CLI, which never loads configs concurrently
  - `mkdocs.yml` `site_url` still pointed at `goss.readthedocs.io`, which would have published this fork's site with upstream goss's canonical links, sitemap and OG metadata
  - `docs/container_image.md` documented `docker exec weby /syver/syver autoadd nginx`; `/syver` is an empty VOLUME and the binary installs to `/usr/bin`, so the documented command could not work
  - `docs/cli.md`'s `validate --loglevel` block listed a `FATAL` level that does not exist and described `serve`'s healthcheck behaviour; replaced with the five levels `logs.go` actually defines
  - `docs/testing.md` was absent from the nav and unreachable from the published site
  - both wrapper READMEs pointed at `/goss/docker_output.log`; the scripts mount `/syver`
  - `GOSS_FILE`'s documented default understated the real four-name probe
  - the dsyver macOS instructions downloaded a versioned tarball this project has never produced
  - `docs/goss.yaml` linked to `docs/manual.md`, which does not exist
  - `ksyver`'s own usage text contradicted its coded `GOSS_CONTAINER_PATH` default
  - `command:` documented as executable input, and `serve` documented as unauthenticated and echoing command output verbatim
  - removed the stale `.golangci.bck.yaml`; the dead docs-preview workflow keeps its `if: false` but gains the reason and a corrected project slug
- release signing and resource-type fixes
  - the release workflow now verifies, before building, that the imported GPG key is the key this project publishes. The `v0.7.0` run failed after 3m27s with `gpg: skipped "B2F0081380DB3968A9475BDE829BD6789AB4CEF0": No secret key` -- a fingerprint matching neither the key published at the time nor the one that replaced it, so the `GPG_PRIVATE_KEY` secret does not hold the published key
  - `docs/installation.md` and `docs/migrations.md` cited the superseded `326F2A90...67CD` fingerprint after the key file was rotated; both now name the published `CD218D52...5092`, and the check derives the expected fingerprint from `krameff-syver-key.asc` at run time so a future rotation cannot leave it stale again
  - the check reads the expected fingerprint out of the checked-in public key rather than hardcoding it, asserts a signing-capable *primary* secret exists (a `--export-secret-subkeys` export cannot sign this key, whose only signing-capable key is the primary, and fails exactly as above), and signs a throwaway file to prove signing works before the cross-compile starts
  - `resource.Matching`'s `TypeKey`/`TypeName` were `mount`/`Mount`, copied from `mount.go`. A skipped `matching` test reported itself as `Mount`, `depends-on: matching:x` could not resolve, a `matching` and a `mount` sharing a key collided as a duplicate resource reference, and `util.WithDisabledResourceTypes("mount")` disabled matchings too. Now `matching`/`Matching`
  - `resource.AddResourceName` renamed to `AddrResourceName`; the value was always correct, only the identifier was missing its `r`
  - `.yamllint` ignores the templated `examples/` specs, which are Go templates and so are not valid YAML until rendered -- the same treatment the existing `integration-tests` template fixtures get. The non-templated examples stay in scope and lint clean
  - an empty list now means the same thing on every attribute. `isSet` (nil, or a list with no entries) was the guard on only six of the 41 optional attributes -- `command.stdout`/`stderr`, `file.contains`/`contents`, `http.headers`/`body` -- and the other 35 used a bare `!= nil`. So `stdout: []` was dropped while `port.ip: []`, `user.groups: []`, `service.runlevels: []` and the rest produced a vacuous passing test that inflated the count. All 35 now use `isSet` too; since `isSet` is identical to `!= nil` for every non-slice value, nothing else changes -- `enabled: false` and `uid: 0` are still expectations
  - the empty list is kept as "no expectation" rather than made to mean "is empty", because it is what `syver add`/`autoadd` emit for an attribute they found nothing to assert about; reinterpreting it would make every generated gossfile assert emptiness on re-validation. `have-len: 0` is the way to assert an attribute really is empty, and `docs/gossfile.md` now says so under Matchers
  - each resource's mandatory attribute (`file.exists`, `command.exit-status`, `http.status`, ...) is deliberately left unguarded, so a resource always produces at least one result
  - `resource/isset_test.go` pins both halves: the predicate, and that an empty list produces no result while a populated one still does
  - `integration-tests/syver/goss-service.yaml` dropped the `runlevels: []` branch, which existed only to emit an empty list and is now a no-op. This was the only empty list in the counted integration run that sat on a previously-unguarded attribute -- verified by rendering all six distro specs and diffing. `integration-tests/test.sh` splits its hardcoded count three ways accordingly: arch 106 (no `goss-service.yaml`), alpine3 127 (a real `runlevels` expectation), the other four 126
- ci permissions
  - the Trivy SARIF upload failed on every push to `main` with
    `Error: Resource not accessible by integration`, citing the Actions
    workflow-runs endpoint. The cause was **GitHub Advanced Security not
    being enabled on this repository**: code scanning is unavailable on a
    private repo without it, and the API rejection surfaces as a generic
    not-accessible error naming an unrelated-looking endpoint rather than
    saying so. Fixed by enabling Advanced Security in the repository
    settings -- a repo setting, not a code change, so nothing in the tree
    records it and it is easy to re-debug from scratch. Hence this note
  - `docker-syver.yaml` and `trivy-schedule.yaml` also gained
    `actions: read`, which `github/codeql-action` documents as required on
    private repositories for the run lookup that `security-events: write`
    does not cover. Kept because it is correct, but it was **not** what
    fixed the error above: both failing runs predated it (each reported
    `revision=000f6e84`, the merge commit, which does not contain it), so
    the error was never actually reproduced with it in place. Enabling
    Advanced Security is what resolved it
- integration-tests directory rename
  - `integration-tests/goss/` renamed to `integration-tests/syver/`
    (`git mv`, history preserved) -- the last goss-named path segment in
    the test harness; fixture filenames inside it (`goss.yaml`,
    `*.goss.yaml`, `hellogoss.txt`, etc.) are unchanged, per the standing
    "file format stays goss-named" rule
  - the in-container Docker mount path stays `/goss`
    (`-v "$PWD/syver:/goss"` in `integration-tests/test.sh`) --
    deliberately not renamed: internal test-harness plumbing, never
    documented or read outside the ephemeral test container
  - `test.sh`'s local `goss_bin` variable renamed to `syver_bin` (value
    unchanged)
  - `discovery_integration_test.go:167` built its fixture path with
    `filepath.Join("integration-tests", "goss", ...)`, so the string
    `integration-tests/goss` never appears contiguously in the source and
    no substring grep could find it. The directory move alone broke
    `TestValidateWithDiscoverFlag` and `TestValidateInlineDiscovery`; the
    comment two hundred lines below it had been updated while the
    functional line had not
  - `.yamllint`'s five ignore-list entries repointed. They name Go-template
    fixtures that are not valid YAML, so once the paths went stale
    `make lint-yaml` walked into all five and failed. Confirmed both ways
    on go-builder, where yamllint is actually installed: exit 0 with the
    fix, exit 1 and four syntax errors without it
  - verified end-to-end on the remote Docker host (go-builder): all three
    distro branches run and matched their hardcoded count assertion for
    the first time against a real Docker run -- rockylinux9 (`Count: 126,
    Failed: 0, Skipped: 5`), alpine3 (`Count: 127, Failed: 0, Skipped:
    5`), and arch (`Count: 106, Failed: 0, Skipped: 3`), all exit 0. Also
    ran `run-serve-tests.sh` (8/8 assertions passed) and both
    `ci/discovery-e2e.sh`/`ci/depends-on-e2e.sh` against the real built
    `linux-amd64` binary

---

## [0.6.0] - 2026-07-26

### Updated

- Bumped `golang.org/x/crypto` to v0.54.0 after a Trivy alert flagged the `openpgp` subpackage as unmaintained. We don't actually use openpgp anywhere (it's dragged in transitively by sprig's bcrypt template functions, and doesn't even show up in the build's import graph), so this is just good hygiene rather than a real fix. Added a `.trivyignore` entry with the reasoning, plus a small script (`ci/trivyignore-check.sh`) that re-checks every `.trivyignore` entry against a fresh scan whenever `go.mod`/`go.sum`/`.trivyignore` change, so we get nudged to revisit it instead of it quietly going stale
- Bumped `golang.org/x/text` to v0.40.0, picked up as a side effect of the `x/crypto` bump above. This one's a real fix, not just hygiene: v0.38.0 had CVE-2026-56852, an infinite loop on invalid input, and the fixed version (0.39.0) shipped in Trivy's report was already behind what we ended up with
- `docs/index.md` now links out to every doc page (installation, quickstart, CLI reference, gossfile, migrations, platforms, containers, contributing, changelog, license) instead of only rendering the README intro/about snippets; the gossfile link also calls out `discovery` and `depends-on` directly
- `docs/migrations.md` documents migrating from `goss-org/goss` to `krameff/goss`: gossfile content needs no changes, only the install source, container image, and Go module import path; also notes that `discovery` and `depends-on` don't currently exist upstream
- Gave the project its own logo: a checkmark-in-a-"G" icon with the Goss wordmark and a "by Krameff Solutions Ltd" credit line, replacing the plain Krameff badge on the README and docs homepage
- Fixed a CI failure where `govulncheck` was flagging a Go standard library vulnerability (`GO-2026-5856`, a TLS privacy leak); pinned the Go toolchain to 1.26.5, which has the fix
- Swapped out the process and port lookups: `github.com/goss-org/go-ps` and `github.com/goss-org/GOnetstat` (both unmaintained since 2023) are replaced by `github.com/shirou/gopsutil/v4`, an actively maintained library that does the same job. No behavior or YAML schema changes for the `process`/`port` resources; also added unit test coverage for both, which didn't exist before

### Added

- `system/process_test.go` and `system/port_test.go`: table-driven tests covering process/port found and not found, multiple PIDs per executable, multiple protocols on the same port number, and a regression test for the per-protocol error isolation the `port` lookup relies on
- New process resource fields, made possible by the gopsutil switch above: `status` (e.g. spot zombie processes) and `user` (e.g. flag anything unexpectedly running as root), both aggregated across every PID matching the executable
- New port resource field: `pid`, the process ID(s) that own a listening socket. Not auto-populated by `goss add`/discovery, unlike the other new fields -- PIDs get reassigned on every restart, so baking one into a generated gossfile would just be a value that's already stale by the time anyone runs it. Add it to a gossfile by hand if you want it checked
- `resource/process_test.go` and `resource/port_test.go`: table-driven tests for both resources, which had no tests at all before this
- `docs/gossfile.md` documents the three new fields (`process.status`, `process.user`, `port.pid`)

### Fixed

- `ValidateGomegaValue` (the core matcher dispatcher) had no case for a resource property backed by a `func() ([]int, error)`, so the new `port.pid` field would have silently failed every check with an "unknown method signature" error; added the missing case
- Integration tests were breaking on routine OS package updates because they pinned exact package version strings. Package checks now use a regex match, and generated-vs-expected snapshot diffs ignore version lines entirely
- `docs/schema.yaml`'s header comment pointed at `docs/manual.md`, which doesn't exist -- the resource docs live in `docs/gossfile.md` now. Updated the reference
- The `Golang ci` workflow's `pull_request` trigger had no `paths-ignore`, so a docs-only PR still ran the full lint/coverage/integration matrix. Gave it the same `paths-ignore` (`**/*.md`, `docs/**`) already used on the `push` trigger

---


v0.5.0
7th July 2026

### Updated

- updated jammy apache2 version
- Repo moved to its new home at `github.com/krameff/goss`; Go module path, install script, docs, and CI links all updated to match
- Local dev scripts (`development/build_images.sh`, `development/push_images.sh`, `integration-tests/test.sh`) now build/push/pull integration test images under `ghcr.io/krameff` instead of the old `aelsabbahy` Docker Hub namespace
- `docs/changelog.md` now points readers at this file and the releases page instead of saying no changelog exists
- Release binaries are now uncompressed (no more `tar.gz`/`zip` wrapper) and renamed to Go-native `goss-<os>-<arch>` (e.g. `goss-linux-amd64`, `goss-windows-amd64.exe`) instead of `goss_<version>_<os>_<arch>.tar.gz`; `install.sh` and `docs/installation.md` updated to match

### Added

- Release checksums (`SHA256SUMS`) are now GPG-signed 
- public key published as `krameff-goss-key.asc` at the repo root and attached to every release
- `docs/installation.md` documents how to import the signing key and verify a release's checksum signature
- goss -v now shows Krameff Solutions Ltd on the next line

---

3rd July 2026

### Added

- GoReleaser configuration for release builds ([#1052](https://github.com/goss-org/goss/pull/1052); thanks to [@kgaughan](https://github.com/kgaughan))
  - Cross-platform binary archives (`tar.gz` on Unix, `zip` on Windows) with SHA256 checksums
  - Multi-arch container images (`linux/amd64`, `linux/arm64`) published to `ghcr.io/<owner>/goss` with SBOMs
  - README documents local `goreleaser build` usage

### Updated

- Release workflow runs GoReleaser instead of `make release` and manual artifact upload; includes QEMU/Buildx for multi-platform Docker builds; images publish to `ghcr.io/${{ github.repository_owner }}/goss`
- `docker-goss.yaml` builds branch images via GoReleaser snapshot binaries instead of the removed multi-stage Dockerfile compile; tag pushes no longer duplicate release image builds
- `Dockerfile` simplified to copy the GoReleaser-built binary via `$TARGETPLATFORM`
- `install.sh` downloads compressed release archives and supports `s390x`; uses case-based architecture detection ([#1068](https://github.com/goss-org/goss/pull/1068))
- `make lint` and `make vet` now fail on violations instead of silently succeeding (`|| true` removed)
- Added `make pre-commit` (fmt, vet, unit tests) and `make pre-push` (fmt, vet, lint, `check`) targets for local testing before committing/pushing
- Added optional git hook (`.githooks/pre-commit`) that runs gofmt/vet/tests scoped to staged Go packages; enable via `git config core.hooksPath .githooks`
- `docs/testing.md` and `.github/CONTRIBUTING.md` document the new pre-commit/pre-push workflow
- CI's `integration-test-other` job (`macos-latest`, `windows-latest`) now runs `make test` before the integration tests, so Windows/macOS-only unit tests (e.g. `system/command_windows_test.go`) actually execute in CI
- README documents the `port` resource's Linux-only support and the new netstat parse-error behaviour, including how to investigate it

### Fixed

- `TestDiscoverFlagOverridesInline` and `TestValidateDiscoverWithDependsOn` no longer hardcode `/etc/hosts`, which doesn't exist on Windows; they now use a sentinel file created in `t.TempDir()`, fixing `found 0 tests` failures now that `make test` runs on Windows CI. `TestValidateWithDiscoverFlag` and `TestValidateInlineDiscovery` still assert against the `/etc/hosts`-based example fixture (also used by docs and the Linux-only discovery e2e test) and are skipped on non-Linux
- File `contents` checks now report the actual file content on failure instead of `"object: *bytes.Reader"` ([#1055](https://github.com/goss-org/goss/pull/1055); thanks to [@ckbaker10](https://github.com/ckbaker10))
- `have-patterns` matcher now honours trailing regex flags such as `/i`, `/m`, and `/s` on `/pattern/flags` style patterns ([#1057](https://github.com/goss-org/goss/pull/1057); thanks to [@ckbaker10](https://github.com/ckbaker10))
- Windows integration test service check uses `EventLog` instead of `MSDTC`; MSDTC is often stopped on GitHub Actions `windows-latest` runners despite being enabled
- `have-patterns` regex detection uses `strings.TrimPrefix` for optional negation prefix (staticcheck S1017)
- `port` resource no longer silently discards errors from the underlying netstat backend (`system.GetPorts`); a `/proc/net/{tcp,udp,tcp6,udp6}` line that fails to parse now fails the check with an explicit error instead of the port being reported as not listening

---

1st July 2026

### Updated

- Error handling uses static sentinel errors and `%w` wrapping where appropriate, enabling `errors.Is` / `errors.As` for callers ([#1066](https://github.com/goss-org/goss/pull/1066); thanks to [@kgaughan](https://github.com/kgaughan))

### Security

- `make check` and CI now run dependency scans (`govulncheck` plus Trivy on `go.mod` and docs Python requirements)
- CodeQL workflow added for Go static analysis on pull requests
- Docs build dependency `pygments` bumped to 2.20.0 (CVE-2026-4539)

### Fixed

- HTTP checks now close response bodies after validation, preventing connection leaks and OOM when running many concurrent HTTP tests ([#1058](https://github.com/goss-org/goss/pull/1058); thanks to [@dukelion](https://github.com/dukelion))

---

25th June 2026

### Updated

- Workflows updated to march branch naming

### Added

- **Discovery** — run lightweight checks before the main suite and expose results as template variables
  - ([#784](https://github.com/goss-org/goss/issues/784); thanks to [@uk-bolly](https://github.com/uk-bolly) for raising the issue
  - thanks to [@ekelali](https://github.com/ekelali) for the [`--vars` + `--format discovery` pipeline suggestion](https://github.com/goss-org/goss/issues/784#issuecomment-1251529683))
  - `--discover <file>` runs discovery tests before the main gossfile and injects `.Discovered` for templates
  - Inline `discovery:` in the main `-g` file is also supported; `--discover` wins when both are set
  - `--format discovery` still exports `{"Discovered": {...}}` for tooling and CI vars files
  - Examples: [`integration-tests/goss/examples/discovery/`](integration-tests/goss/examples/discovery/)
- **`depends-on`** — declare test prerequisites on any resource; dependents are **skipped** (not failed) when a prerequisite test fails
  - ([#1043](https://github.com/goss-org/goss/issues/1043); thanks to [@petkapou](https://github.com/petkapou) for raising the issue
  - thanks to [@sshipway](https://github.com/sshipway) for the [explicit `depends-on` design feedback](https://github.com/goss-org/goss/issues/1043#issuecomment-3765767824))
  - References use the gossfile map key, or `type:key` when the key is ambiguous across resource types
  - Independent chains still run in parallel; only declared dependencies are serialized
  - Composes with discovery: templates can gate which tests exist; `depends-on` orders and skips among tests in the main run
  - Examples: [`integration-tests/goss/examples/depends-on/`](integration-tests/goss/examples/depends-on/), discover+depends-on in [`goss-with-deps.yml`](integration-tests/goss/examples/discovery/goss-with-deps.yml)

---

24th June 2026
### Security
- CLI announce output logs resource type and ID only; no longer marshals and prints full resource JSON (fixes CodeQL clear-text logging of password and other sensitive fields)
- Health probe debug logging records HTTP status only; no longer logs response body on non-OK status (avoids clear-text logging of password and other sensitive fields from test output)
- Health probe content negotiation errors no longer log the raw `Accept` header value from untrusted requests

### Fixed
- Integration test `add.goss.yaml` expectations updated for announce output change (resource type and ID only, not full marshaled YAML)
- `bullseye` apache2 version bumped to `2.4.67-1~deb11u3` in `vars.yaml` (Debian security update)
- Integration test fixtures: removed duplicate `service: apache2` / `service: httpd` definitions between `goss-shared.yaml` and `goss-service.yaml`; eliminates duplicate-key warnings during `validate` in CI

### Added

- Multiple `--vars` files supported; vars are merged in flag order with later files overriding overlapping keys; `--vars-inline` still applies last ([#1023](https://github.com/goss-org/goss/issues/1023); thanks to [@Lirt](https://github.com/Lirt) for [PR #1024](https://github.com/goss-org/goss/pull/1024))

### PRs Incorporated

- Thanks to [@kgaughan](https://github.com/kgaughan) for authoring the `urfave/cli` v3 migration
  - [#1060](https://github.com/goss-org/goss/pull/1060) - CLI migrated from `urfave/cli` v1 to `urfave/cli/v3` v3.9.0; v3 is actively maintained and drops transitive dependencies (`go-md2man`, `blackfriday`)
- Thanks to [@kgaughan](https://github.com/kgaughan) for restoring clearer `ContainElements` matcher error messages
  - [#1067](https://github.com/goss-org/goss/pull/1067) - pre-validates array/slice/map types before delegating to gomega, restoring the pre-iterator error text for invalid inputs (e.g. strings)
- Thanks to [@kgaughan](https://github.com/kgaughan) for the dependency and tooling refresh
  - [#1064](https://github.com/goss-org/goss/pull/1064) - golangci-lint v2.12.2 config (staticcheck settings, `noinlineerr` disabled), dependency bumps (`gomega` v1.41.0, `prometheus/common` v0.68.1), Trivy action updates, and minor lint cleanups; fork already had most workflow, Dockerfile, and code changes at equal or newer versions

- updated workflows
  - actions/checkout@v6.0.3 to 7.0.0
  - softprops/action-gh-release@v3.0.0 to softprops/action-gh-release@v3.0.1
  - Added permissions
---

## [0.5.0] - 2026-06-09

### Security
- `Dockerfile` final stage bumped from `alpine:3.19` to `alpine:3.21`; resolves CVE-2026-40200, CVE-2026-6042 (`musl-utils`) and CVE-2025-46394, CVE-2024-58251 (`ssl_client`/busybox)
- `Dockerfile` build stage `GO_VERSION` updated from `1.22` to `1.26`
- `SECURITY.md` added with vulnerability reporting policy and response timeline
- `CODE_OF_CONDUCT.md` added based on Contributor Covenant 2.1

### Added
- `linux/arm64` integration tests via native `ubuntu-24.04-arm` GitHub Actions runner
- `linux/ppc64le` integration tests via QEMU binfmt_misc emulation on `ubuntu-latest`
- `linux/ppc64le` binary added to release builds
- `integration-tests/goss/linux-arm64/` and `integration-tests/goss/linux-ppc64le/` test directories covering commands, addr, dns, file, group, kernel-param, http, and process resources
- `docker/setup-qemu-action` in CI to support transparent ppc64le binary execution without a container wrapper
- `.claude/agents/test-runner.md` agent for running integration tests in parallel

### PRs Incorporated

- [#1013](https://github.com/goss-org/goss/pull/1013) -- `http` resource: `request-query-params` added to support URL query parameters with proper encoding and duplicate key support; thanks to [@riton](https://github.com/riton)
- [#1017](https://github.com/goss-org/goss/pull/1017) -- `service` resource: Windows service checks implemented via PowerShell (`Get-Service`); supports `enabled`, `running`, and `exists`; `skip: true` removed from Windows integration test; thanks to [@cthiel42](https://github.com/cthiel42)
- [#1053](https://github.com/goss-org/goss/pull/1053) -- `registry` resource added for Windows registry validation; supports `exists`, `value`, and `type` checks; uses native `golang.org/x/sys/windows/registry` API (no PowerShell); five hives supported (HKLM, HKCU, HKCR, HKU, HKCC); six data types (REG_SZ, REG_EXPAND_SZ, REG_DWORD, REG_QWORD, REG_BINARY, REG_MULTI_SZ); `::` separator for value names containing backslashes; thanks to [@Blankf](https://github.com/Blankf)

### Changed
- `CODEOWNERS` updated to `@uk-bolly`
- `dependabot.yml` -- `docker` ecosystem added for Dockerfile base image tracking; assignees and reviewers added to all entries; `open-pull-requests-limit: 0` removed from gomod entry
- `ISSUE_TEMPLATE` -- all templates assigned to `uk-bolly`; `config.yml` added to redirect security reports to GitHub private vulnerability reporting
- `pull_request_template.md` -- `make test-all` corrected to `make test`
- `run-validate-tests.sh` Linux block narrowed to `linux-amd64` only; non-amd64 Linux architectures now testable via this path
- All platform command test files normalised: `--use-alpha=1` removed from exec commands (env var `GOSS_USE_ALPHA=1` is sufficient); `help.goss.yaml` stdout check unified to `validate` across all platforms
- Per-distro Makefile targets now depend on `release/goss-linux-amd64` only instead of the full `build` target

### Fixed
- `bullseye` apache2 updated to `2.4.67-1~deb11u2` in `vars.yaml` and expected files
- `generate_goss.sh` strips `::1` from generated localhost DNS entry; docker injects `::1` but podman does not, causing golden file mismatches in CI
- Service key order corrected for `rockylinux9` and `almalinux10`: `httpd` before `webservice` (alphabetical)
- `Dockerfile_jammy` and `Dockerfile_bullseye`: tinyproxy overridden to `Type=simple` with foreground mode; fixes startup failure in Docker CI due to `Type=forking` and `PrivateDevices=yes`

---

## [0.4.0] - Initial fork from goss-org/goss

### Documentation
- `README.md` updated to show origins, credits, and Apache 2.0 license retention

### Release pipeline
- `release.yaml` release tag env var standardised as `RELEASE_TAG`
- `release.yaml` `attach-assets` job file glob corrected to match actual download paths
- `release-build.sh` fixed so `-p` flag correctly sets target platform, `os`, `arch`, and output filename
- `Makefile` release rule updated to pass `-p` and `-v` flags to `release-build.sh`

### CI
- `integration-test-linux-arm64` job added using native `ubuntu-24.04-arm` GitHub Actions runner; tests `goss-linux-arm64` binary via `run-validate-tests.sh` and `run-serve-tests.sh`
- `integration-test-linux-ppc64le` job added using QEMU binfmt_misc emulation on `ubuntu-latest`; `docker/setup-qemu-action` registers ppc64le handlers so the binary runs transparently without a container wrapper
- `run-validate-tests.sh` Linux block narrowed from all Linux to `linux-amd64` only; non-amd64 Linux architectures are now testable via this path
- `linux-arm64/` and `linux-ppc64le/` test directories added under `integration-tests/goss/`; cover commands, addr, dns, file, group, kernel-param, http, process, and gossfile resources
- `linux-arm64/commands/add.goss.yaml` and `linux-ppc64le/commands/add.goss.yaml` -- `add addr 127.0.0.1` (no port) marked `skip: true`; the format behaves differently on Linux vs Darwin
- All platform command test files (`darwin-amd64`, `darwin-arm64`, `linux-arm64`, `linux-ppc64le`, `windows`) normalised for consistency: `--use-alpha=1` removed from all `exec` commands (env var `GOSS_USE_ALPHA=1` set by `run-validate-tests.sh` is sufficient); `help.goss.yaml` stdout check changed from `alpha` to `validate` across all platforms
- `bullseye` apache2 version updated to `2.4.67-1~deb11u2` in `vars.yaml`, `goss-expected.yaml`, and `goss-aa-expected.yaml`
- `macos-13` (Intel) removed from CI matrix -- deprecated and no longer available on GitHub Actions; Apple Silicon testing continues via `macos-latest`
- Legacy CI config removed; GitHub Actions is the sole CI pipeline
- `docs.yaml` lint job re-enabled; build/deploy remains disabled
- `preview-docs.yaml` disabled
- `dependabot.yml` assignee and reviewer updated to `uk-bolly`
- `docker-integration-tests` workflow build context corrected to `integration-tests/`

### Security
- `Dockerfile` final stage bumped from `alpine:3.19` to `alpine:3.21`; resolves CVE-2026-40200 and CVE-2026-6042 (`musl-utils`) and CVE-2025-46394 and CVE-2024-58251 (`ssl_client`/busybox), all fixed in Alpine 3.21
- `Dockerfile` build stage `GO_VERSION` default updated from `1.22` to `1.26` to match `go.mod` requirement

### Build targets
- `linux/ppc64le` binary added to release builds
- `darwin/arm64` (Apple Silicon) binary added to release builds
- Removed 32-bit build and testing support

### Markdown lint fixes
- `README.md` attribution blockquote moved below heading (MD041); long lines wrapped (MD013); `[here]` link text made descriptive (MD059)
- `docs/gossfile.md` long admonition line wrapped (MD013); `[here]` link text made descriptive (MD059)
- `extras/dgoss/README.md` long line wrapped (MD013)
- `extras/kgoss/README.md` table pipe separators spaced correctly (MD060)

### Go and dependencies
- Updated to Go 1.26
- Replaced `github.com/achanda/go-sysctl` with `github.com/lorenzosaino/go-sysctl v0.3.1`
- Upgraded `github.com/BurntSushi/toml` v1.3.2 => v1.6.0
- Upgraded `golang.org/x/exp/typeparams`, `golang.org/x/lint`, `honnef.co/go/tools`
- GitHub Actions updated to later versions
- 386 build targets removed

### Linter
- `.golangci.yaml` migrated from v1 to v2 format
- CI updated to golangci-lint v2.12.2
- `go install` of golangci-lint removed from Makefile
- Error strings lowercased throughout to comply with ST1005
- Golden files updated for `TestMatchers` (`iter.Seq/iter.Seq2` support)
- `semver_constraint_test.go` assertions updated to match lowercased strings

### Integration tests
- `generate_goss.sh` strips `::1` from the generated localhost DNS entry after `goss add`; docker injects `::1` into `/etc/hosts` but podman does not, causing golden file mismatches
- `goss-expected.yaml` and `goss-expected-q.yaml` localhost DNS entries updated to remove `::1` across all distros to match the normalised generated output
- `goss-expected.yaml` and `goss-expected-q.yaml` service key order corrected for `rockylinux9` and `almalinux10`: `httpd` before `webservice` (alphabetical, matching goss output)
- `Dockerfile_jammy`: tinyproxy service overridden to `Type=simple` with foreground mode (`-d`), `ExecStartPre` creates `/run/tinyproxy`, and `PrivateDevices=no`; fixes tinyproxy failing to start in docker CI due to `Type=forking` PID file races and private device namespace restrictions
- `Dockerfile_jammy`: `/var/log/tinyproxy` pre-created with correct ownership; required by tinyproxy 1.11.0 on Ubuntu Jammy
- `Dockerfile_bullseye`: same tinyproxy service override applied as jammy; identical root cause
- `Makefile`: per-distro targets (`jammy`, `bullseye`, `rockylinux9`, etc.) now depend on `release/goss-linux-amd64` only instead of the full `build` target; avoids cross-compiling Windows and Darwin binaries for Linux integration tests
- `goss-expected.yaml` updated for `rockylinux9`, `almalinux10`, `bullseye`, `jammy`, and `alpine3` to include `::1` in `localhost` DNS addresses
- `goss-shared.yaml` User-Agent regex relaxed to match any goss version string, not just strict semver
- `goss-service.yaml` test service renamed from `foobar` to `webservice`; all distro `goss-expected.yaml` files and `generate_goss.sh` updated to match
- Redundant `bypath: goss-dummy.yaml` removed from all distro `goss.yaml` files; `goss-shared.yaml` is the single import point
- Thanks to [@kgaughan](https://github.com/kgaughan) for the integration test infrastructure overhaul
  ([PR #1061](https://github.com/goss-org/goss/pull/1061))
- External `dnstest.io` dependency replaced with a local dnsmasq zone on `127.0.0.1:8053`, making DNS tests self-contained
- Debian Bullseye and Ubuntu Jammy added with full test suites
- Ubuntu Trusty and Debian Wheezy removed (end of life); `.md5` sidecar files removed
- Alpine upgraded to 3.20; dnsmasq added
- Arch Linux dnsmasq and tinyproxy added
- RockyLinux 9 dnsmasq added
- `integration-test` CI job split into `integration-test-linux` and `integration-test-other`
- `integration-test-linux` further split into a per-distro matrix so each distro runs as an independent CI job
- AlmaLinux 10 integration test support added
- Integration test directories split by arch: `darwin/` renamed to `darwin-amd64/`; `darwin-arm64/` added
- CI matrix extended with `macos-13` (Intel) alongside `macos-latest` (Apple Silicon)
- `CentOS 7` yum redirected to `vault.centos.org` after EOL decommission
