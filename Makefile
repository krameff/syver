exe = github.com/krameff/syver/cmd/syver
pkgs = ./...
cmd = syver
GO_FILES = $(shell git ls-files -- '*.go' ':!:*vendor*_test.go')
VENV := $(shell echo $${VIRTUAL_ENV-.venv})
PYTHON := $(VENV)/bin/python
DOCS_DEPS := $(VENV)/.docs.dependencies

# Every target that does not produce a file of its own name. The *-sha256
# targets write extras/*/*.sha256, not a file called e.g. dgoss-sha256, so they
# belong here too. Pattern rules (test-int-validate-%, test-int-serve-%) cannot
# be declared phony and are left out.
.PHONY: all test-short-all install test cov funcov htmlcov lint lint-cross \
	test-security-cross vet vet-cross fmt bench release build clean build-images \
	update-matcher-tests test-darwin-all test-linux-all test-windows-all \
	test-int-64 test-int-darwin-all test-int-windows-all test-int-all \
	rockylinux9 almalinux10 jammy alpine3 arch \
	dgoss-sha256 dcgoss-sha256 kgoss-sha256 dsyver-sha256 dcsyver-sha256 \
	ksyver-sha256 sbxsyver-sha256 lint-yaml lint-markdown test-discovery-e2e \
	test-depends-on-e2e test-dcsyver-e2e test-host-identity-e2e test-security \
	check pre-commit pre-push \
	docs/setup docs/serve docs fuzz

all: test-short-all test-int-all dgoss-sha256 dcgoss-sha256 kgoss-sha256 dsyver-sha256 dcsyver-sha256 ksyver-sha256 sbxsyver-sha256

test-short-all: fmt lint vet test

install: release/syver-linux-amd64
	$(info INFO: Starting build $@)
	cp release/$(cmd)-linux-amd64 $(GOPATH)/bin/syver

test:
	$(info INFO: Starting build $@)
	./ci/go-test.sh

# -count=1 for the same reason as ci/go-test.sh: a coverage profile should be
# measured fresh, not replayed from the test cache. CI does not run `cov`; it
# runs `test`, which adds -race.
cov:
	go test -count=1 -coverpkg=./... -coverprofile=c.out ./...
	# go tool cover -func ./c.out

# Explore each fuzz target for FUZZTIME. Not part of `check`: the seed corpus
# already runs with every `go test`, and a fuzz run's length is open-ended.
FUZZTIME ?= 30s
fuzz:
	for t in $$(go test -list '^Fuzz' ./internal/syver | grep '^Fuzz'); do \
		go test -run '^$$' -fuzz "^$$t$$" -fuzztime $(FUZZTIME) ./internal/syver || exit 1; \
	done

funcov:
	go test -count=1 -coverpkg=./... -coverprofile=c.out ./...
	go tool cover -func ./c.out

htmlcov:
	go test -count=1 -v -coverpkg=./... -coverprofile=c.out ./...
	go tool cover -html ./c.out

lint:
	$(info INFO: Starting build $@)
	golangci-lint run --timeout 5m $(pkgs)

# lint-cross lints the platforms the host build never compiles.
#
# golangci-lint resolves per-GOOS, exactly as go vet does, so a plain `make lint`
# on Linux has never looked at a *_windows.go or *_darwin.go file. vet-cross
# covered vet for those platforms; nothing covered LINT. Two dead functions sat in
# system/file.go for that reason until 2026-09-21 -- unreachable from Windows and
# invisible to every gate.
#
# Kept as its own target rather than folded into `lint`: it is three full runs, and
# CI applies it on pushes to devel and main and on the release gate rather than on
# every pull request.
lint-cross: lint
	$(info INFO: Starting build $@)
	GOOS=windows GOARCH=amd64 golangci-lint run --timeout 5m $(pkgs)
	GOOS=darwin GOARCH=amd64 golangci-lint run --timeout 5m $(pkgs)

# test-security-cross adds the same platforms to the vulnerability scan. See
# SYVER_SCAN_GOOS in ci/security-scan.sh for why it is opt-in.
test-security-cross:
	$(info INFO: Starting $@)
	SYVER_SCAN_GOOS="windows darwin" ./ci/security-scan.sh

vet:
	$(info INFO: Starting build $@)
	go vet $(pkgs)

# vet-cross catches build-tag-gated signature drift that host-only `vet`
# cannot see -- e.g. system/file_windows.go, system/registry_windows.go,
# system/service_windows.go. windows/amd64 is the only Windows target syver
# actually ships (.goreleaser.yaml ignores windows/arm64 and windows/s390x),
# so one Windows GOARCH is the right coverage, not three. Both GOOS values already vet clean at zero cost --
# this is regression insurance, not new work. See FEAT-010 Task 8.
.PHONY: vet-cross
vet-cross:
	$(info INFO: Starting build $@)
	GOOS=windows GOARCH=amd64 go vet $(pkgs)
	GOOS=darwin GOARCH=amd64 go vet $(pkgs)

fmt:
	$(info INFO: Starting build $@)
	./ci/go-fmt.sh

bench:
	$(info INFO: Starting build $@)
	go test -run '^$$' -bench=. ./...

test-int-validate-%: release/syver-%
	$(info INFO: Starting build $@)
	./integration-tests/run-validate-tests.sh $*

test-int-serve-%: release/syver-%
	$(info INFO: Starting build $@)
	./integration-tests/run-serve-tests.sh $*

release/syver-%: $(GO_FILES)
	./ci/release-build.sh -p $* -v $(or $(RELEASE_TAG),$(shell ./ci/version.sh 2>/dev/null),0.0.0)

# The system package's tests as one static linux/amd64 binary, so the
# integration images can run the package version comparer's vectors against
# their own rpm, dpkg, apk or vercmp (integration-tests/test.sh).
release/system-vercmp.test: $(GO_FILES)
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go test -c -o $@ ./system

release:
	$(MAKE) clean
	$(MAKE) build

build: release/syver-darwin-amd64 release/syver-darwin-arm64 release/syver-linux-amd64 release/syver-linux-arm64 release/syver-linux-s390x release/syver-linux-ppc64le release/syver-windows-amd64

# c.out is the coverage profile written by ci/go-test.sh (via `make test`) and by
# the cov/funcov/htmlcov targets. c.out.tmp is that script's sed intermediate,
# normally renamed away already. Both are gitignored; removed here so `clean`
# actually leaves a clean tree.
clean:
	$(info INFO: Starting build $@)
	rm -rf ./release
	rm -rf ./dist
	rm -rf ./site
	rm -rf ${VENV}
	rm -f ./c.out ./c.out.tmp

build-images:
	$(info INFO: Starting build $@)
	development/build_images.sh

# Update the matcher test golden files
update-matcher-tests:
	go test -v -run '^TestMatchers' ./internal/syver -update

test-darwin-all: test-short-all test-int-darwin-all
# linux _does_ have the docker-style testing, but does _not_ currently have the same style integration tests darwin+windows do, _because_ of the docker-style testing.
test-linux-all: test-short-all test-int-64
test-windows-all: test-short-all test-int-windows-all

test-int-64: rockylinux9 almalinux10 jammy alpine3 arch test-int-serve-linux-amd64
test-int-darwin-all: test-int-validate-darwin-amd64 test-int-serve-darwin-amd64 test-int-validate-darwin-arm64 test-int-serve-darwin-arm64
test-int-windows-all: test-int-validate-windows-amd64 test-int-serve-windows-amd64
test-int-all: test-int-64

.PHONY: rockylinux9
rockylinux9: release/syver-linux-amd64 release/system-vercmp.test
	$(info INFO: Starting build $@)
	cd integration-tests/ && ./test.sh rockylinux9 amd64
.PHONY: almalinux10
almalinux10: release/syver-linux-amd64 release/system-vercmp.test
	$(info INFO: Starting build $@)
	cd integration-tests/ && ./test.sh almalinux10 amd64
.PHONY: jammy
jammy: release/syver-linux-amd64 release/system-vercmp.test
	$(info INFO: Starting build $@)
	cd integration-tests/ && ./test.sh jammy amd64
.PHONY: alpine3
alpine3: release/syver-linux-amd64 release/system-vercmp.test
	$(info INFO: Starting build $@)
	cd integration-tests/ && ./test.sh alpine3 amd64
.PHONY: arch
arch: release/syver-linux-amd64 release/system-vercmp.test
	$(info INFO: Starting build $@)
	cd integration-tests/ && ./test.sh arch amd64

dgoss-sha256:
	cd extras/dsyver/ && sha256sum dgoss > dgoss.sha256

dcgoss-sha256:
	cd extras/dcsyver/ && sha256sum dcgoss > dcgoss.sha256

kgoss-sha256:
	cd extras/ksyver/ && sha256sum kgoss > kgoss.sha256

dsyver-sha256:
	cd extras/dsyver/ && sha256sum dsyver > dsyver.sha256

dcsyver-sha256:
	cd extras/dcsyver/ && sha256sum dcsyver > dcsyver.sha256

ksyver-sha256:
	cd extras/ksyver/ && sha256sum ksyver > ksyver.sha256

sbxsyver-sha256:
	cd extras/sbxsyver/ && sha256sum sbxsyver > sbxsyver.sha256

.PHONY: lint-yaml
lint-yaml:
	$(info INFO: Starting $@)
	yamllint -c .yamllint .

.PHONY: lint-markdown
lint-markdown:
	$(info INFO: Starting $@)
	./ci/lint-markdown.sh

.PHONY: test-discovery-e2e
test-discovery-e2e:
	$(info INFO: Starting $@)
	./ci/discovery-e2e.sh

.PHONY: test-depends-on-e2e
test-depends-on-e2e:
	$(info INFO: Starting $@)
	./ci/depends-on-e2e.sh

.PHONY: test-dcsyver-e2e
# Deliberately NOT in `check` or `pre-push`: it needs a compose provider, which
# not every dev machine has. It skips cleanly without one -- and note a skip
# exits 0 but is NOT a pass. CI runs it via .github/workflows/dcsyver-tests.yaml.
test-dcsyver-e2e:
	$(info INFO: Starting $@)
	./ci/dcsyver-e2e.sh

.PHONY: test-host-identity-e2e
# Runs every `<!-- example: e2e:NAME -->` block of the host identity docs against
# a binary built from this tree. Not in `check`: it needs Docker (it prints a
# SKIP line and exits 0 without, which is not a pass) and network for a package
# install and the 0.23.0 release download; host-gate.sh runs it and requires its
# ok line.
test-host-identity-e2e:
	$(info INFO: Starting $@)
	./ci/host-identity-e2e.sh

.PHONY: test-fips-e2e
# Runs every `<!-- example: e2e:fips-* -->` block in the docs against an
# ordinary and a -fips binary built from this tree. Not in `check`: it needs
# network (a release download and the Go module proxy) and Docker for one
# example, which it skips without; host-gate.sh runs it and requires its ok line.
test-fips-e2e:
	$(info INFO: Starting $@)
	./ci/fips-e2e.sh

.PHONY: test-security
test-security:
	$(info INFO: Starting $@)
	./ci/security-scan.sh

.PHONY: lint-cross test-security-cross

.PHONY: check
# vet runs the host build; vet-cross adds the windows and darwin builds the
# host never compiles. Both are needed: vet-cross alone never vets the host.
check: test test-discovery-e2e test-depends-on-e2e lint-markdown test-security vet vet-cross
	$(info INFO: Starting $@)

# Fast checks to run before every commit: formatting, vet, unit tests.
.PHONY: pre-commit
pre-commit: fmt vet
	$(info INFO: Starting $@)
	go test -count=1 ./...

# Full local bundle to run before pushing / opening a PR: adds lint and the
# same E2E + security checks CI runs in its coverage job.
.PHONY: pre-push
pre-push: fmt vet lint check
	$(info INFO: Starting $@)

$(PYTHON):
	$(info Creating virtualenv in $(VENV))
	@python -m venv $(VENV)

$(DOCS_DEPS): $(PYTHON) docs/requirements.txt
	$(info Installing dependencies)
	@pip install --upgrade pip
	@pip install --requirement docs/requirements.txt
	@touch $(DOCS_DEPS)

docs/setup: $(DOCS_DEPS)

docs/serve: docs/setup
	$(info Running documentation live development server)
	@mkdocs serve --strict

.PHONY: docs
docs: docs/setup
	$(info Building documentation)
	@mkdocs build --strict
