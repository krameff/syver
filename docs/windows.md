# Windows

Windows support is **opt-in alpha**. This page explains what works, what does
not, why, and what is actually tested. For the per-attribute status grid across
all three platforms, see [platform support](platforms.md) -- this page
deliberately does not repeat it.

## Before anything else: the alpha gate

syver refuses to run on Windows unless you opt in:

```powershell
$env:SYVER_USE_ALPHA=1     # or pass --use-alpha=1
syver --use-alpha=1 validate
```

Without it the binary prints `Terminating.` and how to set `SYVER_USE_ALPHA=1`
in cmd, PowerShell and bash, and exits 1. `GOSS_USE_ALPHA=1` is still honoured.

## Privileges: run syver as an administrator

**The supported configuration on Windows is an elevated session.** Hardening
content reaches places an ordinary account cannot read -- protected registry
hives, audit policy, user-rights assignment -- so a spec that checks anything
substantial needs it, and syver does not try to hide a permission failure behind
a plausible-looking answer.

That is a statement about the supported configuration, not a claim that nothing
works without it. Measured on Windows Server 2025: every fixture in syver's own
Windows suite produces identical results run elevated and run as a standard user.
So unelevated runs are not *broken*; they are simply not what syver is tested and
supported for, and a check whose target the account cannot read errors rather
than passing.

One check is deliberately kept working without elevation. `service:` opens the
service control manager with `SC_MANAGER_CONNECT` alone, and each service with
`SERVICE_QUERY_CONFIG|SERVICE_QUERY_STATUS` -- the minimum that answers the
question -- because a read-only check demanding administrator would regress
exactly the locked-down hosts syver exists to validate.

Verified as a standard user rather than assumed, and that mattered: asking the
SCM for one right more than it needs is refused outright on a network logon.
Authenticated Users are granted `SC_MANAGER_CONNECT` and nothing else; the right
to enumerate services goes to *interactive* users. So neither CI, which runs as
an administrator, nor an interactive test could have found it.

`file:` `acl` needs `READ_CONTROL` on the file, which an ordinary account
normally holds on anything it can read. Audit entries (the SACL) need a further
privilege and are not read at all.

## Quoting: `cmd.exe` and PowerShell do not agree

**`cmd.exe` does not treat `'` as a quote character.** A single-quoted argument
is not one argument there: it is split on whitespace, so a flag receives only
the first fragment.

```bat
REM cmd.exe: WRONG. The flag receives only "{inline:"
syver --use-alpha=1 --vars-inline '{inline: bar}' -g audit.yaml validate

REM cmd.exe: RIGHT
syver --use-alpha=1 --vars-inline "{inline: bar}" -g audit.yaml validate
```

PowerShell accepts either style. This applies to any flag whose value contains
spaces, not just `--vars-inline`.

You do not have to diagnose this from behaviour. syver rejects the value while
parsing the flag and quotes what it actually received, so the split is visible
in the message:

```text
Incorrect Usage: invalid value "{inline:" for flag -vars-inline: unable to
determine format from content
Run 'syver --help' for usage.
```

It exits 2, the code for every usage error. When the flag comes after a
command, as in `validate --vars-inline ...`, the pointer names that command's
help.

If you asked for `{inline: bar}` and the error quotes `{inline:`, your shell
split the command line.

Most flags, `--vars-inline` among them, also have an environment variable,
which sidesteps shell quoting entirely and is often easier in scripts. A few,
such as `--package`, `render --debug` and `add --exclude-attr`, have none; the
[environment variable table](cli.md#environment-variables) lists them all.
Variables are validated the same way as flags, and the error names the variable
rather than the flag:

```powershell
$env:SYVER_VARS_INLINE = '{"inline": "bar"}'
syver --use-alpha=1 -g audit.yaml validate
```

The legacy `GOSS_*` names are still honoured, and an exported-but-empty
`SYVER_*` will not shadow a real `GOSS_*` value.

## What works

`file:` (existence, contents, size, `owner`, `group`, `acl`, `acl-sid`),
`command:`, `http:`, `dns:`, `addr:`, `process:` (`running` and `user`, but not
`status`), `service:`, `registry:`, `mount:` (drive letters), `port:`
(`listening`, `ip` and `pid`), `exists` on `user:`, `group:` and `interface:`,
and `groups` on `user:`.

**`file:` reports permissions through `acl` and `acl-sid`, not `mode`.** Each
element is one ACE spelled as `icacls` prints it, so a failure can be compared
against `icacls <path>` directly:

```yaml
file:
  C:\Windows\System32\drivers\etc\hosts:
    exists: true
    owner: 'NT SERVICE\TrustedInstaller'
    acl:
    - 'NT AUTHORITY\SYSTEM:(I)(F)'
    - 'BUILTIN\Administrators:(I)(F)'
    - 'BUILTIN\Users:(I)(RX)'
```

**Write `acl-sid` instead if the spec has to run on more than one Windows
locale.** `BUILTIN\Administrators` is a *localised* name -- a German host calls
the same account `VORDEFINIERT\Administratoren` -- whereas `S-1-5-32-544` is the
same everywhere. `acl-sid` reports exactly the same ACEs in the same order with
SID principals, so converting a spec is a key rename. `syver add file` writes
`acl`, the readable form; making it portable is a deliberate edit.

A bare list asserts those ACEs are present. `consist-of` asserts these and no
others, which is what a hardening control usually means. See
[gossfile](gossfile.md#acl-and-acl-sid-windows-only) for the element grammar and
the matchers.

`registry:` is Windows-only, and is the resource most worth using here.

**`service:` reads the Service Control Manager directly** and reports six further
attributes: `start-type`, `delayed-start`, `run-as`, `dependencies`,
`display-name` and `pid`. It no longer shells out to PowerShell at all, which also
fixes a service name containing a space -- that never worked through the old
command line. See [gossfile](gossfile.md#windows-only-service-attributes).

`masked:` is systemd-only. A Windows spec that sets it fails with an error rather
than passing; assert `start-type: disabled` instead, which is the nearest
equivalent.

`command:` timeouts are also **stronger** here than on Linux and macOS. A
timed-out command's whole process tree is terminated through a Job Object, which
a process cannot leave unless it was built to break away. On POSIX a process that
calls `setsid` escapes the process group and survives. A command that *succeeds*
is never touched, so a check that deliberately starts a background process and
exits zero leaves it running.

**`user:` and `group:` read a name that belongs to the other kind of account
as absent.** `Administrators` is a group, so `user: Administrators: {exists:
false}` passes, and `syver add user Administrators` writes `exists: false`;
the same goes for an account name such as `Administrator` under `group:`, a
group such as `Everyone` under `user:`, and the computer's own name under
either. Before 0.25.0 these failed with `user: should be user account type, not
4` or `lookupGroupName: should be group account type, not 1`. `SYSTEM` exists
under both, as before.

**`user:` `groups` lists the local groups an account belongs to, plus its
primary group.** Membership through a nested group counts. The primary group is
`None` for a local account and `Domain Users` for a domain account. Names have
no domain prefix, are sorted, and are in the host's language (`Administrators`,
`Users`, `Guests`).

The list is the same for every account, including the one running syver, and it
does not change with how syver was started: elevated or not, over WinRM, from a
scheduled task, as a service or at the console. Groups that describe a logon
rather than a membership, such as `Everyone`, `Authenticated Users`,
`INTERACTIVE`, `NETWORK`, `BATCH` or `NTLM Authentication`, are never reported.
Other domain groups are not reported either: the only one in the list is a
domain account's primary group, `Domain Users`. Assert any other domain group
through the local group it is nested in.

On a domain-joined host, listing a domain account's groups asks the domain
controller, and that call is not bounded by syver's timeouts: with the domain
controller unreachable, a `groups` check can block until Windows gives up.

A plain list is an exact match, which suits a spec written by `syver add user`.
To assert one membership without listing the rest, use `contain-element`:

```yaml
user:
  Guest:
    exists: true
    groups:
      contain-element: Guests
```

**Mind the trailing backslash.** The last path segment is read as a *value*
name, so a key check needs a trailing `\`:

```yaml
registry:
  HKLM\SOFTWARE\Policies\Microsoft\Windows\NetworkProvider\HardenedPaths\:
    exists: true          # the KEY exists

  HKLM\SOFTWARE\Policies\Microsoft\Windows\NetworkProvider\HardenedPaths:
    exists: true          # a VALUE named HardenedPaths exists. Different check.
```

Omitting the backslash does not error. It asks a different question and answers
it correctly, so a key check written that way reports `false` against a key that
plainly exists -- and because `exists: false` then *passes*, nothing fails to
draw your attention to it. It is no longer silent: when a value lookup misses
while a key of that name exists in the same place, syver logs a warning naming
the alternative path. The grammar itself is deliberately not guessed at, because
guessing moves the ambiguity somewhere you cannot see it.

Hive names may be written short (`HKLM`), long (`HKEY_LOCAL_MACHINE`), or with
the PowerShell provider colon (`HKLM:`), so a path pasted from `regedit`'s
address bar or from `Get-ItemProperty` works unedited. A per-entry
`view: 32|64|native` selects the WOW64 registry view.
See [gossfile](gossfile.md#registry) for the full path
grammar, including `::` for value names that themselves contain a backslash. It
distinguishes three outcomes rather than two: a key that is absent, a key that
exists, and a key that exists but could not be read. That last case used to be
reported as "does not exist", which is backwards for the hardening specs
registry checks are usually written for.

**The `glob` template function matches case-sensitively** even though NTFS is
not, and treats `\` as a separator rather than an escape. See
[gossfile](gossfile.md#glob) for how to write a Windows pattern inside a
template string.

### `port:` on Windows

Syver reads the same tables as `netstat -ano`, for an administrator and for a
standard user, and gives the answer Linux gives for the same sockets. `tcp:N`
and `udp:N` agree with netstat's IPv4 rows, and `tcp6:N` and `udp6:N` agree with
its IPv6 rows, except where Windows cannot say (below).

A check that passes on a default Windows install, where the RPC endpoint mapper
listens on 135 in both families:

<!-- example: port-win-rpc -->
```yaml
port:
  tcp:135:
    listening: true
    ip:
    - 0.0.0.0
  tcp6:135:
    listening: true
    ip:
    - '::'
```

A program listening on all addresses in both families (Go's default listener,
.NET `DualMode`, or two sockets, as RPC uses on 135) counts for `tcp:N` with
`ip` `0.0.0.0` and for `tcp6:N` with `ip` `::`, as on Linux. This is what `syver
add port tcp:8080 tcp6:8080` writes for such a program:

<!-- example: port-win-dualstack -->
```yaml
port:
  tcp:8080:
    listening: true
    ip:
    - 0.0.0.0
  tcp6:8080:
    listening: true
    ip:
    - '::'
```

A socket on `[::]` that accepts IPv6 only counts for `tcp6:N` only. For a
program on `[::]:8081` that accepts IPv6 only, `syver add port tcp:8081
tcp6:8081` writes:

<!-- example: port-win-v6only -->
```yaml
port:
  tcp:8081:
    listening: false
  tcp6:8081:
    listening: true
    ip:
    - '::'
```

`pid` is the process that owns the socket, for every account. A port opened
through HTTP.sys (WinRM on 5985 and 5986, IIS sites, and other `http.sys`
services) or by the kernel (SMB on 445) belongs to the System process, pid `4`,
as netstat shows. So `pid` on such a port lists `4` (`pid: [4]`; `pid` is a
list), and `syver autoadd` of the
service's process (for example `svchost.exe` or `w3wp.exe`) does not add those
ports.

**`unable to confirm`.** Linux also lists a socket on an IPv4-mapped address
(`[::ffff:127.0.0.1]`) under `tcp6:N`. Windows lists such a socket only in its
IPv4 table, exactly like a plain IPv4 socket, so it cannot say which one a row
is. When the `tcp6:N` (or `udp6:N`) answer depends on that, the check fails with
`unable to confirm` and names the IPv4 row, instead of guessing. In practice:

* `listening` on `tcp6:N`, whether the check expects `true` or `false`, fails
  this way when a program listens on N over IPv4 only.
* `ip` or `pid` on `tcp6:N` fails this way when port N has an IPv4 listener
  that cannot be paired with a `[::]` listener. A `0.0.0.0` listener and a
  `[::]` listener of the same program pair up, so they never cause it: that
  covers a dual-stack socket and a program with one socket per family, such as
  RPC on 135, whose `tcp6:135` check passes.
* `syver add port tcp6:N` refuses when `listening` cannot be confirmed, and then
  writes nothing for any port named in the same command. When only `ip` cannot
  be confirmed, `syver add` and `syver autoadd` write `listening: true` without
  `ip` and print a warning saying why.

Check `tcp:N` for such a port. For a program listening on `127.0.0.1:8080` and
nothing else, the check below fails, and `syver validate` reports the text in
the comment:

<!-- example: port-win-unconfirmed -->
```yaml
port:
  tcp6:8080:
    listening: false
# syver validate fails the check with:
#   port tcp6:8080: unable to confirm: Windows lists 127.0.0.1:8080 in its
#   IPv4 table only, and does not say whether that socket is IPv4 or IPv6 on
#   an IPv4-mapped address (::ffff:127.0.0.1), which Linux also lists under
#   tcp6:8080
```

**Checking a result.** `netstat -ano` is the cross-check. It works for a
standard user and lists one row per table. Match the local-address column only,
so connections whose remote port is 8080 are left out, and never match the state
column, whose words are translated on non-English Windows:

<!-- example: port-win-netstat -->
```powershell
netstat -ano | Select-String '^\s*(TCP|UDP)\s+\S+:8080\s'
```

A program that accepts both families shows a `0.0.0.0:8080` and a `[::]:8080`
row, matching `tcp:8080` and `tcp6:8080`. `Get-NetTCPConnection` and
`Get-NetUDPEndpoint` show a socket that accepts both families as a single `::`
row, and over a remote session such as WinRM they need an administrator (as a
standard user they fail with `Cannot connect to CIM server. Access denied`), so
use netstat to compare.

`listening` means the socket is in that table. Whether Windows Firewall admits a
client is a separate question; `addr:` checks reachability.

If Windows does not return a socket table, every `port:` check fails with an
error naming the table, and `syver add port` refuses. A `listening: false` check
never passes on a table syver could not read.

## What does not, and why

Some of these are permanent. Knowing which is which saves you filing a bug or
attempting a fix that cannot work.

### Cannot work, ever

**`user:` `uid` / `gid`, and `group:` `gid`.** Windows identifies accounts by
SID (`S-1-5-21-...`). syver parses these attributes as integers, so there is no
value an implementation could return. This is a category mismatch, not missing
work.

**`file:` `uid` / `gid`.** The same category mismatch: a file's owner is a SID,
and these attributes are integers. Use `owner:`, or `acl:` for permissions.

**`file:` `mode`.** This one is a *decision*, not a limitation. A POSIX mode has
no faithful Windows equivalent, and deriving one from the ACL could only be
lossy -- a plausible `0644` computed from a DACL is the kind of confident wrong
answer that makes a cross-platform gossfile pass on Windows for the wrong
reason. `acl:` answers the question `mode:` is asking. It reports the
unsupported error permanently rather than guessing.

**`kernel-param:`.** There is no Windows equivalent of `/proc/sys`. `value`
fails with `kernel-param is not supported on this platform (no /proc/sys); on
Windows use registry: instead`.

**`user:` `shell`.** Not supported on Windows, and it will not be: a Windows
account has no login shell, so there is nothing to report. The assertion fails
with the error `unsupported operating system`, and `syver add user` does not
write `shell`.

### Broken, with a known cause

**`process:` `status`.** Every assertion errors, because gopsutil has no
Windows implementation for this field and every matching process therefore
fails to read. It used to return an empty list with no error instead, so an
assertion could pass having learned nothing; it now fails loudly rather than
silently. `process:` `user` shares the same all-or-nothing rule but is
unaffected in practice: it works on Windows.

### Not implemented yet

**`package:`.** Windows has no package-manager backend, so every assertion
errors with `could not detect Package type on this system, please use --package
flag to explicitly set it`. It does not silently answer "not installed", which
it did before 0.11.0. A `package:` check with a `version-constraint` fails
the same way: its `installed:` reports the error and its `versions:` is
skipped. `syver add package` fails with the same error, and `syver autoadd`
skips packages and tries the name as the other types. `--package brew` is a
usage error, `brew is supported on macOS only`. A backend over the
Add/Remove Programs registry hives is planned.

**`pkg-baseline:`.** Package inventory is Linux only. Every result fails with
`package inventory is supported on Linux only (rpm, dpkg, apk, pacman)`, and
`syver add pkg-baseline` fails with the same error, even with `--package`.

**`mount:`.** Works for drive letters. `exists`, `filesystem` and `usage` are
supported; `opts`, `vfs-opts` and `source` have no Windows meaning and error
rather than answering with an empty value.

* Write the mountpoint as a drive letter: `c:`, `C:`, `C:\` and `C:/` all mean
  the same drive. A volume mounted at a folder path is not covered, and asking
  for one errors with "covers drive letters such as C: only" rather than
  reporting it missing. (Folder mount points are enumerated by
  `FindFirstVolumeMountPoint`, which syver does not use.)
* `filesystem` is reported as Windows names it: `NTFS`, `FAT32`, `exFAT`, not
  lower-cased.
* `usage` is the percentage of the volume in use, counting all free space
  rather than the calling user's quota, so it means the same as on Linux.
* Mapped network drives belong to a logon session. syver reports the drives the
  session running it can see, so an audit run as a service or over WinRM does
  not see a user's mapped drives.
* A drive letter that is not in use reads as `exists: false`, so a check that
  `Z:` is not mapped passes, and the other attributes are skipped.
* A drive that is present but cannot be read, such as a card reader with no
  card, errors on every assertion, `exists` included, in the same way an
  unreadable mount does on Linux.

### `autoadd` on Windows

`syver autoadd` tries each name as every type it can add. On Windows it works
for a service name, for a group or account name, which is added as the one
kind of account it is, and for the name of a running process (`svchost.exe`),
which is added with its listening ports. A `tcp6:` or `udp6:` port is written
without `ip`, with a warning, when Windows cannot confirm it (see [`port:` on
Windows](#port-on-windows)); if a socket table cannot be read, the process is
added without its ports, with a warning. A name that
matches nothing ends with `autoadd found no resource matching "<name>"`.
Before 0.25.0, a running process's name stopped `autoadd` because it could not
read the socket table (`not implemented yet`), and most other names that were
not a service stopped it with `service not found` (a local account name and a
file path stopped earlier, with errors of their own); either way nothing was
written.

A file path, such as `C:/Windows/win.ini`, still stops `autoadd` with `The
filename, directory name, or volume label syntax is incorrect.` It may print
an `Adding File` line first; nothing is written. Use `syver add file` for a
file.

## What is actually tested

Re-derive rather than trust these numbers. Two commands give them, and neither
needs a Windows host: count the entries carrying `skip: true` under
`integration-tests/syver/windows/`, and read the `# expect-count:` directive at
the top of each fixture, which records how many assertions that fixture produces.
That directive is checked on every run, so it cannot drift from the fixture
silently.

A passing Windows run covers less than it looks like, and the honest position is
that one fixture asserts nothing at all (`package`).

| Fixture | Live entries | Assertions | Notes |
| --- | --- | --- | --- |
| `gossfile` | 13 of 13 | 68 | aggregate of the others, so its count is the sum of theirs |
| `command` | 6 of 6 | 18 | |
| `registry` | 12 of 15 | 20 | 3 skipped: one GPO-delivered, two Defender view-difference |
| `file` | 3 of 3 | 11 | includes an absent-file case, and owner plus `acl`/`acl-sid` on a system path |
| `http` | 1 of 1 | 3 | |
| `group` | 4 of 4 | 4 | includes an absent-account case, and an account name (`Guest`) read as absent |
| `addr` | 2 of 2 | 2 | |
| `dns` | 1 of 1 | 2 | |
| `interface` | 2 of 2 | 2 | includes an absent-adapter case |
| `process` | 2 of 2 | 2 | |
| `mount` | 2 of 2 | 4 | drive letter `c:`, and an absent-letter case |
| `service` | 2 of 2 | 9 | the six SCM attributes, and a real MULTI_SZ dependency list |
| `user` | 3 of 3 | 4 | includes an absent-account case, a group name (`Administrators`) read as absent, and `groups` on `Guest` |
| `add` | 4 of 4 | 9 | `add addr`, `add port tcp:135` writing what it read, and `add user` / `add group` with a name of the other kind writing `exists: false` |
| `help`, `validate` | 1 of 1 each | 2 each | CLI command fixtures |
| `autoadd` | 4 of 4 | 9 | a process (`svchost.exe`) with its ports, a group (`Administrators`), a user (`Guest`) and a name that matches nothing |
| `package` | **0 of 1** | 2 | asserts nothing |
| `pkg-baseline` | 1 of 1 | 2 | asserts the unsupported error: both results must fail, never skip or pass |
| `port` | 3 of 3 | 5 | both families on 135, and a closed port |
| `kernel-param` | **not run at all** | | excluded by filename; nothing to assert |

**"Assertions" is not the same as "assertions that ran."** A resource whose
existence check fails has its remaining attributes reported as *skipped* rather
than failed, so one missing file turns five further assertions into skips. That
cascade is why the same fixtures skip substantially more assertions when driven
from a Linux host than on a real Windows Server host: on Windows the files and
registry keys are actually there, so the dependent attributes run instead of
cascading. `integration-tests/run-validate-tests.sh` prints both totals on every
run and its header comment records the last measured pair with the date and
commit; do not restate them here, because the Windows figure can only be
re-measured on Windows and this page is edited far more often than that happens.
It also means a resource quietly disappearing shows up as a rise in skips, not
as a failure.

The `user:` and `group:` fixtures each assert that a deliberately absent account
reports `exists: false` without erroring. Those two cases exist because that
exact behaviour regressed once. Each also asserts `exists: false` for a name of
the other kind of account, which failed with an error before 0.25.0.

## Host identity on Windows

`json`, `structured` and `junit` output carry a `host` block naming the host
the results came from; [Host identity](host-identity.md) explains it. On
Windows:

* **The id comes from `MachineGuid`**, under
  `HKLM\SOFTWARE\Microsoft\Cryptography`, written as a keyed hash so the
  GUID itself never appears in the output (`id-source: machine-guid`). When
  there is none, the SMBIOS system UUID is used (`dmi-uuid`), then the host
  name.
* **Standard users get the same answer as administrators.** `MachineGuid`, the
  SMBIOS table and the network adapter details Syver reads are all readable
  without elevation, so the id and the fingerprint are the same either way.
  Measured on Windows Server 2025 for an administrator and a standard user.
* **The host name is the DNS host name**, which can differ from
  `%COMPUTERNAME%`, the NetBIOS name. It is the value of `hostname` in the
  output and of the `{{ hostname }}` template function.
* **Network adapters** count when Windows reports them as hardware interfaces:
  wired adapters always, Wi-Fi adapters only with the address their maker
  assigned, so a randomised Wi-Fi address does not change the fingerprint.
* **Imaged machines.** Machines deployed from one image report the same id if
  they share the image's `MachineGuid`. Set an id of your own on each machine,
  for example `$env:SYVER_HOST_ID = "web-01"` in PowerShell or
  `--host-id web-01`, or give each machine its own `MachineGuid` when you
  deploy it. The fingerprints still differ when the machines' network adapters
  or host names do.
* **Windows containers.** Syver looks for the `ContainerType` value Windows
  sets inside a container, under `HKLM\SYSTEM\CurrentControlSet\Control`,
  and reports `container: true` when it is there. The SMBIOS system UUID is
  then not read. Containers made from one image may
  share a `MachineGuid`, so set `SYVER_HOST_ID` for each.

## If you run `syver serve` on Windows

The `registry:` and `user:`/`group:` improvements above mean a failing check now
reports *why* it failed, not just that it did. On an unreachable-domain-controller
or access-denied case that error text reaches the HTTP response, and
[`serve`](cli.md#serve) is unauthenticated. That is the correct trade: a check
that could not run must not be reported as one that passed. But it is worth
knowing before pointing `serve` at a spec that names sensitive registry paths on
a host whose port is broadly reachable.

### The suite reaches the public internet

Two fixtures depend on an external service rather than on the host under test:
`addr` opens a TCP connection to `google.com:443`, and `http` fetches
`https://google.com`. They exercise real code paths, but a failure in either may
mean the network was slow rather than that syver is wrong.

If a Windows run fails on one of those and passes on an immediate re-run, that is
what you are looking at. `addr`'s budget was raised from one second to five on
2026-09-04 after exactly that happened. Treat a repeatable failure as real and a
one-off as suspect, and check the rest of the run before assuming a regression.

## FIPS 140-3 mode

What each mode does, and what `--version` reports, is the same as on Linux:
see [FIPS 140-3](fips.md). On Windows:

* `syver-windows-amd64-fips.exe` (from 0.24.0) is built with the validated Go
  Cryptographic Module and starts in FIPS 140-3 mode. It is alpha quality like
  every Windows binary: `validate` and the other commands need
  `SYVER_USE_ALPHA=1` (see [platforms](platforms.md)); `--version` runs
  without it.
* Set `GODEBUG` the PowerShell way. It stays set for the rest of the session,
  so remove it afterwards. With the ordinary binary as `syver`:

    <!-- example: fips-win-mode -->
    ```powershell
    $env:GODEBUG = "fips140=on"
    syver --version        # third line: fips140: mode=on module=none
    Remove-Item Env:GODEBUG
    ```

* Check a downloaded binary against the release's checksum file, in the
  directory you downloaded both to. Check the checksum file's signature first,
  as [Verifying release signatures](installation.md#verifying-release-signatures)
  shows.

    <!-- example: fips-win-verify -->
    ```powershell
    $v = "0.24.0"   # the release you downloaded
    $line = Select-String -Path ".\syver_${v}_SHA256SUMS" -Pattern ' syver-windows-amd64-fips\.exe$'
    (Get-FileHash .\syver-windows-amd64-fips.exe -Algorithm SHA256).Hash.ToLower() -eq $line.Line.Split(' ')[0]
    # True: the binary is the one the release lists
    ```

    Anything other than `True`, an error included, means the file is not the
    one the release lists: keep the release's file name, or download it
    again.

* The mode is syver's own: the Windows FIPS policy does not switch syver into
  FIPS mode. To check the policy as part of a spec:

    <!-- example: fips-win-registry -->
    ```yaml
    registry:
      HKLM\SYSTEM\CurrentControlSet\Control\Lsa\FipsAlgorithmPolicy\Enabled:
        exists: true
        value: "1"
    ```

    It passes when the policy is on: `Enabled` is the `REG_DWORD` 1.

## Behaviour changes since 0.11.0

Windows specs that passed before may now fail. That is the point: they were not
being checked.

* `package: <name>: {installed: false}` now errors. Previously it passed for
  every name, because Windows fell through to the RPM backend and a missing
  `rpm` was read as "not installed".
* `registry: <key>: {exists: false}` now errors for a key that exists but cannot
  be read. A genuinely absent key still reports `exists: false`.
* `service: <name>: {enabled: false}` / `{running: false}` now error for a
  service that does not exist. Detection does not depend on English-language
  Windows output.
* `syver add service <name>` fails for a service that does not exist, rather
  than writing a plausible `enabled: false` block.
* `service: <name>: {enabled: true}` now **passes** for a service whose start type
  is `boot` or `system`, where it used to report `enabled: false`. Every kernel
  driver and much of the early boot chain is in that category, so a spec that
  asserted `enabled: false` against one was passing on a wrong answer. The old
  implementation substring-matched the word "Automatic" and those two start types
  do not contain it.
* `syver add service <name>` now also writes `start-type`, `delayed-start`,
  `run-as`, `display-name` and, where the service has any, `dependencies`. It does
  not write `pid`: a pid changes at every restart.
* `syver add file <path>` now writes a real `owner`, `group` and `acl`, read from
  the file's security descriptor. It previously omitted all three rather than
  writing a fabricated `"-1"`, and before that it wrote the fabrication. `mode`,
  `uid` and `gid` are still omitted, permanently -- see "Cannot work, ever". It
  still exits 0 on a platform that cannot report ACLs at all.
* `user:`, `group:` and `interface:` now distinguish "the lookup ran and found
  nothing" from "the lookup could not run". The first is unchanged; the second
  now errors. On a domain-joined host, an unreachable domain controller is the
  case that changes.
* `user: <name>: {groups: ...}` now works for the account running syver.
  Before 0.16.0 it failed for that account with `lookupGroupId: should be group
  account type, not 10`, and `syver add user` left `groups` out. Other accounts
  report the same list as before.
* `port:` works: `listening`, `ip` and `pid`, for every account. Earlier
  releases failed every check with `not implemented yet`, `syver add port`
  wrote `listening: false` for every port, and `syver autoadd <process>`
  stopped and wrote nothing (0.25.0).
* `syver autoadd` with a name that is neither a service nor a running process
  no longer stops with `service not found` (0.25.0). Only a file path still
  stops it; see [`autoadd` on Windows](#autoadd-on-windows).
* `user:` and `group:` read a name that exists as the other kind of account,
  such as `user: Administrators`, as absent, and `syver add` and `syver
  autoadd` accept it, instead of failing with `should be user account type` or
  `should be group account type` (0.25.0).
* `kernel-param:` `value` fails with `kernel-param is not supported on this
  platform` instead of an error naming a `\proc\sys` path (0.25.0).

Re-run your Windows specs after upgrading. A spec that passed before may have
been checking less than it claimed.
