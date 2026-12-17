# Syver container image

This page is about the image syver **publishes**, for running syver inside your
own image. To TEST an image you have built, see
[testing container images](containers/testing-images.md), which walks through
`dsyver`.

## Dockerfiles

* [latest](https://github.com/krameff/syver/blob/main/Dockerfile)

Release images are published to GitHub Container Registry as
`ghcr.io/<owner>/syver` (for example `ghcr.io/krameff/syver:latest` on tagged
releases, or `ghcr.io/<your-fork-owner>/syver:main` for branch builds).

## Using the base image

This is a simple alpine image with Syver preinstalled on it.
Can be used as a base image for your projects to allow for easy health checking.

### Mount example

Create the container

```sh
docker run --name syver ghcr.io/krameff/syver syver
```

Create your container and mount syver

```sh
docker run --rm -it --volumes-from syver --name weby nginx
```

Run syver inside your container

```sh
docker exec weby syver autoadd nginx
```

### HEALTHCHECK example

```dockerfile
FROM ghcr.io/krameff/syver:latest

COPY syver/ /syver/
HEALTHCHECK --interval=1s --timeout=6s CMD syver -g /syver/syver.yaml validate

# your stuff..
```

### Startup delay example

```dockerfile
FROM ghcr.io/krameff/syver:latest

COPY syver/ /syver/

# Alternatively, the -r option can be set
# using the SYVER_RETRY_TIMEOUT env variable (GOSS_RETRY_TIMEOUT also works)
CMD syver -g /syver/syver.yaml validate -r 5m && exec real_comand..
```

## Host identity in containers

`json`, `structured` and `junit` output carry a `host` block naming the host
the results came from (see [Host identity](host-identity.md)). In a container
that id is usually the container's host name, which Docker makes up anew for
every `docker run`, so each run looks like a new host. The firmware's system
UUID is never read in a container, and an image that has a machine-id baked in
gives every container made from it the same id. Set the id you want with
`SYVER_HOST_ID`, as in
`docker run --rm -i -e SYVER_HOST_ID=web-01 ghcr.io/krameff/syver:latest syver -g - validate -f json < syver.yaml`.
The output then has `"id": "web-01"` and `"id-source": "override"`.
[Clones, images and containers](host-identity.md#clones-images-and-containers)
covers images with a machine-id and the `dsyver`, `dcsyver` and `ksyver`
wrappers.

## FIPS 140-3

The image carries the ordinary binary, not a `-fips` one, and there is no FIPS
image. FIPS 140-3 mode can still be turned on for a run with `GODEBUG`; the
binary then uses the Go standard library's own copy of the module, not a
validated module version:

<!-- example: e2e:fips-container -->
```console
$ docker run --rm -e GODEBUG=fips140=on ghcr.io/krameff/syver:latest syver --version
syver version 0.24.0
Krameff Solutions Ltd
fips140: mode=on module=none
```

For the validated module in a container, copy a `-fips` binary into your own
image; see [FIPS 140-3](fips.md#which-binary-to-use).
