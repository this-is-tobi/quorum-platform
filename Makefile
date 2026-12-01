# How this repository is built, checked and released.
#
# `make help` lists every target with its description. The listing is read out
# of this file, so it cannot drift from what is actually here the way a
# hand-maintained one does.
#
# Run the targets through the toolchain mise.toml pins, `mise exec -- make ci`,
# or with the same Go and Bun on your PATH: the machine's own may be older than
# the one the pipeline builds with.

.DEFAULT_GOAL := help

# ---------------------------------------------------------------------------
# Knobs
# ---------------------------------------------------------------------------

# Local build output, never committed.
BUILDDIR ?= bin

# `--tags` without `--always`: with no tag in reach this fails and the version
# stays `dev`, which is the honest answer for a build off a branch. Only the
# image stamps a commit as well (the Dockerfile's COMMIT, from cd.yml): a build
# off a clone says what it is and leaves the commit to the clone's own history.
VERSION ?= $(shell git describe --tags --dirty 2>/dev/null || echo dev)

# The release flags on the ordinary build, because the ordinary build is what
# people run and what the image ships. -w drops DWARF and -s the symbol table;
# a panic still prints a full stack trace, which comes from pclntab, which
# stays. -trimpath keeps the build machine's directory layout out of the
# artifact. CGO is off as it is in the image: a binary that links nothing
# dynamically runs in the distroless static base. One `-ldflags` holding every
# flag, since `go build` keeps the last `-ldflags` and discards the rest.
GOBUILD := CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=$(VERSION)"

# The trees that hold Go.
FMT_PATHS := ./cmd ./internal

# The suite as every machine runs it: the race detector, a shuffled order, no
# cached results, and at most two packages at once, so a laptop stays usable
# while it runs.
TEST_FLAGS := -race -shuffle=on -count=1 -p 2

# The linter, at the version CI's reusable lint workflow is told to install
# (GOLANGCI_LINT_VERSION in ci.yml), so a finding here is a finding there and
# neither is a surprise about the tool's version. Installed under .tools on
# first use rather than run through `go run`: `make lint` also lints the tree
# as linux, and `go run` under GOOS=linux cross-builds the linter itself into
# a binary this machine cannot execute. Override GOLANGCI with a path to use
# another build.
# renovate: datasource=go depName=github.com/golangci/golangci-lint/v2
GOLANGCI_VERSION := v2.15.0
TOOLS := $(CURDIR)/.tools
GOLANGCI ?= $(TOOLS)/golangci-lint-$(GOLANGCI_VERSION)

# Colours, unless the caller said not to. NO_COLOR is the convention, and
# `make help | tee NOTES` should not paste escape codes into somebody's notes.
ifdef NO_COLOR
CYAN  :=
BOLD  :=
RESET :=
else
CYAN  := \033[36m
BOLD  := \033[1m
RESET := \033[0m
endif

##@ General

help: ## Print this help
	@awk 'BEGIN {FS = ":.*##"} \
		/^##@/ { printf "\n$(BOLD)%s$(RESET)\n", substr($$0, 5); next } \
		/^[a-zA-Z0-9_-]+:.*##/ { printf "  $(CYAN)%-20s$(RESET) %s\n", $$1, $$2 }' \
		$(MAKEFILE_LIST)
	@printf "\n$(BOLD)Notes$(RESET)\n"
	@printf "  Version this build would stamp:          %s\n\n" "$(VERSION)"

##@ Setup

setup: download ## Fetch the module's dependencies: the one command after cloning
	@printf "\nReady. $(CYAN)make build$(RESET) for $(BUILDDIR)/quorum-platform, $(CYAN)make help$(RESET) for everything else.\n"

download:
	go mod download

tidy: ## Tidy go.mod and go.sum
	go mod tidy

##@ Build

build: ## Build bin/quorum-platform
	$(GOBUILD) -o $(BUILDDIR)/quorum-platform ./cmd/quorum-platform

##@ Check

fmt: ## Format every Go file in the repository
	gofmt -w $(FMT_PATHS)

fmt-check: ## Fail if anything is unformatted; `make fmt` fixes it
	@out=$$(gofmt -l $(FMT_PATHS)); \
	if [ -n "$$out" ]; then echo "gofmt needed:"; echo "$$out" | sed 's/^/  /'; exit 1; fi

vet: ## go vet the module
	go vet ./...

$(TOOLS)/golangci-lint-%:
	GOBIN=$(TOOLS) go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$*
	mv $(TOOLS)/golangci-lint $@

# CI lints on linux and most of the work here happens on macOS. A conversion
# that one port's syscall types need and another's do not is a finding on
# exactly one of them, so the tree is linted as the host and as linux both.
lint: $(GOLANGCI) ## golangci-lint, with .golangci.yml's linters, as the host and as linux
	$(GOLANGCI) run ./...
	GOOS=linux $(GOLANGCI) run ./...

test: ## Run the tests: race detector, shuffled, uncached
	go test $(TEST_FLAGS) ./...

# Everything CI runs, so a green laptop means a green pipeline. fmt-check runs
# first: learning that a file is unformatted after the whole suite has run is
# learning it too late.
ci: fmt-check vet lint test ## Everything CI runs for the Go code
	@printf "\nci: green, every gate the pipeline runs for the Go code.\n\n"

##@ Housekeeping

clean: ## Remove build output and the coverage profile
	rm -rf $(BUILDDIR) coverage.out

.PHONY: help setup download tidy build fmt fmt-check vet lint test ci clean
