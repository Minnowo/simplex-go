# Single entry point. Everything runs in Docker; make and Docker are the
# only tools needed on the host. Tools run as the host user with the repo
# at /work and their caches in .docker-home (gitignored).

GO_IMAGE ?= golang:1.27-trixie@sha256:9e90ede802d84ae4c908cea5ebd9751386bd5c925d94e51c45b38844341e4e50
GOLANGCI_IMAGE ?= golangci/golangci-lint:v2.15.0@sha256:fbfcfd12a6f8d7f1b97b3362ca80fc2a244d46863148c73cb88e7793af96c481
# Small image with GNU grep for the ASCII check.
TOOLS_IMAGE ?= debian:trixie-slim@sha256:a29215f6a35e51e22adffa17f89e9d2ef06214e64a2bad10d765c46aea49f11f

SCHEMA := third_party/simplex-json-schema/schema/simplex-chat-api.schema.json

HOST_UID := $(shell id -u)
HOST_GID := $(shell id -g)

# No -t: a TTY turns "\n" into "\r\n" in captured output and mixes stderr
# into stdout. Only the interactive shell target uses -it.
DOCKER_RUN := docker run --rm \
	-u $(HOST_UID):$(HOST_GID) \
	-v "$(CURDIR):/work" -w /work \
	-e HOME=/work/.docker-home

GO_ENV := -e GOPATH=/work/.docker-home/go \
	-e GOCACHE=/work/.docker-home/.cache/go-build \
	-e GOFLAGS=-buildvcs=false

# The Haskell runtime library of the downloaded core in libs/; expanded
# when a recipe runs, after the libs target.
RTS_LIB = $(notdir $(wildcard libs/libHSrts-*_thr-*.so))
CGO_LDFLAGS = -L/work/libs -lsimplex /work/libs/$(RTS_LIB) -Wl,-rpath,/work/libs

# Go without cgo (generator, libs downloader) and with cgo (everything that
# links the core).
GO_PURE = $(DOCKER_RUN) $(GO_ENV) -e CGO_ENABLED=0 $(GO_IMAGE) go
GO = $(DOCKER_RUN) $(GO_ENV) -e CGO_ENABLED=1 -e CGO_LDFLAGS="$(CGO_LDFLAGS)" $(GO_IMAGE) go

.PHONY: download-tools libs generate generate-check readme-check build test test-live lint fmt-check ascii check shell clean-cache clean-libs

# Pull the prebuilt images.
download-tools:
	docker pull $(GO_IMAGE)
	docker pull $(GOLANGCI_IMAGE)
	docker pull $(TOOLS_IMAGE)

# Download the prebuilt core (about 50 MB, 250 MB unpacked) into libs/.
libs:
	mkdir -p .docker-home
	$(GO_PURE) run ./cmd/simplex-libs -dir libs

# Regenerate api/*_gen.go and api/schema_gen.json from the schema in the submodule.
generate:
	mkdir -p .docker-home
	$(GO_PURE) run ./cmd/simplex-gen -schema $(SCHEMA) -out api

# Fail if api/*_gen* is not what the generator writes now.
generate-check:
	rm -rf .docker-home/gen
	mkdir -p .docker-home/gen
	$(GO_PURE) run ./cmd/simplex-gen -schema $(SCHEMA) -out .docker-home/gen
	for f in .docker-home/gen/*_gen*; do \
		if ! cmp -s "$$f" "api/$$(basename $$f)"; then \
			echo "api/$$(basename $$f) is out of date: run make generate and commit it" >&2; \
			exit 1; \
		fi; \
	done
	for f in api/*_gen*; do \
		if [ ! -f ".docker-home/gen/$$(basename $$f)" ]; then \
			echo "$$f is not written by the generator: remove it" >&2; \
			exit 1; \
		fi; \
	done
	echo "generate: up to date"

# Build and vet everything (links the core).
build: libs
	$(GO) build ./...
	$(GO) vet ./...

# Unit tests and the tests against the real core (offline).
test: libs
	$(GO) test ./...

# Tests that connect two cores over the network (SimpleX's preset
# servers, so they need internet access).
test-live: libs
	$(GO) test -tags live -run Live -count=1 -v ./client/

# golangci-lint (it skips generated files).
lint: libs
	$(DOCKER_RUN) $(GO_ENV) -e GOLANGCI_LINT_CACHE=/work/.docker-home/.cache/golangci-lint \
		-e CGO_LDFLAGS="$(CGO_LDFLAGS)" $(GOLANGCI_IMAGE) golangci-lint run ./...

# Fail on files gofmt would change.
fmt-check:
	$(DOCKER_RUN) $(GO_IMAGE) sh -c 'out=$$(gofmt -l api client core cmd); if [ -n "$$out" ]; then echo "gofmt needed:" >&2; echo "$$out" >&2; exit 1; fi; echo "gofmt: ok"'

# Fail on non-ASCII characters in our files.
ascii:
	$(DOCKER_RUN) $(TOOLS_IMAGE) sh scripts/ascii_check.sh

# Fail if the README's example is not client/example_test.go's Example.
readme-check:
	$(DOCKER_RUN) $(TOOLS_IMAGE) bash -c 'if ! diff <(sed -n "/^func Example() {/,/^}/p" client/example_test.go) <(sed -n "/^func Example() {/,/^}/p" README.md) > /dev/null; then echo "README.md example differs from client/example_test.go" >&2; exit 1; fi; echo "readme: example up to date"'

# Everything that runs offline.
check: ascii fmt-check generate-check readme-check lint build test

# Interactive shell with Go and the core libraries.
shell: libs
	$(DOCKER_RUN) -it $(GO_ENV) -e CGO_ENABLED=1 -e CGO_LDFLAGS="$(CGO_LDFLAGS)" $(GO_IMAGE) bash

# Remove the build caches (Go module and build cache).
clean-cache:
	rm -rf .docker-home

# Remove the downloaded core.
clean-libs:
	rm -rf libs
