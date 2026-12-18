# dcsyver

dcsyver is a convenience wrapper around syver that aims to bring the simplicity of syver to compose-managed
containers. It is based on `dsyver`.

`dcgoss` is the previous name of this script and is kept as a compatibility copy,
under the [compatibility policy](https://syver.readthedocs.io/en/latest/goss-vs-syver/#compatibility-policy):
maintained, but new features arrive in `dcsyver` only. It takes the same commands, variables and spec files as
`dcsyver`; the difference is inside the container, where it stages files under
`/goss` rather than `/syver` and names the copied binary `goss`. New scripts and
documentation should use `dcsyver`.

To see it in action, watch
[Checking a Docker Compose service with dcsyver](https://krameff.com/videos/syver/dcsyver-compose.mp4),
one of the [Syver demo videos](https://krameff.com/syver.html#demos).

## Installation

`install.sh` installs `dsyver` and `dgoss` only. Download `dcsyver` (and `dcgoss` if you use it) from the release
you run, and check it against that release's signed checksum file, which lists the wrapper scripts from v0.23.0:

```bash
SYVER_VER=v0.23.0
curl -fLO "https://github.com/krameff/syver/releases/download/${SYVER_VER}/dcsyver"
# with syver_${SYVER_VER#v}_SHA256SUMS verified as in the installation docs:
sha256sum --ignore-missing -c syver_${SYVER_VER#v}_SHA256SUMS
chmod 0755 dcsyver
```

When you upgrade Syver, replace your copy of `dcsyver` and `dcgoss` too.

## Usage

`dcsyver [run|edit] <docker_run_params>` (or `dcgoss [run|edit] <docker_run_params>`, the compat shim)

### Run

Run is used to validate a docker container defined in a Compose file (`compose.yaml`, `compose.yml`,
`docker-compose.yaml`, or `docker-compose.yml`). It expects both a Compose file and a spec file to exist
in the directory it was invoked from: the first of `syver.yaml`, `syver.yml`,
`goss.yaml` and `goss.yml`, or the file named by `GOSS_FILE`.

The spec file is validated in place and rendered once, as under `dsyver`: template text inside a var value, a file
read with `readFile` or an environment value is checked as literal text.

If a wait file exists in the current directory (`./syver_wait.yaml` or `./goss_wait.yaml`,
or their `.yml` forms), syver regularly checks whether the conditions in it are met.
Only then does it start the actual check with the spec file. This is used, for example, to wait
until a certain port is open before executing the tests.

Container configuration is used from the compose file, for example:

**run:**

`docker compose up db`

(the legacy v1 `docker-compose up db` still works as a fallback if that binary is installed and no v2
`docker compose` plugin is found; the `COMPOSE_BIN` environment variable can also force a specific compose
binary explicitly)

**test:**

`dcgoss run db`

`dcgoss run` will do the following:

* Start the container as defined in the Compose file
* Stream the containers log output into the container as `/syver/docker_output.log`
    * This allows writing tests or waits against the docker output
* (optional) Run syver with `$GOSS_WAIT_OPTS` if a wait file exists in `GOSS_FILES_PATH`: the first of
  `syver_wait.yaml`, `syver_wait.yml`, `goss_wait.yaml` and `goss_wait.yml`
* Run syver with `$GOSS_OPTS` using the spec in `GOSS_FILES_PATH`: the first of `syver.yaml`,
  `syver.yml`, `goss.yaml` and `goss.yml`
* On exit, pass or fail, remove the service container and stop any services Compose started for it.
  Those stopped containers and the project network stay until `docker compose down`

### Edit

Edit will launch a docker container, install goss, and drop the user into an interactive shell.
Once the user quits the interactive shell, the spec and wait file are copied
back to the files they were read from, so edits to a `syver.yaml` land in
`syver.yaml`. On a new project, the `syver.yaml` that `syver add` creates is
copied out under that name, into `GOSS_FILES_PATH`.
This allows the user to leverage the `goss add|autoadd` commands to write tests as they would on a regular machine.

**Example:**

`dcgoss edit db`

### Environment vars and defaults

The following environment variables can be set to change the behavior of dcgoss.

Every `GOSS_*` variable below also has a `SYVER_*` twin — `SYVER_FILES_PATH`,
`SYVER_OPTS`, and so on. The `SYVER_*` name wins when it is set to a non-empty
value; otherwise the `GOSS_*` name is used, so existing setups keep working
unchanged. An exported-but-empty `SYVER_*` is treated as unset and never
shadows a real `GOSS_*`. This matches the dual-prefix scheme the `syver`
binary itself uses for its own environment variables.

#### DEBUG

Enables debug output of `dcgoss`.

When running in debug mode, the tmp dir with the container output will not be cleaned up.

**Default:** empty

**Example:**

`DEBUG=true dcgoss edit db`

#### GOSS_PATH

Location of the syver (or legacy goss) binary to use.

**Default:** `$(which syver)`, falls back to `$(which goss)`

#### GOSS_OPTS

Options to use for the goss test run.

**Default:** `--color --format documentation`

Each run starts a new container, which gets a new host name, so the `host` block
of `json`, `structured` and `junit` output usually names a new host each time. To keep
one id across runs, put `--host-id <name>` in `SYVER_OPTS`, for example
`SYVER_OPTS="--host-id web-01 --format json"`. See
[Host identity](https://syver.readthedocs.io/en/latest/host-identity/#containers).

#### GOSS_WAIT_OPTS

Options to use for the goss wait run, when `./goss_wait.yaml` exists. (Default: `-r 30s -s 1s > /dev/null`)

#### GOSS_SLEEP

Time to sleep after running container (and optionally `goss_wait.yaml`) and before running tests.

**Default:** `0.2`

#### GOSS_FILES_PATH

Location of the goss yaml files.

**Default:** `.`

**Example:**

`GOSS_FILES_PATH=db dcgoss edit db`

#### GOSS_FILE

Allows to specify a differing name for `goss.yaml`. Useful when the same image is started for different configurations.

**Example:**

`GOSS_FILE=goss_config1.yaml dcgoss run db`

#### GOSS_VARS

The name of the variables file relative to `GOSS_FILES_PATH` to copy into the
docker container and use for valiation (i.e. `dcgoss run`) and copy out of the
docker container when writing tests (i.e. `dcgoss edit`). If set, the
`--vars` flag is passed to `goss validate` commands inside the container.
If unset (or empty), the `--vars` flag is omitted, which is the normal behavior.

**Default:** `''`

#### GOSS_FILES_STRATEGY

Strategy used for copying goss files into the docker container.
If set to `'mount'` a volume with goss files is mounted and log output is streamed into the container as
`/syver/docker_output.log` file.
Other strategy is `'cp'` which uses `'docker cp'` command to copy goss files into docker container.
With the `'cp'` strategy you lose the ability to write tests or waits against the docker output.
The `'cp'` strategy is required especially when docker daemon is not on the local machine.

**Default:** `'mount'`

## Debugging test runs

When debugging test execution its beneficual to set both `DEBUG=true` and `GOSS_WAIT_OPTS=-r 60s -s 5s`
(without the redirect to `/dev/null`).

**Example:**

`DEBUG=true GOSS_FILES_PATH=db GOSS_WAIT_OPTS="-r 60s -s 5s" dcgoss run db`
