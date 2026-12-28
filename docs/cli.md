# Command Line Interface

## Usage

```console
NAME:
   syver - Quick and Easy server validation

USAGE:
   syver [global options] [command [command options]]

COMMANDS:
   validate, v  Validate system
   serve, s     Serve a health endpoint
   render, r    render gossfile after imports
   autoadd, aa  automatically add all matching resource to the test suite
   add, a       add a resource to the test suite
   help, h      Shows a list of commands or help for one command

GLOBAL OPTIONS:
   --log-level string, --loglevel string, -L string, -l string  Log verbosity level (default: "INFO") [$SYVER_LOGLEVEL, $GOSS_LOGLEVEL]
   --syverfile string, --gossfile string, -g string             Syver file to read from / write to [$SYVER_FILE, $GOSS_FILE]
   --vars string [ --vars string ]                              json/yaml file containing variables for template. Can be specified multiple times. Later files override overlapping keys. [$SYVER_VARS, $GOSS_VARS]
   --vars-inline string                                         json/yaml string containing variables for template (overwrites vars) [$SYVER_VARS_INLINE, $GOSS_VARS_INLINE]
   --package string                                             Package type to use [apk, brew, dpkg, pacman, rpm]
   --help, -h                                                   show help
   --version, -v                                                print the version
```

!!! note
    Many flags can also be set with an environment variable, but not all of
    them: [Environment variables](#environment-variables) lists every flag,
    its variables and its default. `SYVER_*` variables are checked first; the
    legacy `GOSS_*` variables are still honored as a fallback, under the
    [compatibility policy](goss-vs-syver.md#compatibility-policy).

### `--version`

`syver --version` (or `-v`) prints three lines:

<!-- example: e2e:fips-version-plain -->
```console
$ syver --version
syver version 0.24.0
Krameff Solutions Ltd
fips140: mode=off module=none
```

A `-fips` binary prints the same first two lines, and names its module on
line 3:

<!-- example: e2e:fips-version-fips -->
```console
$ ./syver-linux-amd64-fips --version
syver version 0.24.0
Krameff Solutions Ltd
fips140: mode=on module=v1.26.0 module-id=v1.26.0-cd900eea
```

* Line 1 is the version, the same for an ordinary and a `-fips` binary of
  one release. Scripts that read the version should read it from this line;
  it always comes first.
* Line 2 is unchanged from earlier releases.
* Line 3 is the binary's [FIPS 140-3 state](fips.md#reading-line-3), as
  `key=value` pairs in a fixed order:
    * `mode`: `off`, `on` or `only`, the FIPS 140-3 mode syver is running in;
    * `module`: the frozen Go Cryptographic Module version the binary was
      built with (for example `v1.26.0`), or `none`;
    * `module-id`: the exact module build, present only when `module` is not
      `none`.

The version on line 1 comes from the build:

* release binaries report the version of their release tag, and so do
  `make build` and GoReleaser builds, which stamp it;
* `go install github.com/krameff/syver/cmd/syver@vX.Y.Z` reports `X.Y.Z`;
* a binary built yourself from a git checkout with `go build` or `go install`
  reports `(devel)`.

Earlier releases had no `--version` flag at all on a binary built with
`go build` or `go install`.

## Global options

Global options go before the command name, for example
`syver -L DEBUG --vars vars.yaml validate`. `validate`, `render`, `add` and
`autoadd` also accept them after the command name, and so does `serve`, with one
difference: under `serve` the `-l` alias belongs to
[`--listen-addr`](#serve), so the log level there is `--log-level`,
`--loglevel` or `-L`.

`--log-level <level>`, `--loglevel <level>`, `-L <level>`, `-l <level>`
:   Syver logging verbosity level (default: `INFO`), not case-sensitive.
    Lower levels of tracing include all upper levels also (ie. `INFO` includes `WARN` and `ERROR`).
    `level` can be one of:

    * `ERROR` - Critical errors that halt syver or significantly affect its functionality.
    * `WARN` - Non-critical issues, such as overwritten keys, an unrecognised top-level key, or deprecated features.
    * `INFO` - General operational messages, useful for tasks where a more structured output is needed
      (e.g. syver serve).
    * `DEBUG` - Information useful for the syver user to debug.
    * `TRACE` - Detailed internal system activities useful for syver developers to debug.

    After `serve`, use `--log-level`, `--loglevel` or `-L`: there `-l` means
    `--listen-addr`.

`--syverfile/--gossfile/-g <syverfile>`
:   The file to use when reading/writing tests. This flag controls the
    **CLI file path** (which file syver opens); it is unrelated to the
    **YAML import key** inside that file. Note the two use the same two
    names for different purposes: at the CLI level `--syverfile` is the
    primary flag and `--gossfile`/`-g` are aliases of it; inside the
    YAML/JSON content itself, the reverse is true: `gossfile:` is the
    canonical, emitted import key, and `syverfile:` is an input-only
    alias for it, folded in at decode time and never written back out by
    `render`. Use `--syverfile -`, `--gossfile -`, or `-g -` to read from
    `STDIN`. When unset, the first of `syver.yaml`, `syver.yml`,
    `goss.yaml`, `goss.yml` found in the current directory is used; if none
    exist, `add`/`autoadd` create `./syver.yaml`.

    Valid formats:
    * `yaml` *(default)*
    * `json`

`--vars <varfile>`
:   Files to read variables from when rendering gossfile [templates](gossfile.md#templates).
    Can be specified multiple times. Later files override overlapping keys.

    Valid formats:

    * `yaml` *(default)*
    * `json`

`--vars-inline <vars>`
:   Variables for [templates](gossfile.md#templates) given as a YAML or JSON
    string, for example `--vars-inline '{"package": "nginx"}'`. Keys set here
    override the same keys from `--vars` files; other keys from the files are
    kept. A value that cannot be parsed is rejected when the flag is read, and
    the error quotes what syver received, which shows when a shell has split
    the argument (see [Windows](windows.md)).

`--package <type>`
:   The package manager every `package:` check uses, and that orders versions
    for [`version-constraint`](package-versions.md).

    Valid options are:

    * `apk` (Alpine)
    * `brew` (Homebrew, macOS only; Syver 0.24.0 or later)
    * `dpkg` (Debian, Ubuntu)
    * `pacman` (Arch Linux)
    * `rpm` (RHEL and its relatives, Fedora, Amazon Linux, SUSE)

    Without it, Syver detects the package manager: on Linux from the
    distribution, then from which of `dpkg`, `rpm`, `apk` and `pacman` is on
    `PATH`; on macOS, Homebrew when it is installed in `/opt/homebrew` or
    `/usr/local`. When nothing is detected, every `package:` check fails with
    `could not detect Package type on this system, please use --package flag
    to explicitly set it` (Syver 0.24.0 or later; earlier releases reported
    every package as not installed).

    `brew` anywhere but macOS is a usage error, `brew is supported on macOS
    only`. On a Mac without Homebrew, `--package brew` fails every `package:`
    check with `--package brew: no Homebrew prefix found at /opt/homebrew or
    /usr/local`. Any other value is ignored, and Syver detects instead; so does
    a release before 0.24.0 given `brew`. See
    [Choosing the package manager](package-versions.md#choosing-the-package-manager-package).

### Exit codes

| Condition | Exit code |
| --- | --- |
| All checks pass | 0 |
| A check fails | 1 (`nagios`: 2; `prometheus`: 0) |
| `prometheus` cannot write its output | 255 (-1 on Windows) |
| `--retry-timeout` runs out while checks still fail | 3 (`nagios`: 2) |
| The spec cannot be read | 78 (`nagios`: 3) |
| Another error stops `validate` | 1 (`nagios`: 3) |
| A usage error: unknown flag, bad flag value, bad value in an environment variable, unknown command, unknown `--format` or `--log-level` | 2 |
| `validate` or `render` interrupted by SIGINT (Ctrl-C, or Ctrl-Break on Windows) | 130 |
| `validate` or `render` interrupted by SIGTERM | 143 |
| `serve` stopped by SIGINT or SIGTERM | 0 |
| An error in `serve`, `render`, `add` or `autoadd` | 1 |
| macOS or Windows without [`--use-alpha=1`](platforms.md) | 1 |

`prometheus` never retries under `--retry-timeout`, because a failing run
exits 0, and `discovery` ignores `--retry-timeout`.

A usage error prints the error and a pointer to `--help` on stderr, and
nothing on stdout. The pointer names the command whose flag was wrong, or
`syver --help` for a bad environment value or an unknown command:

```console
$ syver validate --bogus
Incorrect Usage: flag provided but not defined: -bogus
Run 'syver validate --help' for usage.
```

A bad value in an environment variable that sets a global option, such as
`SYVER_LOGLEVEL`, is reported for every command, `help` included.

An interrupted `validate` keeps the results it has printed, with the
interrupted checks reported as failed, and adds one
`Error: interrupted (interrupt signal received)` line, or
`(terminated signal received)` for SIGTERM. An interrupted `render`, an
interrupted `validate --format discovery`, and a `validate` interrupted while
its `discovery:` checks run print only that line. A second signal terminates the process at once, unless
SIGINT was ignored when syver started, as it is for a background job of a
non-interactive shell or under `nohup`; SIGTERM still works there.

## Commands

Commands are the actions syver can run.
* [add](#add): add a single test for a resource
* [autoadd](#autoadd): automatically add multiple tests for a resource
* [render](#render): renders and outputs the gossfile, importing all included gossfiles
* [serve](#serve): serves the gossfile validation as an HTTP endpoint on a specified address and port,
    so you can use your gossfile as a health report for the host
* [validate](#validate): runs the syver test suite on your server

### `add`

!!! abstract "Add system resource to test suite"
    ```console
    syver add [--exclude-attr <pattern>] <test> [<test>]
    syver a [--exclude-attr <pattern>] <test> [<test>]
    ```

This will add a test for a resource. Non existent resources will add a test to ensure they do not exist on the system.
A sub-command *resource type* has to be provided when running `add`.

`--exclude-attr`
:   Ignore **non-required** attribute(s) matching the provided glob when adding a new resource,
    may be specified multiple times.

!!! example
    ```console
    syver add file /etc/passwd
    syver a user nobody
    syver add --exclude-attr home --exclude-attr shell user nobody
    syver a --exclude-attr '*' user nobody
    ```

A `{{` that `add` records from the host, in a value or in a resource name, is
written as `` {{`{{`}} ``, a template action whose output is `{{`, so the spec
checks the literal text the host gave rather than running it as a
[template](gossfile.md#templates). [`render`](#render) shows it as `{{`; the
`Adding ...` line shows the name as it is written to the file. Entries written
by earlier releases are not changed. To look for a `{{` you did not write on
purpose, run `grep -n '{{' <spec>`. Run `syver add` again to rewrite an entry
whose value holds one; an entry whose name holds one must be deleted by hand
and added again, because the new name is written in the escaped form and does
not replace the old entry.

`add` refuses a spec that holds more than one
[YAML document](gossfile.md#one-yaml-document-per-file) and leaves it as it
was.

#### Resources types

| Type                                       | Description                                                                                                                     |
|--------------------------------------------|---------------------------------------------------------------------------------------------------------------------------------|
| [`addr`](gossfile.md#addr)                 | Verify if a remote `address:port` is reachable                                                                                  |
| [`command`](gossfile.md#command)           | Run a [command](gossfile.md#command) and validate the exit status and/or output                                                 |
| [`dns`](gossfile.md#dns)                   | Resolves a [dns](gossfile.md#dns) name and validates the addresses                                                              |
| [`file`](gossfile.md#file)                 | Validate a [file](gossfile.md#file) existence, permissions, stats (size, etc) and contents                                      |
| [`syver`](gossfile.md#gossfile)            | Includes the contents of another [gossfile](gossfile.md) (alias: `goss`)                                                        |
| [`group`](gossfile.md#group)               | can validate the existence and values of a [group](gossfile.md#group) on the system                                             |
| [`http`](gossfile.md#http)                 | Validate the HTTP response code, headers, and content of a URI                                                                  |
| [`interface`](gossfile.md#interface)       | Validate the existence and values (es. the addresses) of a network interface                                                    |
| [`kernel-param`](gossfile.md#kernel-param) | Validate kernel parameters (sysctl values)                                                                                      |
| [`mount`](gossfile.md#mount)               | Validate the existence and options relative to a [mount](gossfile.md#mount) point                                               |
| [`package`](gossfile.md#package)           | Validate the status of a [package](gossfile.md#package) with the host's package manager; Homebrew on macOS                      |
| [`pkg-baseline`](gossfile.md#pkg-baseline) | Validate that a Linux host has exactly a recorded set of packages; see [`add pkg-baseline`](#add-pkg-baseline)                  |
| [`port`](gossfile.md#port)                 | Validate the status of a local [port](gossfile.md#port), for example `80` or `udp:123`                                          |
| [`process`](gossfile.md#process)           | Validate the status of a [process](gossfile.md#process)                                                                         |
| [`registry`](gossfile.md#registry)         | Validate a Windows [registry](gossfile.md#registry) key or value. Windows only                                                  |
| [`service`](gossfile.md#service)           | Validate if a [service](gossfile.md#service) is running and/or enabled at boot                                                  |
| [`user`](gossfile.md#user)                 | Validate the existence and values of a [user](gossfile.md#user) on the system                                                   |

`syver add package` on a Mac reads [Homebrew](package-versions.md#homebrew-macos)
and sets `syver-version: 0.24.0` in the file if it is absent or lower, printing
a line when it does, because an earlier release would read the file with
another package manager.

#### `add pkg-baseline`

!!! abstract "Record every installed package"
    ```console
    syver add pkg-baseline [--versions name-only|newer|exact] [--ignore GLOB]... [--allow GLOB]... [<manager>]
    ```

Requires syver 0.20.0 or later, on Linux. Writes one
[`pkg-baseline`](gossfile.md#pkg-baseline) entry listing every package
installed on this host, keyed by its package manager, and sets
`syver-version: 0.20.0` in the file if it is absent or lower, printing a line
when it does. The argument is optional; if given, it must be this host's
package manager (`rpm`, `dpkg`, `apk` or `pacman`). The global `--package`
flag picks the package manager when it cannot be detected. On Windows and
macOS the command fails, even with `--package`.

`--versions`
:   `name-only`, `newer` or `exact`. With `newer` or `exact` the installed
    versions are recorded too, with `version-match` set to the mode. Without
    the flag a new entry records names only.

`--ignore`
:   A glob of package names to leave out entirely. May be given more than once.

`--allow`
:   A glob of package names that may be installed without being recorded. May
    be given more than once.

A bad `--versions` value or glob fails before anything is read from the host.

Running it again over an existing entry refreshes the package list from the
host and keeps the entry's other settings: `ignore`, `allow` and
`version-match`, unless the matching flag is given, and `title`, `meta`,
`skip`, `skip-reason`, `depends-on` and `register` always. Versions are
recorded again if the kept `version-match` checks them, and not otherwise.

!!! example
    ```console
    syver add pkg-baseline
    syver add pkg-baseline --versions newer --ignore 'kernel*' --allow 'python3-*'
    ```

As with every `syver add`, the file is rewritten from what Syver understands,
so top-level blocks it does not know, `x-` blocks and anchors are not kept.

### `autoadd`

!!! abstract "Auto add all matching resources to test suite"
    ```console
    syver autoadd [arguments...]
    syver aa [arguments...]
    ```

Automatically [adds](#add) all **existing** resources matching the provided argument.
Several names can be given at once. If any name matches nothing, `autoadd` says
which one and exits non-zero; the resources found for the other names are still
written. A `{{` it records is written as `` {{`{{`}} ``, as by [`add`](#add).

Will automatically add the following matching resources:
* `file` - only if argument contains `/`
* `group`
* `package` - not on a host where no package manager is detected; on a Mac, a
  Homebrew alias is left out with a warning naming the formula
* `port`
* `process` - Also adding any ports it's listening to (on Linux, the ports of
  another user's process need root; on Windows, any account sees them). If
  Syver cannot read the host's listening sockets, it adds the process without
  them and says so.
* `service`
* `user`

Will **NOT** automatically add:
* `addr`
* `command` - for safety
* `dns`
* `http`
* `interface`
* `kernel-param`
* `mount`

!!! example
    ```console
    syver autoadd sshd
    ```

    Generates the following `syver.yaml` (or adds to whichever spec file it finds)

    ```yaml
    port:
      tcp:22:
        listening: true
        ip:
        - 0.0.0.0
        pid:
        - 1234
      tcp6:22:
        listening: true
        ip:
        - '::'
        pid:
        - 1234
    service:
      sshd:
        enabled: true
        running: true
    user:
      sshd:
        exists: true
        uid: 74
        gid: 74
        groups:
        - sshd
        home: /var/empty/sshd
        shell: /sbin/nologin
    group:
      sshd:
        exists: true
        gid: 74
    process:
      sshd:
        running: true
        status:
        - sleep
        user:
        - root
    ```

### `render`

!!! abstract "Render gossfile after importing all referenced gossfiles"
    ```
    syver render
    syver r
    ```

This command allows you to keep your tests separated and render a single, valid, gossfile,
by including them with the `gossfile` directive.

`--debug`
:   This prints the rendered golang template prior to printing the parsed JSON/YAML gossfile.

`--discover <gossfile>`
:   Gossfile containing `discovery:` tests to run before rendering, as for
    [validate](#validate). Without it, an inline `discovery:` section in the
    gossfile runs. Either way the results fill `.Discovered`, so the rendered
    output matches what `validate` would check on this host. Environment
    variables: `SYVER_DISCOVER`, `GOSS_DISCOVER` (checked in that order).

`--no-discover`
:   Run no discovery tests. Every register declared in the gossfile's
    `discovery:` section renders as `false`. A `.Discovered` key that no
    `discovery:` test declares is still an error. Cannot be combined with
    `--discover`.

The output is the spec after its templates ran. `validate` renders a spec
again when it reads it, so a `{{` in `render` output runs as a template on
that second pass, whether it came from vars, a file, the environment, a
literal written as `` {{`{{`}} `` or a value recorded by [`add`](#add). Pipe
`render` output into `syver -g - validate` only when it holds no `{{`;
otherwise validate the spec file itself.

!!! example
    ```console
    $ cat goss_httpd_package.yaml
    package:
      httpd:
        installed: true
        versions:
        - 2.2.15

    $ cat goss_httpd_service.yaml
    service:
      httpd:
        enabled: true
        running: true

    $ cat goss_nginx_service-NO.yaml
    service:
      nginx:
        enabled: false
        running: false

    $ cat goss.yaml
    gossfile:
      goss_httpd_package.yaml: {}
      goss_httpd_service.yaml: {}
      goss_nginx_service-NO.yaml: {}

    $ syver -g goss.yaml render
    package:
      httpd:
        installed: true
        versions:
        - 2.2.15
    service:
      httpd:
        enabled: true
        running: true
      nginx:
        enabled: false
        running: false
    ```

### `serve`

!!! abstract "Serve a health endpoint"
    ```console
    syver serve [<opts>...]
    syver s [<opts>...]
    ```

`serve` exposes the syver test suite as a health endpoint on your server.
The end-point will return the test results in the format requested and an http status of 200 or 503.

`serve` will look for a test suite in the same order as [validate](#validate)

Sending a response is limited to 30 seconds once the checks have finished; the
checks themselves are not time-limited. A `user` check on an account that is
not in `/etc/passwd`, or a `group` check on one that is not in `/etc/group`, asks
the host's directory through `getent`. If the directory is not answering, each
such lookup gives up after about 35 seconds (see
[timeout values](gossfile.md#command)), and the response waits for it. A `user`
check that also asserts `groups` makes up to three lookups in a row, so a slow
directory can hold it for about 105 seconds.

!!! warning "The endpoint is unauthenticated"

    `serve` has no authentication or authorization of its own. It serves HTTPS
    when given `--tls-cert` and `--tls-key`, and plain HTTP otherwise. Either
    way, anyone who can reach the listen address can run the suite and read its
    full output -- including the verbatim stdout and stderr of any
    [`command`](gossfile.md#command) resource, which may carry file paths,
    versions, or other host detail.

    Bind it to a trusted network or an address reachable only by your health
    checker, put a reverse proxy in front of it if you need auth, and keep
    secrets out of command output.

`--cache <duration>`, `-c <duration>`
:   Time to cache the results (default: 5s). A value of `0` or less disables
    the cache, so the checks run on every request.

`--endpoint <endpoint>`, `-e <endpoint>`
:   Endpoint to expose (default: `/healthz`)

`--format <format>`, `-f <format>`
:   Output format, same as [validate](#validate) except `discovery`

`--format-options <option>`, `-o <option>`
:   Output format options, same as [validate](#validate). May be given more than once.
    An option name that no format knows logs a warning naming the option and listing
    the valid ones, once per option however often it is repeated; `serve` still
    starts. An option the configured format ignores
    is accepted without a warning, because a request's `Accept` header can select
    a different format that uses it.

    `serve` writes no `host` or `run` block unless it is given `-o include_host`.
    With it, `json`, `structured` and `junit` responses carry both, and
    `-o exclude_host` as well leaves only the `run` block. The response then
    also tells anyone who can reach the endpoint the host name, the host's id,
    the labels, the Syver version and the spec's path; see
    [Host identity and `serve`](host-identity.md#host-identity-and-serve).

`--host-id <id>`, `--label <key=value>`
:   As for [validate](#validate), for the `host` block `-o include_host` writes.
    An invalid value is refused even without `-o include_host`, but a valid one
    has no effect without it.
    Environment variables: `SYVER_HOST_ID` and `SYVER_LABELS` (no `GOSS_*` names).

`--listen-addr [ip]:port`, `-l [ip]:port`
:   Address to listen on (default: `:8080`)

`--log-level <level>`, `--loglevel <level>`, `-L <level>`
:   The [global log level](#global-options), also accepted after `serve`
    (default: `INFO`). Under `serve`, `-l` is `--listen-addr`, not the log level.

`--max-concurrent <num>`
:   Max number of tests to run concurrently, at least 1. A lower value is
    rejected with an error.

SIGINT or SIGTERM stops `serve` gracefully, and it exits 0.

`--tls-cert <file>`
:   Serve over HTTPS using this PEM certificate. The file can hold the full
    chain, leaf first. Needs `--tls-key` too. Read once at startup: restart
    `serve` after renewing the certificate. TLS 1.2 is the oldest version
    accepted, and HTTP/2 is offered to clients that ask for it. A missing,
    unreadable, encrypted or mismatched certificate and key stop `serve` at
    startup, before discovery runs, and so does giving either flag an empty
    value. At startup `serve` logs the certificate's subject, names and expiry
    date at INFO, and a WARN if the certificate has expired or is not yet
    valid; it still starts. Failed handshakes (load-balancer TCP probes,
    plain-HTTP clients, clients that reject the certificate) are logged only
    at `-L DEBUG`. Environment variable: `SYVER_TLS_CERT` (no `GOSS_*` name).

`--tls-key <file>`
:   Unencrypted PEM private key for `--tls-cert`. Needs `--tls-cert` too.
    Make the file readable only by the user `serve` runs as (mode `0600`).
    Environment variable: `SYVER_TLS_KEY` (no `GOSS_*` name).

`--discover <gossfile>`
:   Gossfile containing `discovery:` tests, as for [validate](#validate).
    Without it, an inline `discovery:` section in the gossfile runs. Discovery
    runs once, when `serve` starts, and its results hold for the life of the
    server; each request re-runs the tests, not discovery. Environment
    variables: `SYVER_DISCOVER`, `GOSS_DISCOVER` (checked in that order).

!!! example
    ```console
    $ syver serve &
    $ curl http://localhost:8080/healthz
    # JSON endpoint
    $ syver serve --format json &
    $ curl localhost:8080/healthz
    # rspecish output format in response via content negotiation
    syver serve --format json &
    curl -H "Accept: application/vnd.goss-rspecish" localhost:8080/healthz
    # HTTPS
    $ syver serve --tls-cert server.crt --tls-key server.key &
    $ curl --cacert ca.crt https://host:8080/healthz
    ```

On Windows, `curl.exe --cacert` against a certificate from a private CA also
needs `--ssl-no-revoke`: Windows' TLS library cannot check revocation for a CA
that publishes no revocation list, and refuses the connection.

The `application/vnd.goss-{output format}` media type can be used in the `Accept` request header
to determine the response's content-type.
You can also `Accept: application/json` to get back `application/json`.

!!! warning "`serve` is unauthenticated, and the response describes your host"

    There is no authentication or authorisation on this endpoint, and it is
    plain HTTP unless `--tls-cert` and `--tls-key` are given. Anyone who can
    reach it gets your full compliance posture: every resource the spec names,
    and whether each one passed.

    Failing checks also carry the underlying error text, which can be
    host-specific. A registry key that exists but cannot be read reports the
    access-denied error rather than simply "absent"; a user or group lookup that
    could not complete reports why. That distinction is deliberate and is what
    stops a check that never ran being reported as a check that passed, but it
    does mean the response says slightly more than pass or fail.

    Treat the endpoint, not the error text, as the thing to control. Bind it to
    an interface you trust, put it behind whatever fronts your other internal
    endpoints, and do not point `serve` at a spec naming paths you would not
    show to anyone who can reach the port.

### `validate`

!!! abstract "Validate the system"
    ```console
    syver validate [<opts>...]
    syver v [<opts>...]
    ```

`validate` runs the syver test suite on your server. Prints an rspec-like (by default) output of test results.
The exit status is listed under [Exit codes](#exit-codes).

With `documentation` and `rspecish`, errors and `--retry-timeout` progress
are printed on stdout with the results. With any other format, stdout holds
only the result, and errors and `--retry-timeout` progress go to stderr,
except that `nagios` prints its errors on stdout, where Nagios reads them.
So with those formats an error loading the spec, whose text can quote spec
or variable values, is printed on stderr. Log lines (`WARN`, `INFO`,
`DEBUG`) always go to stderr. Lines on stderr are never coloured; lines on
stdout follow `--color`/`--no-color` and, when neither is given, whether
stdout is a terminal.

`--format <format>`, `-f <format>`
:   Output format. Can be one of:
    - `documentation` - Verbose test results
    - `json` - Detailed test result on a single line (See `pretty` format option). A value
      JSON cannot hold, an infinity or not-a-number (`.inf`, `.nan`), is written as the
      string `"+Inf"`, `"-Inf"` or `"NaN"`, and a map key that is not text (`1`, `true`) as
      its text form (`"1"`, `"true"`). A result that still cannot be written appears as a
      failed entry naming the check and the reason. Also carries a `host` and a `run`
      block; see [Host identity](host-identity.md)
    - `structured` - Like `json`, but each result also carries a human-readable
      `summary-line` and `summary-line-compact`, and the document gains a
      `summary` object (`test-count`, `failed-count`, `total-duration`) plus a
      top-level `summary-line`. Useful when the same output has to be both
      machine-parsed and read by a person. Supports the `pretty` and `sort`
      format options. Also carries a `host` and a `run` block; see
      [Host identity](host-identity.md)
    - `junit` - JUnit XML. A test whose resource has a `meta:` block carries it as a
      `<properties>` element inside its `<testcase>`, one `<property>` per value, in sorted
      key order. Nested maps flatten to dotted names (`owner.team`) and lists to indexed
      names (`tags[0]`, `refs[1].id`); an empty nested map or list keeps its name with an
      empty value. A key that itself contains a dot can produce the same name as a nested
      path: `owner.team: a` alongside `owner: {team: b}` gives two `<property>` elements
      both named `owner.team`. Names and values are XML-escaped, and a control character that XML
      cannot represent becomes U+FFFD. Nesting deeper than 10 levels is cut off with the
      value `[truncated: nested deeper than 10 levels]`. A test without `meta:` has no
      `<properties>` element. Properties inside `<testcase>` are a widely used extension:
      parsers that validate strictly against the Ant JUnit schema, which allows
      `<properties>` only under `<testsuite>`, reject them, and some CI systems (GitLab
      among them) accept the file but ignore the properties. `json` and `structured`
      carry `meta:` unflattened. The host and run blocks are written as `syver.host.*` and
      `syver.run.*` properties of the `<testsuite>`, before the first test case, and the
      host name as its `hostname` attribute; see [Host identity](host-identity.md)
    - `nagios` - Nagios/Sensu compatible output /w exit code 2 for failures, and 3
      (UNKNOWN) when the spec cannot be read or another error stops the run
    - `rspecish` **(default)** - Similar to rspec output
    - `tap`
    - `prometheus` - Prometheus compatible output. Exits 0 even when checks fail: the
      outcome is carried in the metrics, and a non-zero status would break collectors such as
      the node_exporter textfile collector that read it as a failed write
    - `silent` - No output. Avoids exposing system information (e.g. when serving tests as a healthcheck endpoint)
    - `discovery` - JSON vars output from [discovery tests](gossfile.md#discovery); always exits 0 on successful execution

`--format-options <option>`, `-o <option>`
:   Output format option, may be given more than once (`-o pretty -o sort`):
    - `perfdata` - Outputs Nagios "performance data". Applies to `nagios` output
    - `verbose`  - Gives verbose output. Applies to `nagios` and `prometheus` output
    - `pretty`   - Pretty printing. Applies to `json`, `structured` and `discovery` output
    - `sort`     - Sorts the results. Applies to `documentation`, `json`, `junit`, `rspecish`,
      `structured` and `tap` output
    - `exclude_raw` - Drops the "the raw value was" lines from the human-readable message of a
      [transformed](gossfile.md#transforms) test. Applies to `documentation`, `junit`, `nagios`,
      `rspecish` and `tap` output, and to the `summary-line` and `summary-line-compact` strings
      of `json` and `structured` output. Those two formats still carry the raw value in each
      result's `matcher-result.untransformed-value` field
    - `exclude_host` - Leaves the `host` block out; the `run` block is still written. Applies to
      `json`, `structured` and `junit` output. See [Host identity](host-identity.md#leaving-the-host-block-out)
    - `include_host` - Applies to [`serve`](#serve) only, which writes no host or run block without
      it. `validate` writes them by default, so here it changes nothing and logs a `WARN` line

    An option name that no format knows logs a warning naming the option and listing
    the valid ones; the run continues. Each option is reported once per run, however
    often it is repeated (`-o bogus -o bogus,BOGUS` warns once). An option that another format uses but
    the chosen one ignores, such as `-o pretty` with `rspecish`, logs a `WARN` line
    and the run continues.

The [global `--log-level`](#global-options) can also be given after `validate`,
as in `syver validate -L DEBUG`.

`--host-id <id>`
:   The id written in the `host` block of `json`, `structured` and `junit` output,
    instead of the one worked out from the machine: 1 to 253 characters from
    `A-Z a-z 0-9 . _ : @ / -`. An invalid value is a usage error (exit 2).
    Environment variable: `SYVER_HOST_ID` (no `GOSS_*` name). See
    [Setting the id](host-identity.md#setting-the-id).

`--label <key=value>`
:   A label for the `host` block of `json`, `structured` and `junit` output. Give it
    once per label, or separate labels with commas, so a value cannot contain a comma.
    An invalid label is a usage error (exit 2). Environment variable: `SYVER_LABELS`,
    which `--label` replaces as a whole (no `GOSS_*` name). See
    [Labels](host-identity.md#labels).

`--max-concurrent <num>`
:   Max number of tests to run concurrently, at least 1. A lower value is
    rejected with an error.

`--discover <gossfile>`
:   Gossfile containing `discovery:` tests to run before the main `-g` gossfile. Results are
    injected as `.Discovered` for template rendering. When the main gossfile also has an inline
    `discovery:` section, the `--discover` file wins. Environment variables:
    `SYVER_DISCOVER`, `GOSS_DISCOVER` (checked in that order).

    See [discovery](gossfile.md#discovery).

`--color`/`--no-color`
:   Force color or disable color

`--retry-timeout <timeout>`, `-r <timeout>`
:   Retry on failure for up to this long after the first attempt starts.
    After each failed attempt, syver sleeps for `--sleep`, or only for the
    time left when that is shorter, and it never starts an attempt after
    the deadline, so a retry can start at the deadline itself. With checks
    that finish quickly, `-r 3s` with the default `--sleep 1s` tries at
    about 0, 1, 2 and 3 seconds, and `-r 3s -s 5s` at about 0 and 3
    seconds. Slower checks push each attempt later, so fewer fit. A run
    that is still failing exits 3 (2 with `nagios`).

    With `documentation` and `rspecish`, every attempt's result and a
    `Retrying in` line between them are printed. With any other format, only
    the last attempt's result is printed, so the output is one valid
    document, and each earlier attempt gets one line on stderr:

    ```console
    Attempt #1: Count: 1, Failed: 1, Skipped: 0. Retrying in 1s (elapsed/timeout time: 0.002s/2s)
    ```

    `prometheus` exits 0 when checks fail, so it never retries, and
    `discovery` ignores `--retry-timeout`.

    *default: `0`*

`--sleep <duration>`, `-s <duration>`
:   Time to sleep between attempts. The sleep before the last retry is
    shortened so that it does not pass the `--retry-timeout` deadline

    *default: `1s`*

An unrecognised top-level key in the gossfile (a typo, or a key syver
doesn't know yet) also produces a `WARN` line here, naming the file, the
line, and a suggestion if the key is close to a real one:

```console
[WARN] syver.yaml:4: unknown top-level key "prot" -- ignored (did you mean "port"?)
```

It doesn't fail the run or change `Count`/`Failed` -- the key is still
skipped, syver just tells you it happened. See
[Unknown top-level keys](gossfile.md#unknown-top-level-keys) for the full
picture, including the two cases that are deliberately exempt.

!!! example

    ```console
    $ syver validate --format documentation
    File: /etc/hosts: exists: matches expectation: [true]
    DNS: localhost: resolvable: matches expectation: [true]
    [...]
    Total Duration: 0.002s
    Count: 10, Failed: 2, Skipped: 0

    $ syver validate -g goss.yml --discover discovery.yaml --format documentation
    File: /etc/hosts: exists: matches expectation: true
    File: /etc/hosts: contents: matches expectation: ["localhost"]
    [...]
    Total Duration: 0.000s
    Count: 2, Failed: 0, Skipped: 0

    $ syver --vars <(syver validate -g discovery.yaml --format discovery) \
        validate -g goss.yml --format documentation
    File: /etc/hosts: exists: matches expectation: true
    File: /etc/hosts: contents: matches expectation: ["localhost"]
    [...]
    Total Duration: 0.000s
    Count: 2, Failed: 0, Skipped: 0

    $ curl -s https://static/or/dynamic/goss.json | syver validate
    ...F.F
    [...]
    Total Duration: 0.002s
    Count: 6, Failed: 2, Skipped: 0

    $ syver render | ssh remote-host 'syver -g - validate'
    ......

    Total Duration: 0.002s
    Count: 6, Failed: 0, Skipped: 0

    $ syver validate --format nagios -o verbose -o perfdata
    GOSS CRITICAL - Count: 76, Failed: 1, Skipped: 0, Duration: 1.009s|total=76 failed=1 skipped=0 duration=1.009s
    Fail 1 - DNS: localhost: addrs: doesn't match, expect: [["127.0.0.1","::1"]] found: [["127.0.0.1"]]
    $ echo $?
    2
    ```

!!! note
    `syver render | ssh remote-host 'syver -g - validate'` renders the spec
    twice, the second time on the remote host. Use it only when the rendered
    output holds no `{{` (see [`render`](#render)).

## Environment variables

Every flag syver defines, with its environment variables and default, as
registered in the binary. Where a flag has variables, the `SYVER_*` name is
checked first and the `GOSS_*` name is the fallback. An exported but empty
`SYVER_*` variable counts as unset, so it never hides a real `GOSS_*` value. A
command line flag beats both variables. Variables added since the rename have a
`SYVER_*` name only, shown as "none" in the `GOSS_*` column. Flags marked
"none" in both columns can only be set on the command line.

| Command | Flag | `SYVER_*` variable | `GOSS_*` variable | Default |
| --- | --- | --- | --- | --- |
| global | `--log-level`, `--loglevel`, `-L`, `-l` | `SYVER_LOGLEVEL` | `GOSS_LOGLEVEL` | `INFO` |
| global | `--syverfile`, `--gossfile`, `-g` | `SYVER_FILE` | `GOSS_FILE` | first of `syver.yaml`, `syver.yml`, `goss.yaml`, `goss.yml`, else `./syver.yaml` |
| global | `--vars` | `SYVER_VARS` | `GOSS_VARS` | unset |
| global | `--vars-inline` | `SYVER_VARS_INLINE` | `GOSS_VARS_INLINE` | unset |
| global | `--package` | none | none | detected from the system |
| global | `--use-alpha` (macOS and Windows builds only) | `SYVER_USE_ALPHA` | `GOSS_USE_ALPHA` | `0` |
| global | `--version`, `-v` | none | none | |
| `validate` | `--format`, `-f` | `SYVER_FMT` | `GOSS_FMT` | `rspecish` |
| `validate` | `--format-options`, `-o` | `SYVER_FMT_OPTIONS` | `GOSS_FMT_OPTIONS` | unset |
| `validate` | `--color` | `SYVER_COLOR` | `GOSS_COLOR` | `false` |
| `validate` | `--no-color` | `SYVER_NOCOLOR` | `GOSS_NOCOLOR` | `false` |
| `validate` | `--sleep`, `-s` | `SYVER_SLEEP` | `GOSS_SLEEP` | `1s` |
| `validate` | `--retry-timeout`, `-r` | `SYVER_RETRY_TIMEOUT` | `GOSS_RETRY_TIMEOUT` | `0s` (no retry) |
| `validate` | `--max-concurrent` | `SYVER_MAX_CONCURRENT` | `GOSS_MAX_CONCURRENT` | `50` |
| `validate` | `--discover` | `SYVER_DISCOVER` | `GOSS_DISCOVER` | unset |
| `validate` | `--host-id` | `SYVER_HOST_ID` | none | worked out from the machine, see [Host identity](host-identity.md) |
| `validate` | `--label` | `SYVER_LABELS` | none | unset |
| `serve` | `--format`, `-f` | `SYVER_FMT` | `GOSS_FMT` | `rspecish` |
| `serve` | `--format-options`, `-o` | `SYVER_FMT_OPTIONS` | `GOSS_FMT_OPTIONS` | unset |
| `serve` | `--cache`, `-c` | `SYVER_CACHE` | `GOSS_CACHE` | `5s` |
| `serve` | `--log-level`, `--loglevel`, `-L` (not `-l`, which is `--listen-addr` here) | `SYVER_LOGLEVEL` | `GOSS_LOGLEVEL` | `INFO` |
| `serve` | `--listen-addr`, `-l` | `SYVER_LISTEN` | `GOSS_LISTEN` | `:8080` |
| `serve` | `--endpoint`, `-e` | `SYVER_ENDPOINT` | `GOSS_ENDPOINT` | `/healthz` |
| `serve` | `--tls-cert` | `SYVER_TLS_CERT` | none | unset |
| `serve` | `--tls-key` | `SYVER_TLS_KEY` | none | unset |
| `serve` | `--max-concurrent` | `SYVER_MAX_CONCURRENT` | `GOSS_MAX_CONCURRENT` | `50` |
| `serve` | `--discover` | `SYVER_DISCOVER` | `GOSS_DISCOVER` | unset |
| `serve` | `--host-id` | `SYVER_HOST_ID` | none | worked out from the machine, see [Host identity](host-identity.md) |
| `serve` | `--label` | `SYVER_LABELS` | none | unset |
| `render` | `--debug`, `-d` | none | none | `false` |
| `render` | `--discover` | `SYVER_DISCOVER` | `GOSS_DISCOVER` | unset |
| `render` | `--no-discover` | none | none | `false` |
| `autoadd` | (no options of its own) | | | |
| `add` | `--exclude-attr` | none | none | unset |
| `add addr` | `--timeout` | none | none | `500ms` |
| `add command` | `--timeout` | none | none | `10s` |
| `add dns` | `--timeout` | none | none | `500ms` |
| `add dns` | `--server` | none | none | unset |
| `add http` | `--insecure`, `-k` | none | none | `false` |
| `add http` | `--no-follow-redirects`, `-r` | none | none | `false` |
| `add http` | `--timeout` | none | none | `5s` |
| `add http` | `--username`, `-u` | none | none | unset |
| `add http` | `--password`, `-p` | none | none | unset |
| `add http` | `--proxy`, `-x` | none | none | unset |
| `add mount` | `--timeout` | none | none | `1s` |
| `add pkg-baseline` | `--versions` | none | none | unset (names only) |
| `add pkg-baseline` | `--ignore` | none | none | unset |
| `add pkg-baseline` | `--allow` | none | none | unset |

The other `add` resource types take no options of their own. Each command's
`--help` prints the same information for the binary in front of you, for
example `syver serve --help`.
