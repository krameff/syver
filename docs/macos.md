# macOS

macOS support is **opt-in alpha**. This page explains what works on a Mac, what
does not yet, and what a check does when Syver cannot answer it. For the
per-attribute status grid across all three platforms, see
[platform support](platforms.md); to install, see
[Installation](installation.md).

## Before anything else: the alpha gate

Syver refuses to run on macOS unless you opt in:

```bash
export SYVER_USE_ALPHA=1     # or pass --use-alpha=1
syver --use-alpha=1 validate
```

Without it the binary prints `Terminating.` and how to set
`SYVER_USE_ALPHA=1`, and exits 1. `GOSS_USE_ALPHA=1` is still honoured.

## Root and non-root

Everything on this page works the same whether or not Syver runs as root, with
one difference worth knowing: as a normal user, a process that belongs to
another user is named from its executable's path rather than from its command
line. That is the same name, except for a program that was started under
another name.

A check Syver cannot answer fails with an error. It never reads as absent, so a
spec cannot pass without the thing having been checked.

On a Mac bound to a directory server (Active Directory, LDAP), `user:` and
`group:` lookups go through macOS's own directory lookup. If the server does not
answer, they wait as long as macOS does. Syver bounds only the `shell` lookup,
to 30 seconds.

## What works

**`user`.** Every attribute: `exists`, `uid`, `gid`, `home`, `shell` and
`groups`. Accounts are read the way macOS reads them, through Directory
Services, so accounts that `/etc/passwd` does not list (on a normal Mac, every
account you created) are found. `shell` is the login shell macOS reports for the
account, the same as `dscl . -read /Users/<name> UserShell`. `groups` is every
group the account is in, as `id -Gn <name>` lists them. That includes
memberships held only in Directory Services, such as your account's membership
of `admin`, and groups macOS adds to every account, such as `everyone` and
`localaccounts`. The full list also holds groups specific to one Mac, such as
`com.apple.sharepoint.group.1`, so list only the groups you care about: a list
means at least these, while `consist-of` means exactly these and fails when
macOS adds a group:

<!-- example: macos-user -->
```yaml
user:
  root:
    exists: true
    uid: 0
    home: /var/root
    groups:
      contain-elements: [wheel, admin, everyone]
  _www:
    exists: true
    shell: /usr/bin/false
```

**`group`.** `exists` and `gid`, for local and Directory Services groups. macOS
has no group named `root`; its gid 0 group is `wheel`.

**`file`.** Every attribute except `acl` and `acl-sid`, including `owner`,
`group`, `uid` and `gid`.

**`process`.** `running`, `user` and `status`. A process is matched by its name,
which on macOS is the kernel's short name extended to the full program name
when the kernel cut it short. The short name (what `ps -o ucomm` shows) holds
at most 16 characters, so `diskarbitrationd` is found as itself, and so is
`mDNSResponderHelper`, whose short name is `mDNSResponderHel`. That works as a normal user too, for another
user's processes:

<!-- example: macos-process -->
```yaml
process:
  diskarbitrationd:
    running: true
    user: [root]
```

**`mount`.** `exists`, `source`, `filesystem` and `usage`. The system volume `/`
is `apfs`.

**`interface`.** `exists`, `addrs` and `mtu`. A Mac's interfaces are `lo0` and
`en0`, `en1` and so on; there is no `eth0`.

**`package`.** Homebrew formulae and casks: see
[Homebrew (macOS)](package-versions.md#homebrew-macos).

**`command`, `addr`, `dns`, `http`, `matching` and `gossfile`** work as on
Linux.

**Commands.** `validate`, `serve`, `render`, `add` and `autoadd` all run; see
below for what `add` and `autoadd` do with the checks that are not supported
yet.

## Not supported on macOS yet

`service:` (`enabled`, `running` and `runlevels`), `port:`, `kernel-param:`, and
`mount:` `opts` and `vfs-opts`. Each fails with an error saying so, so a spec
that uses them cannot pass on a Mac without checking anything:

<!-- example: macos-not-yet -->
```yaml
service:
  com.apple.syslogd:
    running: true
port:
  tcp:22:
    listening: true
kernel-param:
  kern.ostype:
    value: Darwin
mount:
  /:
    exists: true
    opts:
      contain-element: read-only
```

Validating that file fails each of those checks (the mount's `exists` still
passes) with one of these errors:

<!-- example: macos-not-yet-errors -->
```text
service: not supported on macOS yet; Syver does not read launchd
port: not supported on macOS yet; Syver does not read the socket table
kernel-param: not supported on macOS yet; Syver does not read sysctl
mount: opts is not supported on macOS yet
```

`mount:` `vfs-opts` fails the same way, as `mount: vfs-opts is not supported on
macOS yet`. `runlevels` fails with `service runlevels is not supported on this
platform`: launchd has no runlevels.

Meanwhile, a `command:` check can ask macOS directly. Both of
these work without root:

<!-- example: macos-command-checks -->
```yaml
command:
  launchctl print system/com.apple.syslogd:
    exit-status: 0
    stdout:
      - "/state = running/"
  sysctl -n kern.ostype:
    exit-status: 0
    stdout:
      - Darwin
```

## `syver add` and `syver autoadd` on macOS

`syver add` refuses the checks that are not supported yet, with the same
messages, and writes nothing for them. For example, `syver add port tcp:22`
fails with:

<!-- example: macos-add-port -->
```text
port: not supported on macOS yet; Syver does not read the socket table
```

`syver add service` and `syver add kernel-param` fail the same way. `syver add
mount /` works, and leaves out `opts` and `vfs-opts`.

`syver autoadd` tries each name as every type it can add. Ports and services are
not supported yet, so for every name it prints one warning for each, and adds
what it finds as the other types. A process is added without its listening
ports, and `autoadd` says so. For each resource it adds, it prints an `Adding`
line; the checks themselves go into the spec file. In a directory with no spec
file yet, `syver autoadd launchd` prints (timestamps left out):

<!-- example: macos-autoadd-launchd -->
```text
[WARN] autoadd: skipping "launchd": port: not supported on macOS yet; Syver does not read the socket table
Adding Process to './syver.yaml': launchd
[WARN] autoadd: adding "launchd" without its listening ports: port: not supported on macOS yet; Syver does not read the socket table
[WARN] autoadd: skipping "launchd": service: not supported on macOS yet; Syver does not read launchd
```

and exits 0.

## What is tested

The darwin fixtures under `integration-tests/syver/darwin-arm64/` run on the
`macos-latest` CI runner (Apple silicon) for every pull request, and every push
to `main` or `devel`, that changes more than documentation. They
assert what works, and that each check in
[Not supported on macOS yet](#not-supported-on-macos-yet) fails with the
error that says so, `runlevels` included. The `darwin-amd64` set is the same
fixtures naming the Intel binary, and is run by hand on an Intel Mac.

You can run them on a Mac without Go. From a checkout of the repository, with
the release binary for an Intel Mac at `release/syver-darwin-amd64`:

```bash
bash integration-tests/run-validate-tests.sh darwin-amd64
bash integration-tests/run-serve-tests.sh darwin-amd64
```

On Apple silicon, put the binary at `release/syver-darwin-arm64` and pass
`darwin-arm64` instead.

`make test-int-darwin-all` runs both architectures' sets and builds both
binaries first, so it needs Go.
