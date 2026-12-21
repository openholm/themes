# Docker-only toolchain: the host needs only Docker and git.
GO_IMAGE := golang:1.26.11-alpine3.23
REPO := $(notdir $(CURDIR))
ARGS ?=

# The repo alone, without a Go workspace. A workspace of several repos sets GO_MOUNTS, GO_DIR and GO_WORK in
# ../local.mk, which is not part of any repo (CONTRIBUTING.md).
GO_MOUNTS = -v $(CURDIR):/w/$(REPO)
GO_DIR = /w/$(REPO)
GO_WORK = off
-include ../local.mk

# nodynamic: the core's WebP codec never loads a system libwebp.
DOCKER_GO_FLAGS = --rm \
	$(GO_MOUNTS) \
	-v openholm-gomod:/go/pkg/mod \
	-v openholm-gocache:/root/.cache/go-build \
	-w $(GO_DIR) \
	-e CGO_ENABLED=0 \
	-e GOFLAGS=-tags=nodynamic \
	-e GOWORK=$(GO_WORK)
DOCKER_GO = docker run $(DOCKER_GO_FLAGS) $(GO_IMAGE)

.PHONY: test
# make test ARGS="-run TestX ./starter/" narrows the go test run.
test:
	$(DOCKER_GO) sh -c 'go vet ./... && go test $(if $(ARGS),$(ARGS),./...)'
