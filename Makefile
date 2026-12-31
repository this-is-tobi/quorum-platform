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

# The trees that hold Go. Never ./..., which reaches into web/node_modules: a
# package there that ships a Go file (flatted does) is not this module's to test,
# vet or lint. ./test holds the kind test alone, whose files are built under the tag
# e2e: it is formatted, vetted and linted with the tag, and `make test` never builds it.
# Every build tag of the tree is vetted below and linted by .golangci.yml's
# run.build-tags, and a test holds both to the tree's tags.
FMT_PATHS := ./cmd ./internal ./test
GOPKGS := ./cmd/... ./internal/...

# The web app, which Vite builds into the Go package that embeds it.
WEBDIR := web

# The suite as every machine runs it: the race detector, a shuffled order, no
# cached results, and at most two packages at once, so a laptop stays usable
# while it runs. `make check` and `make ci`, which are given the whole machine, ask
# for four.
TEST_PACKAGES ?= 2
TEST_FLAGS := -race -shuffle=on -count=1 -p $(TEST_PACKAGES)

# What `make test-perf` runs: the timing and size tests, which are built only without the race detector (the
# build tag !race) and are named here, as a pattern of the test names, so that they run with nothing else. They run
# verbose (-v) so that CI's log shows each call's median and 95th percentile, not only whether it passed.
PERF_TESTS := TestIngestOfRunCSize|TestSubmitOfRunCSize|TestStatsAnswerWithinTheirBounds|TestAuditedActsWithinTheirBoundUnderContention|TestTheSARIFStaysWithinGitHubsBounds|TestTheSARIFStaysWithinThePlatformsMemory
PERF_PKGS := ./internal/audit/ ./internal/exports/ ./internal/ingest/ ./internal/rules/ ./internal/stats/ ./internal/tokens/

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

# The queries' typed Go is generated from the SQL by sqlc, run through `go run`
# at this pin: a tool the catalog runs, never linked into the binary.
# renovate: datasource=go depName=github.com/sqlc-dev/sqlc
SQLC_VERSION := v1.31.1
SQLC := go run github.com/sqlc-dev/sqlc/cmd/sqlc@$(SQLC_VERSION)

# helm-docs, built the same way: from source, at the release CI's lint-helm and update-helm-chart
# workflows build it at, so the README `make chart-docs` writes is the one CI compares against. `go
# install` verifies the module against the Go checksum database and needs no Docker daemon. The
# README's footer names the version, and a bare `go install` leaves that stamp empty, so the build
# carries the -X main.version the upstream release does, or every regeneration would drop it.
# renovate: datasource=go depName=github.com/norwoodj/helm-docs
HELM_DOCS_VERSION := v1.14.2
HELM_DOCS ?= $(TOOLS)/helm-docs-$(HELM_DOCS_VERSION)

# The chart, and the image `make image` builds. Helm is the one on the PATH: Helm 4, which CI's
# workflows install, and which mise.toml does not pin.
CHART_DIR := charts/quorum-platform
IMAGE ?= quorum-platform:dev

# The kind test: a cluster of its own, whose name is no other kind cluster's, with a kubeconfig of its own beside
# the tools, so that the default kubeconfig, which may name real clusters, is never read or written. Both images
# are named as CI's artifacts name them, and loaded into the node, which never pulls them.
E2E_CLUSTER := quorum-platform-e2e
E2E_KUBECONFIG := $(TOOLS)/e2e-kind.kubeconfig
E2E_LOGS := $(TOOLS)/e2e-kind-logs
E2E_TAG := e2e
E2E_PLATFORM_IMAGE := ghcr.io/this-is-tobi/quorum-platform:$(E2E_TAG)
E2E_PROVIDER_IMAGE := ghcr.io/this-is-tobi/quorum-platform-oidc-test-provider:$(E2E_TAG)

# The test database (compose.test.yaml): PostgreSQL on the loopback alone, whose
# superuser only creates roles and databases. Its password is the same throwaway
# word as every other role's there, and the browser suite reads it from a file,
# as the platform reads any password.
TEST_DB_PORT := 55432
TEST_DB_PASSWORD := quorum-platform-test
TEST_DB_PASSWORD_FILE := $(TOOLS)/test-db.password
TEST_DB_URL := postgres://postgres:$(TEST_DB_PASSWORD)@127.0.0.1:$(TEST_DB_PORT)/postgres?sslmode=disable
# The database the browser suite's servers use, and the owner that migrates it.
E2E_DB ?= quorum_platform_e2e
E2E_DB_URL = postgres://quorum_platform@127.0.0.1:$(TEST_DB_PORT)/$(E2E_DB)?sslmode=disable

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

# The app comes first: the binary embeds what `make web` wrote, and one built
# before it answers the app's shell with 503.
build: web ## Build bin/quorum-platform (web app included) and bin/quorum-runner
	$(GOBUILD) -o $(BUILDDIR)/quorum-platform ./cmd/quorum-platform
	$(GOBUILD) -o $(BUILDDIR)/quorum-runner ./cmd/quorum-runner

# With nothing but a database set, serve is the single-machine mode: the
# loopback, a one-time code for the sign-in. Every setting is an environment
# variable, which `make run` passes through.
run: ## Serve on 127.0.0.1:8080 with the defaults, or with the QUORUM_PLATFORM_* variables set
	go run ./cmd/quorum-platform serve

##@ Image and chart

# The image for this machine's architecture, from the Dockerfile CI builds and a release publishes.
# What it says it is built from, `docker run --rm $(IMAGE) version` reports.
image: ## Build the image for this machine's architecture, as IMAGE (quorum-platform:dev)
	docker build --build-arg VERSION=$(VERSION) --build-arg COMMIT=$$(git rev-parse --short HEAD 2>/dev/null || true) -t $(IMAGE) .

$(TOOLS)/helm-docs-%:
	GOBIN=$(TOOLS) go install -trimpath -ldflags "-s -w -X main.version=$(patsubst v%,%,$*)" \
	  github.com/norwoodj/helm-docs/cmd/helm-docs@$*
	mv $(TOOLS)/helm-docs $@

# The CloudNativePG chart is Chart.lock's, fetched into $(CHART_DIR)/charts, which git ignores. An archive's name says
# its version: the dependency is fetched unless the one archive there is of the version Chart.lock names. helm then
# deletes the others itself, once it has the new one, so that none is left to be read beside it.
chart-deps: ## Fetch the chart's dependency, as Chart.lock pins it, unless that version is there (network)
	@want=$(CHART_DIR)/charts/cluster-$$(awk '$$1 == "version:" { print $$2 }' $(CHART_DIR)/Chart.lock).tgz; \
	[ "$$(ls $(CHART_DIR)/charts/cluster-*.tgz 2>/dev/null)" = "$$want" ] || helm dependency build $(CHART_DIR)

chart-lint: chart-deps ## Lint the chart with its test values, and render it
	helm lint --strict $(CHART_DIR) --values $(CHART_DIR)/ci/test-values.yaml
	helm template quorum-platform $(CHART_DIR) --namespace quorum-test --values $(CHART_DIR)/ci/test-values.yaml >/dev/null

# The README is the chart's values, as helm-docs reads them: `git diff --exit-code` after it is what CI's lint-chart job asks.
chart-docs: $(HELM_DOCS) ## Regenerate the chart's README from values.yaml
	$(HELM_DOCS) --chart-search-root charts

# The chart's tests render it with the helm on the PATH (build tag chart); `make test` needs no Helm.
chart-test: chart-deps ## Render the chart and test what it renders: pods, Secrets, probes, TLS, refusals
	go test -tags chart -count=1 -shuffle=on ./internal/repo/

# The chart on a kind cluster, as CI's test-kind job runs it: the images are built and loaded, ci/kind/deploy.sh
# installs the Gateway API's CRDs, the CloudNativePG operator, the test provider and the chart, and test/e2e tests
# the deployment from outside. The cluster has a name and a kubeconfig of its own, so no other cluster of this
# machine is read or changed, and it is deleted whatever the test says; a failed run saves the pods' logs first.
e2e-kind: ## Build the images, create a kind cluster of its own, deploy the chart on it, run test/e2e and delete the cluster
	$(MAKE) --no-print-directory image IMAGE=$(E2E_PLATFORM_IMAGE)
	docker build --target oidc-test-provider -t $(E2E_PROVIDER_IMAGE) .
	@umask 077; mkdir -p $(TOOLS); \
	export KUBECONFIG='$(E2E_KUBECONFIG)'; \
	cleanup() { kind delete cluster --name $(E2E_CLUSTER) --kubeconfig "$$KUBECONFIG" >/dev/null 2>&1; rm -f "$$KUBECONFIG"; }; \
	trap cleanup EXIT; trap 'exit 130' INT TERM; \
	cleanup; \
	status=0; \
	{ kind create cluster --name $(E2E_CLUSTER) --kubeconfig "$$KUBECONFIG" --config ci/kind/kind-config.yaml --wait 120s \
	  && kind load docker-image --name $(E2E_CLUSTER) $(E2E_PLATFORM_IMAGE) $(E2E_PROVIDER_IMAGE) \
	  && E2E_PLATFORM_TAG=$(E2E_TAG) E2E_PROVIDER_IMAGE=$(E2E_PROVIDER_IMAGE) ci/kind/deploy.sh \
	  && $(MAKE) --no-print-directory e2e-kind-test; } || status=$$?; \
	if [ $$status -ne 0 ]; then ci/kind/logs.sh $(E2E_LOGS) || true; fi; \
	exit $$status

# test/e2e against the cluster the current kubectl context names, which the test and the script refuse unless it is
# a kind cluster's. The probe pods' image is the one ci/kind/versions.env pins.
e2e-kind-test: ## Run test/e2e against the kind cluster kubectl's current context names
	set -a; . ci/kind/versions.env; set +a; \
	E2E_PROBE_IMAGE="$$PROBE_IMAGE" go test -tags e2e -count=1 -p 1 -timeout 20m -v ./test/e2e/

##@ One machine

# The three passwords are made when they are absent and never again, since a new password beside the old
# volume is a database that refuses the platform. Compose reads them as secret files; none is printed.
compose-secrets: ## Make the three database passwords in compose/secrets, when they are absent
	sh compose/make-secrets.sh compose/secrets

# In the foreground, so that the console shows the sign-in code; compose-down from another terminal ends it.
compose-up: compose-secrets ## Build the image, start PostgreSQL, migrate, and serve on http://localhost:8080 (the console prints the sign-in code)
	docker compose up --build

# What stays is what holds the data and its passwords, which go together: the one command that removes
# both is in docs/10-getting-started/10-try-it-on-one-machine.md.
compose-down: ## Stop and remove the containers; the database's volume and compose/secrets stay
	docker compose down --remove-orphans

# Under a project name of its own, so that it never touches the stack compose-up starts; CI's test-compose runs it.
# The check submits a result from a terminal, as a person on one machine does, so it needs a quorum-runner. The job runs
# this target with nothing set up, so the runner alone is built here (`build` also builds the web app, which the image builds
# for itself), and GOTOOLCHAIN=auto fetches the Go that go.mod names, as the other jobs' commands do. It is built into a
# directory of its own: `make check` runs this beside e2e-web-parts, whose `build` writes $(BUILDDIR)/quorum-runner.
compose-check: ## Build and start the Compose stack under its own name, sign the local admin in, submit a result from a terminal, and stop it
	GOTOOLCHAIN=auto $(GOBUILD) -o $(BUILDDIR)/compose-check/quorum-runner ./cmd/quorum-runner
	sh ci/compose/check.sh

exports-check: ## Fetch the newest quorum release the platform reads, verify its attestation and have it read a project's cases
	sh ci/exports/bench.sh

##@ Generate

OPENAPI := api/openapi.json
# The web app's types of the document, relative to $(WEBDIR).
SCHEMA := src/types/api.d.ts

# The document is written beside its place and moved in only when the command
# succeeded, so a failed run never leaves the committed file half written.
generate: web-install ## Regenerate what is committed from the code: sqlc's queries, api/openapi.json and the web app's types
	@$(SQLC) generate
	@echo "wrote internal/store/db"
	@go run ./cmd/quorum-platform openapi > $(OPENAPI).tmp && mv $(OPENAPI).tmp $(OPENAPI) \
		|| { rm -f $(OPENAPI).tmp; exit 1; }
	@echo "wrote $(OPENAPI)"
	@cd $(WEBDIR) && bun run --silent generate
	@echo "wrote $(WEBDIR)/$(SCHEMA)"

# The half of generate-check that needs Go alone, so that CI's test job, which has
# Go and no Bun, runs it before the suite: nothing else there compares the queries'
# Go with the SQL it is generated from.
sqlc-check: ## Fail if internal/store/db differs from the SQL sqlc generates it from
	@$(SQLC) diff || { echo "internal/store/db differs from the SQL, or sqlc did not run: run make generate, which says which"; exit 1; }

generate-check: web-install sqlc-check ## Fail if what `make generate` writes differs from what is committed
	@go run ./cmd/quorum-platform openapi | diff -u $(OPENAPI) - \
		|| { echo "$(OPENAPI) differs from the code: run make generate"; exit 1; }
	@cd $(WEBDIR) && bunx openapi-typescript ../$(OPENAPI) 2>/dev/null | diff -u $(SCHEMA) - \
		|| { echo "$(WEBDIR)/$(SCHEMA) differs from $(OPENAPI): run make generate"; exit 1; }

# A quorum release's contracts, vendored by digest: the three files the platform reads and the
# manifest's entry for the release, written only once each file matches the release's SHA256SUMS.
# The sums come from the same release, so they catch a damaged download and not a swapped one: run
# `gh attestation verify <file> --repo this-is-tobi/quorum` on the files before they are committed.
# VERSION here is quorum's, not this repository's, so it must be given on the command line.
vendor-quorum: ## Vendor a quorum release's contracts: make vendor-quorum VERSION=0.18.0
	@if [ "$(origin VERSION)" = "file" ] || [ "$(origin VERSION)" = "default" ]; then \
		echo "usage: make vendor-quorum VERSION=<the quorum release>, such as 0.18.0"; exit 2; fi
	go run ./internal/contracts/cmd/vendor-quorum --version $(VERSION)

##@ Web app

# The lockfile is the source of truth: an install that would change it fails.
web-install:
	cd $(WEBDIR) && bun install --frozen-lockfile

web: web-install ## Build the web app into internal/web/dist/app, which the binary embeds
	cd $(WEBDIR) && bun run build

# Bun's linter on the ESLint configuration, vue-tsc and knip run side by side, each to its end, so that one run says
# what each of them finds. In a shell an editor opened, the lint preset turns rules into warnings or off, the one against
# a leftover `.only` among them, unless CI is set: with it, the configuration says here what it says in CI.
web-lint: web-install ## Lint the web app with Bun's linter, vue-tsc and knip, side by side
	cd $(WEBDIR) && CI=true bun run --parallel --no-exit-on-error lint compile knip

web-test: web-install ## Run the web app's unit tests
	cd $(WEBDIR) && bun run test

# Chromium, Firefox and WebKit, as CI runs them. CI adds --with-deps for the
# system libraries a runner lacks; on a laptop they are there.
web-browsers: web-install ## Install the browsers the browser suite runs in
	cd $(WEBDIR) && bunx playwright install chromium firefox webkit

e2e-web: build web-install ## Run the browser suite in three browsers against bin/quorum-platform
	cd $(WEBDIR) && bun run e2e

# The same suite in parts, as CI runs it (two of them a job): each with servers, ports and a database of its own on the
# one test database server, and holding the tests web/e2e/part.sh deals it. A part writes to
# web/test-results/<part>.log, which is shown when it fails, and in CI whether it passes or not: the times in it are
# what the next split is worked out from. CI empties E2E_DEPS, having built and started the database itself.
E2E_PARTS ?= chromium-1-of-4 chromium-2-of-4 chromium-3-of-4 chromium-4-of-4 firefox-1-of-1 webkit-1-of-1
E2E_DEPS ?= build web-install test-db-up
e2e-web-parts: $(E2E_DEPS) ## Run the browser suite in three browsers, in parts side by side
	@cd $(WEBDIR) && mkdir -p test-results && port=18080 && running= && \
	for part in $(E2E_PARTS); do \
		QP_E2E_PART=$$(echo "$$part" | tr - _) QP_E2E_PORT=$$port \
			bash e2e/part.sh "$$part" >"test-results/$$part.log" 2>&1 & \
		running="$$running $$part:$$!"; port=$$((port + 100)); \
	done; \
	status=0; for one in $$running; do \
		part=$${one%%:*}; failed=; wait "$${one##*:}" || { failed=1; status=1; }; \
		if [ -n "$$failed$$CI" ]; then cat "test-results/$$part.log"; fi; \
		printf '%s:%s\n' "$$part" "$$(grep -E '^ +[0-9]+ (passed|failed|flaky|skipped|did not run)' "test-results/$$part.log" | tr -s '\n ' ' ')"; \
	done; exit $$status

# Run on purpose, when the dashboard's look changes, and never by CI: the two images are committed.
docs-screenshots: build ## Write the README's two screenshots of the dashboard, light and dark, from the test fixture
	cd $(WEBDIR) && QP_SCREENSHOTS=1 bunx playwright test --project=chromium screenshots.spec.ts

##@ Check

fmt: ## Format every Go file in the repository
	gofmt -w $(FMT_PATHS)

fmt-check: ## Fail if anything is unformatted; `make fmt` fixes it
	@out=$$(gofmt -l $(FMT_PATHS)); \
	if [ -n "$$out" ]; then echo "gofmt needed:"; echo "$$out" | sed 's/^/  /'; exit 1; fi

vet: ## go vet the module and the kind test, with no build tag and with every one
	go vet $(GOPKGS)
	go vet -tags chart,e2e $(GOPKGS) ./test/...

$(TOOLS)/golangci-lint-%:
	GOBIN=$(TOOLS) go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$*
	mv $(TOOLS)/golangci-lint $@

# CI lints on linux and most of the work here happens on macOS. A conversion
# that one port's syscall types need and another's do not is a finding on
# exactly one of them, so the tree is linted as the host and as linux both.
lint: $(GOLANGCI) ## golangci-lint, with .golangci.yml's linters and build tags, as the host and as linux
	$(GOLANGCI) run $(GOPKGS) ./test/...
	GOOS=linux $(GOLANGCI) run $(GOPKGS) ./test/...

# The tests that need PostgreSQL find it in QUORUM_PLATFORM_TEST_DATABASE_URL.
# With the variable set, the suite uses that server and starts none; without it,
# the suite starts the throwaway one and removes it when the tests end, whatever
# their result.
test: ## Run the tests: race detector, shuffled, uncached, on the PostgreSQL named by QUORUM_PLATFORM_TEST_DATABASE_URL, else on a throwaway one
	if [ -n "$$QUORUM_PLATFORM_TEST_DATABASE_URL" ]; then exec go test $(TEST_FLAGS) $(GOPKGS); fi; \
	$(MAKE) --no-print-directory test-db-up || exit $$?; \
	status=0; QUORUM_PLATFORM_TEST_DATABASE_URL='$(TEST_DB_URL)' go test $(TEST_FLAGS) $(GOPKGS) || status=$$?; \
	$(MAKE) --no-print-directory test-db-down; exit $$status

# The timing tests are built without the race detector, which slows what they measure by a factor that
# depends on the machine, and so are the size tests, which it only slows: `make test` builds neither. This
# runs the suite's own recipe, database included, over the packages that hold one, with the flags a
# measurement wants: no race detector, and one package at a time so that nothing else loads the machine.
test-perf: ## Run the timing and size tests, without the race detector, on the test database as make test does
	$(MAKE) --no-print-directory test TEST_FLAGS='-v -count=1 -p 1 -run "$(PERF_TESTS)"' GOPKGS='$(PERF_PKGS)'

# What CI's Go jobs compile, compiled and nothing run, for the Cache workflow to save on main: sqlc,
# the vet, and the test builds without and with the race detector. `go test -exec=true` builds each
# test binary and hands it to true, which runs nothing.
go-cache: ## Compile what CI's Go jobs compile, running nothing, to fill Go's caches
	$(SQLC) version >/dev/null
	go vet $(GOPKGS)
	go test -count=1 -exec=true $(GOPKGS)
	go test -race -count=1 -exec=true $(GOPKGS)

test-db-up: ## Start the test database on 127.0.0.1:55432 and wait until it answers
	docker compose -f compose.test.yaml up -d --wait
	@mkdir -p $(TOOLS); [ "$$(cat $(TEST_DB_PASSWORD_FILE) 2>/dev/null)" = '$(TEST_DB_PASSWORD)' ] || printf '%s' '$(TEST_DB_PASSWORD)' > $(TEST_DB_PASSWORD_FILE)

test-db-down: ## Remove the test database
	docker compose -f compose.test.yaml down --volumes --remove-orphans

# The browser suite's database is migrated by the binary it runs against, as the
# owner, the way a deployment's init container does; the suite's servers then
# connect as the app's role.
test-db-migrate: ## Migrate the browser suite's database with bin/quorum-platform (make build first, make test-db-up before)
	@docker compose -f compose.test.yaml exec -T postgres psql -U postgres -tAc "select 1 from pg_database where datname = '$(E2E_DB)'" | grep -q 1 \
		|| docker compose -f compose.test.yaml exec -T postgres psql -U postgres -qc 'create database $(E2E_DB) owner quorum_platform'
	QUORUM_PLATFORM_DATABASE_URL='$(E2E_DB_URL)' QUORUM_PLATFORM_DATABASE_PASSWORD_FILE='$(TEST_DB_PASSWORD_FILE)' \
		$(BUILDDIR)/quorum-platform migrate

# What a person runs before a push, to learn of a red pipeline before pushing into one: ci/check.sh runs each check's
# own target, side by side where they share nothing, and says which failed. CHECKS names some of them. `exec` leaves no
# shell between make and the script: where sh is dash, a kill of make would end that shell and leave the script running.
check: ## Run CI's tests and linters, or CHECKS="web-lint web-test" of them (needs Docker, Helm, gh, browsers)
	@TEST_DB_URL='$(TEST_DB_URL)' exec bash ci/check.sh $(CHECKS)

# Four of the Go code's checks alone, side by side, so that an unformatted file is said in a second, not after the suite.
ci: ## Run the Go code's format, vet, lint and tests, side by side
	@TEST_DB_URL='$(TEST_DB_URL)' exec bash ci/check.sh fmt-check vet lint test
	@printf "\nci: format, vet, lint and the race-mode tests pass. CI checks more, the timing tests among it: run make check.\n\n"

##@ Housekeeping

clean: ## Remove build output, the built web app and the coverage profile
	rm -rf $(BUILDDIR) coverage.out internal/web/dist/app $(WEBDIR)/test-results $(WEBDIR)/playwright-report

.PHONY: help setup download tidy build run image chart-deps chart-lint chart-docs chart-test e2e-kind e2e-kind-test compose-secrets compose-up compose-down compose-check exports-check generate sqlc-check generate-check vendor-quorum web-install web web-lint web-test web-browsers e2e-web e2e-web-parts fmt fmt-check vet lint test test-perf go-cache test-db-up test-db-down test-db-migrate check ci clean
