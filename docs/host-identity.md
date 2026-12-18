# Host identity

`syver validate` writes, in its `json`, `structured` and `junit` output, which
host the results came from and which run produced them. A `host` block carries
an id, the host name, the operating system and architecture, whether Syver ran
in a container, a fingerprint for telling cloned machines apart, and any labels
you set. A `run` block carries the Syver version, the spec and when the checks
ran. So results collected from many hosts into one place can be told apart and
searched without relying on file names.

This page explains when the blocks are written, what each field means, how the
id and fingerprint are worked out on each operating system, and how to set or
leave them out. [What leaves the host](#what-leaves-the-host) lists every value
the blocks write and in what form.

!!! warning "Not authentication"
    This is identity the host reports about itself. Root, or whoever sets the
    environment Syver runs in, can change every value. Do not use it as proof of
    anything; it is not authentication.

Examples use `syver` for a Syver binary on your `PATH`, run in a directory that
holds the spec as `syver.yaml`. In example output, `...` stands for output left
out. Every value that would identify a real machine is shown with an invented
one: `0123456789abcdef...` is never a real id or fingerprint.

## When the blocks are written

| Command | Formats | Written by default | Change it with |
| --- | --- | --- | --- |
| `validate` | `json`, `structured`, `junit` | `host` and `run` | `-o exclude_host` leaves `host` out; `run` stays |
| `serve` | `json`, `structured`, `junit` responses | neither | `-o include_host` writes both; with `-o exclude_host` as well, only `run` |
| `validate` and `serve` | every other format: `rspecish`, `documentation`, `tap`, `nagios`, `prometheus`, `silent`, and `validate`'s `discovery` | neither | nothing |

* Syver only looks at the host when the `host` block can be written. Under
  `validate`, that is with `json`, `structured` or `junit` and without
  `-o exclude_host`. Under `serve`, it is when the server is started with
  `-o include_host` and without `-o exclude_host`, whatever the default format,
  because a request can ask for any format.
* `serve`'s `/metrics` endpoint is unchanged.
* `-o include_host` under `validate` changes nothing, because `validate` already
  writes the block, and logs once:
  `[WARN] format option "include_host" only applies to serve; validate writes the host block by default`.
* `-o exclude_host` with a format that has no host block logs the usual warning
  for an option the format ignores, for example
  `[WARN] format option "exclude_host" has no effect on the rspecish format`.

The `host` and `run` keys are added next to the existing ones; no existing key
changes. A program that reads the `results` and `summary` keys keeps working. A
program that compares the whole document byte for byte, or rejects unknown
keys, sees the new ones. `-o exclude_host` leaves `host` out; the `run` block
is always written by these three formats under `validate`.

## What leaves the host

Everything the `host` and `run` blocks write goes wherever the output goes: a
file, a log collector, a CI system, or a `serve` client.

| Value | How it is written |
| --- | --- |
| `hostname` | In clear, as the operating system reports it |
| `labels` | In clear, as you set them |
| `os`, `arch`, `container` | In clear |
| `run.spec` | In clear: the absolute path of the spec, which often includes a user name |
| `run.syver-version` | In clear |
| `id` | Your `--host-id` or `SYVER_HOST_ID` value as you wrote it; otherwise a keyed hash of the machine identifier; otherwise, when the machine has no identifier Syver can read (`id-source: hostname`), the host name in clear |
| `fingerprint` | A SHA-256 hash |

Never written as they are: MAC addresses, the firmware's system UUID (SMBIOS
or DMI), the Linux machine-id, the Windows `MachineGuid` and the Mac's
platform UUID. They only go into the `id` and `fingerprint` hashes.

* `-o exclude_host` leaves out only the `host` block. Under `validate`, `json`,
  `structured` and `junit` always write the `run` block, with the spec path and
  the Syver version; no option leaves it out.
* `--host-id` replaces the id only. `hostname` and `fingerprint` are still
  written.
* `serve` writes neither block unless it is started with `-o include_host`.

## Full examples

The spec:

<!-- example: spec-one-check -->
```yaml
matching:
  one-check:
    content: a
    matches: a
```

`syver validate -f json -o pretty --host-id web-01 --label env=prod`, run in
`/etc/syver` on a host named `web-01.example.com`, prints:

<!-- example: json-full -->
```json
{
    "host": {
        "id": "web-01",
        "id-source": "override",
        "fingerprint": "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
        "fingerprint-signals": [
            "machine-id",
            "mac",
            "hostname"
        ],
        "hostname": "web-01.example.com",
        "os": "linux",
        "arch": "amd64",
        "container": false,
        "labels": {
            "env": "prod"
        }
    },
    "results": [
        {
            "duration": 4321,
            "end-time": "2026-12-14T10:00:00.12346111Z",
            "err": null,
            "matcher-result": {
                "actual": "a",
                "expected": "a",
                "extra-elements": null,
                "found-elements": null,
                "message": "matches expectation",
                "missing-elements": null,
                "transform-chain": null,
                "untransformed-value": null
            },
            "meta": null,
            "property": "matches",
            "resource-id": "one-check",
            "resource-type": "Matching",
            "result": 0,
            "skipped": false,
            "start-time": "2026-12-14T10:00:00.123456789Z",
            "successful": true,
            "summary-line": "Matching: one-check: matches: matches expectation: \"a\"",
            "summary-line-compact": "Matching: one-check: matches: matches expectation: \"a\"",
            "title": ""
        }
    ],
    "run": {
        "syver-version": "0.24.0",
        "spec": "/etc/syver/syver.yaml",
        "start-time": "2026-12-14T10:00:00.123456789Z",
        "end-time": "2026-12-14T10:00:00.12346111Z"
    },
    "summary": {
        "failed-count": 0,
        "skipped-count": 0,
        "summary-line": "Count: 1, Failed: 0, Skipped: 0, Duration: 0.000s",
        "test-count": 1,
        "total-duration": 4321
    }
}
```

`syver validate -f structured -o pretty --host-id web-01 --label env=prod`
prints:

<!-- example: structured-full -->
```json
{
  "results": [
    {
      "successful": true,
      "skipped": false,
      "resource-id": "one-check",
      "resource-type": "Matching",
      "property": "matches",
      "title": "",
      "meta": null,
      "result": 0,
      "err": null,
      "matcher-result": {
        "actual": "a",
        "message": "matches expectation",
        "expected": "a",
        "missing-elements": null,
        "found-elements": null,
        "extra-elements": null,
        "transform-chain": null,
        "untransformed-value": null
      },
      "start-time": "2026-12-14T10:00:00.123456789Z",
      "end-time": "2026-12-14T10:00:00.12346111Z",
      "duration": 4321,
      "summary-line": "Matching: one-check: matches: matches expectation: \"a\"",
      "summary-line-compact": "Matching: one-check: matches: matches expectation: \"a\""
    }
  ],
  "summary": {
    "test-count": 1,
    "failed-count": 0,
    "total-duration": 4321
  },
  "summary-line": "Count: 1, Failed: 0, Duration: 0.000s",
  "host": {
    "id": "web-01",
    "id-source": "override",
    "fingerprint": "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
    "fingerprint-signals": [
      "machine-id",
      "mac",
      "hostname"
    ],
    "hostname": "web-01.example.com",
    "os": "linux",
    "arch": "amd64",
    "container": false,
    "labels": {
      "env": "prod"
    }
  },
  "run": {
    "syver-version": "0.24.0",
    "spec": "/etc/syver/syver.yaml",
    "start-time": "2026-12-14T10:00:00.123456789Z",
    "end-time": "2026-12-14T10:00:00.12346111Z"
  }
}
```

`syver validate -f junit --host-id web-01 --label env=prod` prints:

<!-- example: junit-full -->
```xml
<?xml version="1.0" encoding="UTF-8"?>
<testsuite name="goss" errors="0" tests="1" failures="0" skipped="0" time="0.000" timestamp="2026-12-14T10:00:00Z" hostname="web-01.example.com">
<properties>
<property name="syver.host.id" value="web-01"/>
<property name="syver.host.id-source" value="override"/>
<property name="syver.host.fingerprint" value="0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"/>
<property name="syver.host.fingerprint-signals" value="machine-id,mac,hostname"/>
<property name="syver.host.hostname" value="web-01.example.com"/>
<property name="syver.host.os" value="linux"/>
<property name="syver.host.arch" value="amd64"/>
<property name="syver.host.container" value="false"/>
<property name="syver.host.label.env" value="prod"/>
<property name="syver.run.syver-version" value="0.24.0"/>
<property name="syver.run.spec" value="/etc/syver/syver.yaml"/>
<property name="syver.run.start-time" value="2026-12-14T10:00:00.123456789Z"/>
<property name="syver.run.end-time" value="2026-12-14T10:00:00.12346111Z"/>
</properties>
<testcase name="Matching one-check matches" time="0.000">
<system-out>Matching: one-check: matches: matches expectation: &#34;a&#34;</system-out>
</testcase>
</testsuite>
```

On a real host these values differ: the `fingerprint`, the `hostname`, `os`,
`arch` and `container`, the `syver-version`, the `spec` path, every time and
duration, and the junit `timestamp`, which is when the output was written.
Without `--host-id` the `id` is worked out from the machine, as described in
[How the id is chosen](#how-the-id-is-chosen), and `id-source` says how.

## The host block

| Key | Meaning |
| --- | --- |
| `id` | An id for the host: the value of `--host-id` or `SYVER_HOST_ID` if you set one, else one worked out from the machine. See [How the id is chosen](#how-the-id-is-chosen). Empty only when `id-source` is `none` |
| `id-source` | Where `id` came from: `override`, `machine-id`, `machine-guid`, `platform-uuid`, `dmi-uuid`, `hostname` or `none` |
| `fingerprint` | 64 lowercase hexadecimal characters: a SHA-256 hash of the machine's own identifiers. See [The fingerprint](#the-fingerprint) |
| `fingerprint-signals` | Which of `machine-id`, `mac` and `hostname` went into the fingerprint, always in that order |
| `hostname` | The host name as the operating system reports it, case kept, if it is a valid host name; otherwise empty. On Windows this is the DNS host name |
| `os` | The operating system: `linux`, `windows`, `darwin` and so on |
| `arch` | The architecture: `amd64`, `arm64` and so on |
| `container` | `true` when Syver detects that it runs in a container. Always present |
| `labels` | The labels set with `--label` or `SYVER_LABELS`, sorted by key; `{}` when there are none |

A valid host name is 1 to 253 characters of `A-Z a-z 0-9 . _ -`, in
dot-separated parts of 1 to 63 characters, none starting or ending with `-`.
A host name that breaks that rule is never used: `hostname` is empty, the id
does not fall back to it, it does not enter the fingerprint, and Syver logs
once:

```text
[WARN] the system host name "bad_host-" is not a valid host name; not used
```

## The run block

| Key | Meaning |
| --- | --- |
| `syver-version` | The version `syver --version` prints on its first line, for example `0.24.0` |
| `spec` | The absolute path of the spec Syver read, with symbolic links left as they are; `-` when the spec came from standard input |
| `start-time` | When the first check in this output started, in RFC 3339 form with up to nine digits of fractional seconds (trailing zeros are dropped) |
| `end-time` | When the last check in this output ended |

With `--retry-timeout`, the times are those of the attempt that was written.
Both times are left out when no result carries a time, as when `serve`
reports that it could not run the checks. With `serve`'s cache, they say when
the cached checks ran, not when the response was sent.

## The blocks in junit output

In junit output the same values are suite properties, before the first test
case: `syver.host.id`, `syver.host.id-source`, `syver.host.fingerprint`,
`syver.host.fingerprint-signals` (the signals joined with commas),
`syver.host.hostname`, `syver.host.os`, `syver.host.arch`,
`syver.host.container`, one `syver.host.label.<key>` per label in key order,
then `syver.run.syver-version`, `syver.run.spec`, `syver.run.start-time` and
`syver.run.end-time`. The `testsuite` element also gets the standard
`hostname` attribute when the host name is valid. With `-o exclude_host`, only
the `syver.run.*` properties are written and there is no `hostname`
attribute.

## How the id is chosen

Syver tries these sources in order and uses the first one that is present and
valid:

| Order | Linux | Windows | macOS | Other operating systems |
| --- | --- | --- | --- | --- |
| 1 | `--host-id` or `SYVER_HOST_ID`: `override` | same | same | same |
| 2 | `/etc/machine-id`, then `/var/lib/dbus/machine-id`: `machine-id` | the `MachineGuid` value under `HKLM\SOFTWARE\Microsoft\Cryptography`: `machine-guid` | the platform UUID (`IOPlatformUUID`): `platform-uuid` | none |
| 3 | the firmware's system UUID, `/sys/class/dmi/id/product_uuid`, readable by root only, never inside a container: `dmi-uuid` | the firmware's system UUID from the SMBIOS table, readable by any user, never inside a container: `dmi-uuid` | none | none |
| 4 | the host name, if valid: `hostname` | same | same | same |
| 5 | nothing found: `none`, and `id` is empty | same | same | same |

A source is skipped when it is missing, unreadable, or holds a placeholder
rather than a real identifier:

* a machine-id must be 32 hexadecimal digits and not all zeros. An empty file,
  which is how an image asks for a machine-id to be generated at first boot,
  and systemd's `uninitialized` marker are skipped;
* a GUID or UUID must be in the usual `8-4-4-4-12` form and not all zeros, not
  all `f`, and not `03000200-0400-0500-0006-000700080009`, a value some
  firmware ships unchanged on every machine.

A source that is missing, empty or a placeholder is skipped quietly: that is
the normal state of most containers, and of a host without systemd. A source
that is there but cannot be read is skipped too, and Syver logs one warning for
the run, at the default log level, naming the source, the reason and the
`id-source` it used instead:

```text
[WARN] host identity: platform-uuid could not be read: ioreg timed out; id-source falls back to hostname, and fingerprint-signals has no machine-id
```

The id and the fingerprint of that run are not the host's usual ones, so
whatever collects the output may count it as another host. The warning is
logged when:

* on Linux, `/etc/machine-id` or `/var/lib/dbus/machine-id` exists but cannot
  be read, including when permission is denied, and no other machine-id was
  read; or `/sys/class/dmi/id/product_uuid` gives an error other than
  permission denied, when it was needed. Only root can read that file, so
  permission denied there is normal and not warned about;
* on Windows, reading `MachineGuid` fails for any reason other than the key or
  value not existing; or reading the firmware table fails, when it was needed;
* on macOS, `/usr/sbin/ioreg` times out, exits with an error or cannot be
  started, twice. Syver allows it 5 seconds and runs it once more after a
  failure; output that holds no valid platform UUID is not run again.

With `--host-id` or `SYVER_HOST_ID` the id does not change, so the warning only
says the fingerprint has no `machine-id`, and a firmware UUID that cannot be
read is not warned about. Formats without a `host` block, `-o exclude_host`,
and `serve` without `-o include_host` never look at the host, so they never log
it.

What each `id-source` means:

| `id-source` | The id is | How stable it is |
| --- | --- | --- |
| `override` | the value you set, as you wrote it | as stable as you keep it |
| `machine-id` | worked out from the Linux machine-id | survives reboots and upgrades; changes when the machine-id is regenerated or the OS reinstalled. Clones and images can share it |
| `machine-guid` | worked out from the Windows `MachineGuid` | set when Windows is installed; machines deployed from one image can share it |
| `platform-uuid` | worked out from the Mac's platform UUID | comes from the Mac's firmware |
| `dmi-uuid` | worked out from the firmware's system UUID | comes from the firmware; on Linux only root can read it, so other users get a different id |
| `hostname` | the host name, as the OS reports it | changes when the host name changes; a new container usually gets a new one |
| `none` | empty | |

The firmware's system UUID is never read inside a container: a container run
as root can read the host's, which would give every container on a host the
host's id.

## Reproducing the id

For `machine-id`, `machine-guid`, `platform-uuid` and `dmi-uuid`, the id is not
the identifier itself but a keyed hash of it, so the identifier never appears
in the output. The method is the one systemd uses for its application-specific
machine ids: HMAC-SHA256, keyed with the identifier's 16 bytes, over Syver's
application id, which is published and never changes:

```text
46a4608f00424c5b970a10d856676a20
```

The first 16 bytes of the result are marked as a version 4 UUID and written as
32 lowercase hexadecimal digits. Anyone who can read the identifier can
recompute the id; nobody can get the identifier back from the id.

With Python 3 on any operating system, where `SRC` is the identifier and `APP`
the application id:

<!-- example: e2e:python-recipe -->
```console
$ SRC=$(cat /etc/machine-id)
$ APP=46a4608f00424c5b970a10d856676a20
$ python3 -c 'import hmac,hashlib,sys
k=bytes.fromhex(sys.argv[1].replace("-","").lower()); a=bytes.fromhex(sys.argv[2])
b=bytearray(hmac.new(k,a,hashlib.sha256).digest()[:16]); b[6]=b[6]&15|64; b[8]=b[8]&63|128
print(b.hex())' "$SRC" "$APP"
0123456789ab4cde8f0123456789abcd
```

The value printed is the host's `id`. Where `SRC` comes from:

* **Linux**, for `id-source: machine-id`: `cat /etc/machine-id`, or
  `/var/lib/dbus/machine-id` when the first is missing or empty. For
  `dmi-uuid`: `/sys/class/dmi/id/product_uuid`, as root.
* **Windows**, for `id-source: machine-guid`, in PowerShell:

    <!-- example: src-windows -->
    ```powershell
    (Get-ItemProperty HKLM:\SOFTWARE\Microsoft\Cryptography).MachineGuid
    ```

* **Windows**, for `id-source: dmi-uuid`: there is no verified command yet.
  Set `SYVER_HOST_ID`, or compare with
  `(Get-CimInstance Win32_ComputerSystemProduct).UUID` yourself.
* **macOS**, for `id-source: platform-uuid`:

    <!-- example: src-macos -->
    ```sh
    ioreg -rd1 -c IOPlatformExpertDevice | awk -F'"' '/IOPlatformUUID/{print $4}'
    ```

On Linux with systemd, `systemd-id128` gives the same value for the
machine-id without Python:

<!-- example: e2e:systemd-id128 -->
```console
$ systemd-id128 machine-id --app-specific=46a4608f00424c5b970a10d856676a20
0123456789ab4cde8f0123456789abcd
```

## The fingerprint

The fingerprint is a SHA-256 hash of the machine's own identifiers, written as
64 lowercase hexadecimal characters. Two hosts with the same id and different
fingerprints are most likely clones of one machine. What goes in:

* the operating system's machine identifier (the Linux machine-id, the Windows
  `MachineGuid` or the Mac's platform UUID), when there is one;
* the MAC address of each network interface that counts (see
  [Which network interfaces count](#which-network-interfaces-count));
* the host name, in lower case, when it is valid.

`fingerprint-signals` lists which of these were found: `machine-id`, `mac`,
`hostname`. `machine-id` means the operating system's machine identifier on
every OS. The firmware's system UUID, `--host-id` and labels never go in, so
the fingerprint is the same whether Syver runs as root or not, and setting an
id of your own does not hide a clone.

These do **not** change the fingerprint:

* running Syver as root or as another user;
* a reboot;
* an interface going down, or a cable being unplugged: interfaces count whether
  they are up or not;
* an IP address change;
* a randomised (locally administered) Wi-Fi address;
* `--host-id`, `SYVER_HOST_ID` and labels;
* a change in the host name's upper and lower case;
* upgrading Syver, unless the release notes say the fingerprint changed.

These **do** change it:

* adding, removing or replacing a network interface that counts;
* the MAC address of an interface that counts changing;
* a change of host name;
* the operating system's machine identifier being regenerated, or not being
  readable on one run (Syver warns when that happens: see
  [How the id is chosen](#how-the-id-is-chosen));
* on a laptop, a Wi-Fi interface that shows its built-in address on one network
  and a private one on another;
* on Windows, an adapter that is disabled, rather than unplugged, may no longer
  be listed.

The fingerprint tells you something changed; it does not keep a MAC address
secret on a host with no machine identifier. There, as in most containers, it
is a hash of the MAC addresses and the host name only, which someone who knows
the host name could find by trying addresses.

## Which network interfaces count

An interface counts when it is backed by hardware, its MAC address is 6 bytes
and not all zeros, and it is either wired or has a globally administered
address. A globally administered address is one assigned by the maker of the
network card. A locally administered address has bit `0x02` of its first byte
set: randomised Wi-Fi addresses use them, and so do the virtual network cards
of many virtual machines and clouds. A wired virtual card counts even so,
because a cloned virtual machine gets a new address.

| OS | Counted | Not counted |
| --- | --- | --- |
| Linux | interfaces with a device behind them (`/sys/class/net/<name>/device` exists): wired always, wireless (`wireless` or `phy80211` present) only with a globally administered address | loopback, bridges, `docker0`, `veth`, tunnels, bonds and every other virtual interface. Inside a container the interfaces are usually virtual, so none count |
| Windows | adapters Windows reports as hardware interfaces, not filters: wired always, Wi-Fi only with a globally administered address | loopback and virtual adapters |
| macOS | `en0`, `en1` and so on, only with a globally administered address, except the internal interface to the Apple T2 chip, whose address is the same on every Mac that has one | private Wi-Fi addresses, `bridge`, `utun`, `awdl`, `llw`, `ap`, `anpi`, `gif`, `stf` |
| Other operating systems | none | |

A Mac whose only network is Wi-Fi with a private address has no counted
interface: its fingerprint is made from the platform UUID and the host name.

## Clones, images and containers

### A cloned virtual machine

**Symptom:** two hosts report the same `id` with different fingerprints.

**Why:** the clone kept the original's `/etc/machine-id`, so both work out the
same id, while their network cards and host names differ.

**Fix:** give the clone its own machine-id. On Linux with systemd, as root:

<!-- example: e2e:regen-machine-id -->
```console
$ rm -f /etc/machine-id && systemd-machine-id-setup
Initializing machine ID from random generator.
```

Other software uses the machine-id too, for example the systemd journal and
some DHCP clients, so do this before the clone goes into service. Or set an id
of your own with [`SYVER_HOST_ID`](#setting-the-id).

### A Windows image

**Symptom:** machines deployed from one Windows image report the same `id`.

**Why:** they share the image's `MachineGuid`.

**Fix:** set `SYVER_HOST_ID` on each machine. See
[Host identity on Windows](windows.md#host-identity-on-windows).

### A container image with a machine-id in it

**Symptom:** every container made from an image reports the same `id`, with
`id-source: machine-id`, and different fingerprints.

**Why:** the image was built with a filled `/etc/machine-id`, often by
installing systemd, and every container starts with a copy.

**Fix:** empty it in the image. Some images also keep a copy in
`/var/lib/dbus/machine-id`, which Syver reads when `/etc/machine-id` is empty,
so remove that too. In the image's Dockerfile:

<!-- example: e2e:dockerfile-empty-machine-id -->
```dockerfile
RUN : > /etc/machine-id && rm -f /var/lib/dbus/machine-id
```

Each container then reports its own host name as the id, which is new for every
container unless you set one, as below.

### Containers

**Symptom:** each run in a new container reports a different `id`, with
`id-source: hostname`.

**Why:** most images have no machine-id, the firmware's system UUID is never
read in a container, and each container gets a new random host name.

**Fix:** set the id. With `docker run`:

<!-- example: e2e:docker-env -->
```console
$ docker run --rm -i -e SYVER_HOST_ID=web-01 ghcr.io/krameff/syver:latest syver -g - validate -f json < syver.yaml
{"host":{"id":"web-01","id-source":"override",...},...}
```

`dsyver`, `dcsyver` and `ksyver` start a new container for each run in the
same way. Add `--host-id` to the options they pass to Syver:

<!-- example: e2e:dsyver-opts -->
```console
$ SYVER_OPTS="--host-id web-01 --format json" dsyver run alpine:3 sleep 300
...
INFO: Running Tests
{"host":{"id":"web-01","id-source":"override",...},...}
...
```

A container started with `--network host` sees the host's network cards, so
`mac` appears in `fingerprint-signals`; the id is still the container's host
name unless you set one.

Syver decides it runs in a container on Linux when it finds `/.dockerenv` or
`/run/.containerenv`, a `container` environment variable in its own
environment or the first process's, `KUBERNETES_SERVICE_HOST`, or a container
runtime's cgroup (v1) path for the first process. On Windows, Syver looks for
the `ContainerType` value Windows sets inside a container, under
`HKLM\SYSTEM\CurrentControlSet\Control`.

### A host with no machine-id

**Symptom:** on one host, the `id` differs between runs as root and runs as
another user: `id-source: dmi-uuid` as root, `hostname` otherwise. The
fingerprint is the same for both.

**Why:** the host has no machine-id, as on Alpine and other systems without
systemd, and only root can read the firmware's system UUID on Linux.

**Fix:** create a machine-id. Where D-Bus is installed (on Alpine, the `dbus`
package), as root:

<!-- example: e2e:dbus-uuidgen -->
```sh
dbus-uuidgen --ensure
```

This writes `/var/lib/dbus/machine-id`, which Syver reads. On a host with
systemd, `systemd-machine-id-setup` creates `/etc/machine-id`. Or set an id of
your own with `SYVER_HOST_ID`.

## Setting the id

`--host-id <id>`, or the environment variable `SYVER_HOST_ID`, sets the id for
`syver validate` and `syver serve`. `id-source` is then `override`. The
fingerprint still comes from the machine, so a clone with an id of its own can
still be spotted.

* The id is 1 to 253 characters from `A-Z a-z 0-9 . _ : @ / -`. That covers
  host names, FQDNs, UUIDs, cloud instance ids, ARNs, `user@host` and
  `rack3/slot7`. Spaces are not allowed, and are not trimmed.
* The flag wins over the variable. An exported but empty `SYVER_HOST_ID` counts
  as unset.
* There is no `GOSS_HOST_ID`.

<!-- example: e2e:host-id-flag -->
```console
$ syver validate -f json --host-id web-01
{"host":{"id":"web-01","id-source":"override",...},...}
```

<!-- example: e2e:host-id-env -->
```console
$ SYVER_HOST_ID=web-01 syver validate -f json
{"host":{"id":"web-01","id-source":"override",...},...}
```

An invalid value stops Syver with a usage error and exit status 2. It never
falls back to the id worked out from the machine, which would silently merge or
split hosts in whatever collects the output:

<!-- example: error-host-id -->
```console
$ syver validate --host-id 'web 01'
Incorrect Usage: invalid value "web 01" for flag -host-id: --host-id: the value contains ' '; use 1 to 253 characters from A-Z a-z 0-9 . _ : @ / -
Run 'syver validate --help' for usage.
$ syver validate --host-id web#1
Incorrect Usage: invalid value "web#1" for flag -host-id: --host-id: the value contains '#'; use 1 to 253 characters from A-Z a-z 0-9 . _ : @ / -
Run 'syver validate --help' for usage.
$ syver validate --host-id ""
Incorrect Usage: invalid value "" for flag -host-id: --host-id: the value is empty; use 1 to 253 characters from A-Z a-z 0-9 . _ : @ / -
Run 'syver validate --help' for usage.
$ SYVER_HOST_ID="web 01" syver validate
Incorrect Usage: could not parse "web 01" as string value from environment variable "SYVER_HOST_ID" for flag host-id: --host-id: the value contains ' '; use 1 to 253 characters from A-Z a-z 0-9 . _ : @ / -
Run 'syver --help' for usage.
$ syver serve --host-id "a b"
Incorrect Usage: invalid value "a b" for flag -host-id: --host-id: the value contains ' '; use 1 to 253 characters from A-Z a-z 0-9 . _ : @ / -
Run 'syver serve --help' for usage.
```

A value over 253 characters gives `--host-id: the value is 254 characters
long`, with the same rule after it.

## Labels

`--label key=value`, or the environment variable `SYVER_LABELS`, adds labels
to the `host` block for `syver validate` and `syver serve`: the environment, a
team, a role, anything you want to search by later.

* Give `--label` once per label, or separate labels with commas, in the flag
  and in the variable alike. So a value cannot contain a comma.
* A key is 1 to 63 characters from `A-Z a-z 0-9 . _ -` and starts with a letter
  or digit. A value is 0 to 256 bytes of UTF-8 with no control characters; an
  empty value (`--label canary=`) is allowed.
* At most 64 labels, and no key twice.
* `--label` replaces `SYVER_LABELS` as a whole; the two are not merged. An
  exported but empty `SYVER_LABELS` counts as unset. There is no `GOSS_LABELS`.
* Labels go into the `host` block only, so `-o exclude_host` leaves them out.

<!-- example: e2e:labels -->
```console
$ syver validate -f json --label env=prod --label team=web
{"host":{...,"labels":{"env":"prod","team":"web"}},...}
$ SYVER_LABELS=env=prod,team=web syver validate -f json
{"host":{...,"labels":{"env":"prod","team":"web"}},...}
```

An invalid label stops Syver with a usage error and exit status 2:

<!-- example: error-labels -->
```console
$ syver validate --label prod
Incorrect Usage: invalid value "prod" for flag -label: --label: "prod" is not key=value
Run 'syver validate --help' for usage.
$ syver validate --label env=a --label env=b
Incorrect Usage: invalid value "env=b" for flag -label: --label: the key "env" is given more than once
Run 'syver validate --help' for usage.
$ SYVER_LABELS=env=a,env=b syver validate
Incorrect Usage: could not parse "env=a,env=b" as []string value from environment variable "SYVER_LABELS" for flag label: --label: the key "env" is given more than once
Run 'syver --help' for usage.
$ syver validate --label -env=a
Incorrect Usage: invalid value "-env=a" for flag -label: --label: the key "-env" is not valid; use 1 to 63 characters from A-Z a-z 0-9 . _ - starting with a letter or digit
Run 'syver validate --help' for usage.
$ syver validate --label note=a,b
Incorrect Usage: invalid value "note=a,b" for flag -label: --label: "b" is not key=value
Run 'syver validate --help' for usage.
```

The other limits give, after the same `Incorrect Usage: invalid value ...`
start:

* `--label: the value of "note" is 257 bytes long; at most 256`
* `--label: the value of "note" contains a control character`
* `--label: the value of "note" is not valid UTF-8`
* `--label: 65 labels given; at most 64`

## Leaving the host block out

`-o exclude_host` leaves the `host` block out of `validate`'s output. The `run`
block is still written:

<!-- example: e2e:exclude-host -->
```console
$ syver validate -f json -o exclude_host
{"results":[...],"run":{...},"summary":{...}}
```

## Host identity and `serve`

`syver serve` writes neither block unless it is started with
`-o include_host`. Its responses can be read by anyone who can reach its
address, and with `-o include_host` they also tell them (see
[What leaves the host](#what-leaves-the-host)):

* the host name and the host's id;
* the labels, which are free text you chose;
* the Syver version, which says which security advisories apply;
* the full path of the spec, which often includes a user name.

So turn it on only where that is acceptable: serve over TLS with `--tls-cert`
and `--tls-key`, bind the listener with `--listen-addr` to an address only
trusted clients can reach, or put a firewall in front of it.
`-o include_host -o exclude_host` writes only the `run` block.

`serve` checks `--host-id` and `--label` as `validate` does, and refuses an
invalid value, but they have no effect unless `-o include_host` is given.

`serve` works out the host once, when it starts with `-o include_host`, and
uses it for every response: restart it after changing the host name or a
network card. Without `-o include_host` it does not look at the host at all.

A complete example, with a throwaway self-signed certificate, listening on the
loopback address only, then stopping the server:

<!-- example: e2e:serve-include-host -->
```console
$ openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:P-256 -pkeyopt ec_param_enc:named_curve -nodes -days 1 -subj /CN=localhost -keyout key.pem -out cert.pem 2>/dev/null
$ syver serve --tls-cert cert.pem --tls-key key.pem -l 127.0.0.1:9443 -o include_host >serve.log 2>&1 &
$ sleep 2
$ curl -sk -H 'Accept: application/json' https://localhost:9443/healthz
{"host":{"id":"0123456789ab4cde8f0123456789abcd","id-source":"machine-id",...},"results":[...],"run":{...},"summary":{...}}
$ kill $!
```

## Using the host name in a spec

The template function `hostname` returns the host's name, the same value as
`hostname` in the `host` block. It is not changed by `--host-id`. Quote it,
`"{{ hostname }}"`: a host name such as `123` or `true` would otherwise be read
as a number or a true/false value.

<!-- example: spec-hostname -->
```yaml+jinja
file:
  /etc/hostname:
    exists: true
    contents:
      - "{{ hostname }}"
  "/etc/pki/tls/certs/{{ hostname }}.crt":
    exists: true
```

`syver render` on a host named `web-01.example.com` prints:

<!-- example: spec-hostname-rendered -->
```yaml
file:
  /etc/hostname:
    exists: true
    contents:
    - web-01.example.com
  /etc/pki/tls/certs/web-01.example.com.crt:
    exists: true
```

The function returns only a valid host name (see
[The host block](#the-host-block)), so a name cannot add text to the spec that
changes its structure. On a host whose name is not valid, the spec fails to
load and no checks run:

<!-- example: error-hostname -->
```text
Error: template: test:5:12: executing "test" at <hostname>: error calling hostname: hostname: the system host name "bad_host-" is not a valid host name (1 to 253 characters from A-Z a-z 0-9 . _ -)
```

If the host name cannot be read at all, the error ends
`hostname: cannot read the system host name:` and the reason. See
[Templates](gossfile.md#templates) for templates in general.

## Older Syver releases

The host and run blocks, the flags and the template function are new in Syver
0.24.0. An older release:

| You use | Syver 0.23.0 and older |
| --- | --- |
| `--host-id`, `--label` | Stops with `Incorrect Usage: flag provided but not defined: -host-id` (or `-label`): exit 2 on 0.23.0; before 0.23.0, exit 1 and the full help |
| `SYVER_HOST_ID`, `SYVER_LABELS` | Ignored |
| `-o exclude_host`, `-o include_host` | Logs `[WARN] unknown format option "exclude_host" has no effect` and carries on, from 0.15.3; ignored without a warning before that |
| `{{ hostname }}` in a spec | Stops with `function "hostname" not defined`, exit 78, even when the spec sets `syver-version: 0.24.0`, because templates are rendered before that is checked |
| The host and run blocks | Not written |

With Syver 0.23.0:

<!-- example: e2e:older-release -->
```console
$ syver validate --host-id web-01
Incorrect Usage: flag provided but not defined: -host-id
Run 'syver validate --help' for usage.
$ syver validate --label env=prod
Incorrect Usage: flag provided but not defined: -label
Run 'syver validate --help' for usage.
$ SYVER_HOST_ID=web-01 syver validate -f json | jq -c keys
["results","summary"]
$ syver validate -o exclude_host
2026-12-14T10:00:00Z [WARN] unknown format option "exclude_host" has no effect; valid options: exclude_raw, perfdata, pretty, sort, verbose
.

Total Duration: 0.000s
Count: 1, Failed: 0, Skipped: 0
$ printf 'syver-version: 0.24.0\nmatching:\n  host:\n    content: "{{ hostname }}"\n    matches: web-01\n' | syver -g - validate
Error: template: test:4: function "hostname" not defined
```

## Troubleshooting

| Symptom | Cause | Fix |
| --- | --- | --- |
| `id-source` is `hostname` where you expected `machine-id` | No readable machine-id: a container, a minimal image, or a host without systemd | [Create a machine-id](#a-host-with-no-machine-id), or set `SYVER_HOST_ID` |
| Two hosts share an `id` | A cloned machine, or one image | [Clones, images and containers](#clones-images-and-containers) |
| The `id` changes between runs | A new container each run without `SYVER_HOST_ID`; or root and another user on a host with no machine-id; or a run that logged `host identity: ... could not be read` | [Containers](#containers), [A host with no machine-id](#a-host-with-no-machine-id), the next row |
| `[WARN] host identity: <source> could not be read: <reason>; id-source falls back to ...` | The OS identifier was there but reading it failed on this run: on macOS, `ioreg` timed out or failed twice, as can happen on a heavily loaded Mac; on Linux, a machine-id file that exists but cannot be read; on Windows, the registry read failed | One such run has a different `id` and fingerprint; later runs return to the usual ones. If it repeats, check what the reason names: the file's permissions, the registry key, or `ioreg -rd1 -c IOPlatformExpertDevice` run by hand. Or set `SYVER_HOST_ID` so the id does not depend on it |
| The fingerprint changed | One of the changes in [The fingerprint](#the-fingerprint) | Check what changed on the host |
| `hostname` is empty and Syver logs `the system host name "..." is not a valid host name; not used` | The host name breaks the host name rule | Fix the host name, or set `SYVER_HOST_ID` for the id |
| `flag provided but not defined: -host-id` | Syver older than 0.24.0 | Upgrade, or leave the flag out |
| `function "hostname" not defined` | Syver older than 0.24.0 | Upgrade |
| A `serve` response has no `host` | `serve` writes it only on request | Start `serve` with `-o include_host` |
| A usage error naming `--host-id` or `--label` | An invalid value | [Setting the id](#setting-the-id), [Labels](#labels) |
| `[WARN] format option "include_host" only applies to serve` | `-o include_host` given to `validate` | Leave it out: `validate` writes the block anyway |

To see which sources Syver tried and why it did not use them, run it at the
`DEBUG` log level with a format that writes the host block. Each source not
used gets one `host identity:` line with the reason, never the value, then one
line sums up. In a container with no machine-id and no network, for example:

<!-- example: e2e:debug-sources -->
```console
$ syver -L DEBUG validate -f json
...
2026-12-14T10:00:00Z [DEBUG] host identity: machine-id not used: absent
2026-12-14T10:00:00Z [DEBUG] host identity: dbus-machine-id not used: absent
2026-12-14T10:00:00Z [DEBUG] host identity: dmi-uuid not used: in a container
2026-12-14T10:00:00Z [DEBUG] host identity: mac not used: no counted network interface
2026-12-14T10:00:00Z [DEBUG] host identity: id-source hostname, fingerprint signals [hostname], container true
...
```

The sources are `machine-id`, `dbus-machine-id` and `dmi-uuid` on Linux,
`machine-guid` and `dmi-uuid` on Windows, `platform-uuid` on macOS, and `mac`
and `hostname` everywhere. Reasons include `absent`, `permission denied`,
`unreadable`, `empty`, `placeholder value`, `not 32 hexadecimal digits`,
`not a UUID`, `absent or placeholder value`, `not a valid smbios table`,
`in a container`, `no counted network interface`, `not a valid host name`,
`unavailable` and `not supported on this OS`; on macOS also
`ioreg timed out`, `ioreg exited with status N`,
`ioreg was stopped by a signal`, `ioreg could not be run`, `interrupted` and
`no valid uuid in the ioreg output`. A source whose read failed, rather than
being absent, also gets the warning described in
[How the id is chosen](#how-the-id-is-chosen), at the default log level, when
the id or the fingerprint had to do without it. On Linux, a host with more than
1024 network interfaces also gets
`mac not used: sys/class/net has over 1024 entries; the rest were not read`.
If reading the host fails unexpectedly, Syver carries on without any of these
sources and logs `collector not used: internal error`. On a host where every
source was used, only the last line is printed.
