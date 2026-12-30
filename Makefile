.PHONY: matrix-real help build test test-short test-budget ci-full ci-go ci-go-full web-e2e-full race flow test-pg perf perf-web obs-up obs-down web-e2e lint fmt fmt-check vet licences holes ci compat dogfood golden agents install install-latest web-dev web-check web-build dist image helm-check docs pocket docs-serve clean

# The Go of go.mod, as on CI: a newer one formats and words a few things
# differently, so a check could pass here and fail there. An exported
# GOTOOLCHAIN wins: GOTOOLCHAIN=local uses this machine's Go.
GOTOOLCHAIN ?= go$(shell sed -n 's/^go //p' go.mod)
export GOTOOLCHAIN
GOFMT = "$$(go env GOROOT)/bin/gofmt"

# The public targets, each with its ## line: a bare make prints them.
help: ## List the make targets
	@grep -E '^[a-zA-Z0-9_-]+:.*?## .*$$' $(MAKEFILE_LIST) | awk 'BEGIN {FS = ":.*?## "}; {printf "\033[36m%-16s\033[0m %s\n", $$1, $$2}'

build: ## Build every package
	go build ./...

test: ## Run the Go tests
	go test ./...

# The Go tests in two sets. A test that takes over half a second starts
# with `if testing.Short() { t.Skip(...) }`: make ci skips it, make
# ci-full runs it. Both runs are timed, and say so over their budget. They
# do not fail for it: a busy machine is no bug.
GO_SHORT_BUDGET ?= 30
test-short: ## Run the short Go tests, and say when they take over GO_SHORT_BUDGET seconds (make ci's)
	@start=$$(date +%s); go test -short ./... || exit 1; took=$$(( $$(date +%s) - start )); \
	echo "go test -short ./...: $${took} s, budget $(GO_SHORT_BUDGET) s"; \
	test $$took -le $(GO_SHORT_BUDGET) || echo "warning: over the budget. If the machine was not busy, find the slow test (go test -short -json) and make it cheaper"

GO_TEST_BUDGET ?= 180
test-budget: ## Run all the Go tests, and say when they take over GO_TEST_BUDGET seconds (make ci-full's)
	@start=$$(date +%s); go test ./... || exit 1; took=$$(( $$(date +%s) - start )); \
	echo "go test ./...: $${took} s, budget $(GO_TEST_BUDGET) s"; \
	test $$took -le $(GO_TEST_BUDGET) || echo "warning: over the budget. If the machine was not busy, find the slow package (go test -json) and make it cheaper"

# The race detector makes the run 2 to 3 times slower: CI's nightly
# (.github/workflows/perf.yml) runs it, make ci does not.
race: ## Run the Go tests with the race detector (CI runs it at night)
	go test -race ./...

test-pg: ## Run the PostgreSQL tests: the datastore, the view and the golden board on it (needs GIT_BOARD_TEST_POSTGRES)
	@test -n "$$GIT_BOARD_TEST_POSTGRES" || { echo "GIT_BOARD_TEST_POSTGRES: a DSN whose user may create databases"; exit 1; }
	go test -count=1 ./store/... ./view/... ./golden/

vet: ## Run go vet
	go vet ./...

fmt: ## List the files gofmt would change
	@$(GOFMT) -l .

fmt-check: ## Fail when gofmt would change a file
	@out=$$($(GOFMT) -l .); test -z "$$out" || { echo "gofmt needs to be run on:"; echo "$$out"; exit 1; }

# What a compiler lets through: a value that is never read, as an error that is
# set aside, and code that nothing uses. Its remarks on style are left out, and
# SA4004, a loop that ends at its first match.
lint: vet ## go vet, then staticcheck: mistakes, not style
	go run honnef.co/go/tools/cmd/staticcheck@v0.8.2 -checks 'SA*,U1000,-SA4004' ./...

# Every module the build and its tests use, with its licence from the
# module cache; fails on any GPL, LGPL or AGPL. Then the web app's runtime
# packages, from web/package-lock.json; fails on any licence outside the
# permissive ones (go test runs both).
licences: ## Check every licence, Go modules and the web app's packages
	go test -count=1 -run TestLicences -v ./cmd/git-board/

# The visibility matrix on real forges, with accounts kept for it
# (CONTRIBUTING.md, Live tests). CELL runs one: make matrix-real CELL=gh-private-alone
matrix-real: ## Prove on real GitHub and GitLab projects that nothing private gets out
	GB_MATRIX_REAL=1 go test ./app -count=1 -v -timeout 3h -run '^TestMatrixReal$$/^$(or $(CELL),.*)$$'

# What is known against the Go modules that the program calls, and against the
# web app's packages. Asks the network, so it is not in make ci: CI runs it
# daily, and when a pull request changes them.
holes: ## Look for known security holes in what git-board uses
	go run golang.org/x/vuln/cmd/govulncheck@v1.11.0 ./...
	cd web && npm audit --audit-level=high

# make ci is the run a person waits for, before a commit and on a pull
# request: the web checks and build (the binary embeds web/dist), then
# Go build, vet, the short tests and gofmt. make ci-full adds the slow
# tests and the contract with v1: CI runs it on each push to main
# (.github/workflows/ci.yml), and a release waits for it.
#
# The page's checks need nothing of Go's, and run beside them. Go's come after
# web-build, as the binary embeds its files.
ci: fmt-check ## The short run, about 30 s: before a commit and on a pull request
	@$(MAKE) --no-print-directory -j2 web-check ci-go
	@$(MAKE) --no-print-directory proved

ci-full: fmt-check ## Every check, the slow tests too: CI on main, and before a release
	@$(MAKE) --no-print-directory -j2 web-check ci-go-full
	@$(MAKE) --no-print-directory proved

ci-go: web-build
	@$(MAKE) --no-print-directory build lint test-short

ci-go-full: web-build
	@$(MAKE) --no-print-directory build lint test-budget compat

# git-board-agents (contrib/board-agents): v1's agents and wtx, out of the
# binary (ADR 0006). A module of its own, so ./... above never reaches it,
# and not in ci: it builds and tests on its own, until it has its own repository.
agents: ## Build, vet and test contrib/board-agents, its own module (not in make ci)
	cd contrib/board-agents && go build ./... && go vet ./... && go test ./...

# The contract with v1 (docs/rewrite/compat.md): the golden boards in
# testdata/golden, v1's outputs on them, recorded before v1 was deleted.
# compat runs a binary over the boards and compares, allowing only
# testdata/compat/allowed.txt's differences: git-board, built now, unless
# BIN names another (BIN=$$(go env GOPATH)/bin/git-board).
BIN ?=
compat: ## Run git-board over the golden boards and compare with v1's outputs (BIN=path, default built now)
	@set -e; bin="$(BIN)"; if [ -z "$$bin" ]; then d=$$(mktemp -d); trap 'rm -rf "$$d"' EXIT; bin=$$d/git-board; go build -o $$bin ./cmd/git-board; fi; \
	GIT_BOARD_COMPAT_BIN=$$(cd $$(dirname $$bin) && pwd)/$$(basename $$bin) go test -count=1 -run 'TestCompat|TestGoldensComplete' ./golden/

# The dogfooding job (docs/rewrite/compat.md, Dogfooding; .github/workflows/dogfood.yml
# runs it daily on this repository's board): a real board read by two
# binaries, ls --json and show --json of every issue compared with
# make compat's normalisations (golden TestDogfood), less the known
# differences: this build's issue JSON has opened_by and address, v1's has not. DIR is the
# repository, never written (each binary reads its own copy). OLD is
# v1's binary, else v1 built from OLD_REF's ./cmd/git-board (default:
# V1_REF, v1's last commit on main, below); NEW is this checkout's,
# else built now. The differing cases' outputs go to DOGFOOD_OUT, with
# their diff in DOGFOOD_OUT/dogfood.diff.
#
# V1_REF is v1 as it was last, the merge base of the switch (v0.12, ADR
# 0006) with main: no v0.11 release has show nor ls --json's closed_at and
# comments, so none can be the baseline. Keep it in step with
# .github/workflows/dogfood.yml's.
V1_REF := 7a546ccef5bc8003d51f5655e8f2a5f6211ce6f7
DIR ?=
OLD ?=
NEW ?=
OLD_REF ?= $(V1_REF)
DOGFOOD_OUT ?= dogfood-out
dogfood: ## Diff ls/show --json of every issue of a real board, v1 vs this build (DIR=repo, OLD=bin or OLD_REF=commit, NEW=bin)
	@set -e; test -n "$(DIR)" || { echo "make dogfood DIR=<repository> [OLD=<binary> | OLD_REF=<ref>] [NEW=<binary>]" >&2; exit 2; }; \
	d=$$(mktemp -d); trap 'rm -rf "$$d"' EXIT; old="$(OLD)"; new="$(NEW)"; \
	if [ -z "$$old" ]; then git cat-file -e "$(OLD_REF)^{commit}" 2>/dev/null || { echo "dogfood: $(OLD_REF) isn't here (git fetch origin), pass OLD_REF or OLD" >&2; exit 2; }; \
		echo "dogfood: OLD is v1 built from $(OLD_REF)"; mkdir "$$d/src"; git archive "$(OLD_REF)" | tar -x -C "$$d/src"; \
		(cd "$$d/src" && go build -o "$$d/old" ./cmd/git-board); old="$$d/old"; fi; \
	if [ -z "$$new" ]; then echo "dogfood: NEW is ./cmd/git-board, built now"; go build -o "$$d/new" ./cmd/git-board; new="$$d/new"; fi; \
	rm -rf "$(DOGFOOD_OUT)"; mkdir -p "$(DOGFOOD_OUT)"; out=$$(cd "$(DOGFOOD_OUT)" && pwd); \
	status=0; GIT_BOARD_DOGFOOD_DIR="$$(cd "$(DIR)" && pwd)" GIT_BOARD_DOGFOOD_OLD="$$old" GIT_BOARD_DOGFOOD_NEW="$$new" \
		GIT_BOARD_DOGFOOD_OUT="$$out" go test -count=1 -timeout 180m -run '^TestDogfood$$' ./golden/ || status=$$?; \
	if [ -d "$$out/old" ]; then (cd "$$out" && diff -ru old new > dogfood.diff || true); echo "dogfood: the differences are in $$out/dogfood.diff"; fi; \
	exit $$status

# The timed budgets (docs/guide/performance.md, v2): boardgen's boards of
# 5,000 and 20,000 issues, made once for a seed in PERF_CACHE, each run on
# a copy (the writes add to it); the CLI's and the server's benchmarks,
# PERF_COUNT runs of each; their medians against
# testdata/perf/budgets.txt. Fails when one is over its budget by
# more than PERF_TOLERANCE. Meant for a quiet machine (CI's nightly job),
# not make ci: a shared runner's noise would fail it.
PERF_CACHE ?= $(HOME)/.cache/git-board/perf
PERF_OUT ?= perf-results
PERF_COUNT ?= 5
PERF_TOLERANCE ?= 0.15
PERF_SEED ?= 1
PERF_BOARDS ?= 5k:5000 20k:20000
# The perf boards are boardgen's with -forge: a [forges] table, its token
# looked for as on a team's clone, nothing asked of GitHub, every issue
# linked to it as a sync leaves them (the cache name says so: an older
# cached board has no links).
perf: ## Time the CLI and the server on 5k and 20k issues against testdata/perf/budgets.txt
	@set -e; mkdir -p "$(PERF_CACHE)" "$(PERF_OUT)"; args=""; \
	for spec in $(PERF_BOARDS); do label=$${spec%%:*}; n=$${spec#*:}; \
		board="$(PERF_CACHE)/boardgen-n$$n-seed$(PERF_SEED)-forge-synced"; \
		if [ ! -d "$$board" ]; then rm -rf "$$board.tmp"; go run ./cmd/boardgen -n $$n -seed $(PERF_SEED) -forge "$$board.tmp"; mv "$$board.tmp" "$$board"; fi; \
		w=$$(mktemp -d); trap 'rm -rf "$$w"' EXIT; cp -r "$$board" "$$w/board"; \
		echo "perf: $$label ($$n issues)"; \
		GIT_BOARD_BENCH_REPO="$$w/board" go test ./surface/cli ./surface/http -run - -bench . -benchtime 5x -count $(PERF_COUNT) -timeout 60m | tee "$(PERF_OUT)/bench-$$label.txt"; \
		rm -rf "$$w"; args="$$args $$label=$(PERF_OUT)/bench-$$label.txt"; \
	done; \
	echo "perf: 200r (200 repositories)"; mkdir -p "$(PERF_CACHE)/home-200r"; \
	GIT_BOARD_BENCH_HOME="$(PERF_CACHE)/home-200r" go test ./home -run - -bench . -benchtime 3x -count $(PERF_COUNT) -timeout 60m | tee "$(PERF_OUT)/bench-200r.txt"; \
	$(MAKE) --no-print-directory perf-web; \
	go run ./tools/perfcheck -budgets testdata/perf/budgets.txt -tolerance $(PERF_TOLERANCE) -report $(PERF_OUT)/report.md $$args 200r=$(PERF_OUT)/bench-200r.txt 5k=$(PERF_OUT)/web-5k.txt

# The pages' timings, run by make perf: Lighthouse's mobile run on the 5k
# board's page and an issue's (web/perf/lighthouse.mjs), PERF_WEB_RUNS
# each, then each interaction of web/e2e/interactions.ts, timed
# PERF_INTERACTION_RUNS times (web/perf/interactions.perf.ts), as benchmark
# lines in $(PERF_OUT)/web-5k.txt. Needs a Chrome.
PERF_WEB_RUNS ?= 3
PERF_INTERACTION_RUNS ?= 5
perf-web: web-build ## Time the board's and an issue's page on the 5k board (Lighthouse, mobile)
	@set -e; mkdir -p "$(PERF_CACHE)" "$(PERF_OUT)"; board="$(PERF_CACHE)/boardgen-n5000-seed$(PERF_SEED)-forge-synced"; \
	test -d "$$board" || go run ./cmd/boardgen -n 5000 -seed $(PERF_SEED) -forge "$$board"; \
	w=$$(mktemp -d); trap 'rm -rf "$$w"' EXIT; cp -r "$$board" "$$w/board"; go build -o "$$w/git-board" ./cmd/git-board; \
	cd web && node perf/lighthouse.mjs "$$w/git-board" "$$w/board" $(PERF_WEB_RUNS) | tee "$(abspath $(PERF_OUT))/web-5k.txt"; \
	PERF_BIN="$$w/git-board" PERF_DIR="$$w/board" PERF_OUT="$(abspath $(PERF_OUT))/web-5k.txt" PERF_RUNS=$(PERF_INTERACTION_RUNS) npx playwright test --config perf/playwright.config.ts

# Records the golden outputs again (docs/rewrite/compat.md): make
# compat's on the golden boards, and the cross tests' transcripts in
# testdata/golden/cross, from git-board built now. v1 recorded them; it is
# gone, so a recording from git-board changes the contract: run it only
# for a difference meant, review the diff (git diff testdata/golden), and
# say why in the commit. The boards themselves are files v1 wrote, and
# stay as they are.
golden: ## Record the golden outputs again from git-board built now (review the diff: it changes the contract)
	@set -e; d=$$(mktemp -d); trap 'rm -rf "$$d"' EXIT; go build -o $$d/git-board ./cmd/git-board; \
	GIT_BOARD_COMPAT_BIN=$$d/git-board GIT_BOARD_CROSS_BIN=$$d/git-board GIT_BOARD_GOLDEN_UPDATE=1 go test -count=1 -run 'TestCompat|TestCross|TestMarkdownHandEdits|TestMarkdownCopy' ./golden/; \
	git status --short testdata/golden

# The web app first: the binary embeds whatever web/dist holds.
install: web-build ## Build the web app, then install git-board in GOBIN
	go install -ldflags "$(CLIENT_ID_FLAG)" ./cmd/git-board

# The latest GitHub release's git-board for this machine, web app inside,
# checked against its checksums.txt and put where go install puts it.
install-latest: ## Install the latest GitHub release's git-board, checksums checked
	@set -e; d=$$(mktemp -d); trap 'rm -rf "$$d"' EXIT; \
	gh release download -D "$$d" -p "*_$$(go env GOOS)_$$(go env GOARCH).tar.gz" -p checksums.txt; \
	(cd "$$d" && shasum -a 256 -c checksums.txt --ignore-missing && tar -xzf git-board_*.tar.gz); \
	bin=$$(go env GOBIN); bin=$${bin:-$$(go env GOPATH)/bin}; \
	rm -f "$$bin/git-board" && cp "$$d"/git-board_*/git-board "$$bin/" && "$$bin/git-board" --version

web-dev: ## Run the web app's dev server
	cd web && npm run dev

# The web app's dependencies, installed only when the lockfile is newer than
# web/node_modules: a local run stays fast, and CI goes through the same path.
web/node_modules: web/package-lock.json
	cd web && npm ci
	@touch web/node_modules

web-check: web/node_modules ## Typecheck and test the web app
	cd web && npm run typecheck && npm test

# Traces (docs/guide/performance.md, Traces): Tempo on :4318 (OTLP) and
# :3200 (its API), Grafana on :3001. Serve with
# OTEL_EXPORTER_OTLP_ENDPOINT=http://localhost:4318.
obs-up: ## Start Tempo and Grafana, to read git-board's traces
	docker compose -f contrib/observability/docker-compose.yml up -d

obs-down: ## Stop Tempo and Grafana
	docker compose -f contrib/observability/docker-compose.yml down

# The browser tests: web/e2e/serve.mjs builds the web app and the binary,
# then serves throwaway boards, git and Markdown (CONTRIBUTING.md, Workflow).
web-e2e: web/node_modules ## Run the short set of browser tests (Playwright, web/e2e)
	cd web && npx playwright test

web-e2e-full: web/node_modules ## Run every browser test: CI on main, and before a release
	cd web && E2E_FULL=1 npx playwright test

web-build: web/node_modules ## Build the web app into web/dist
	cd web && npm run build

# git-board's OAuth App on github.com (#101, ADR 0010) is the default in
# forge/github/device.go. GITHUB_CLIENT_ID replaces it, for a fork's own
# app; unset, the source's stays.
GITHUB_CLIENT_ID ?=
CLIENT_ID_FLAG := $(if $(GITHUB_CLIENT_ID),-X github.com/guilbep/git-board/forge/github.ClientID=$(GITHUB_CLIENT_ID))

# A release's archives, the web app inside, in dist/ with checksums.txt:
# run on a clean checkout of the tag, so the commands report that version.
PLATFORMS := linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64
dist: web-build ## Build the release archives and checksums.txt into dist/
	rm -rf dist && mkdir dist
	@set -e; v=$$(git describe --tags --always --dirty); for p in $(PLATFORMS); do \
		os=$${p%/*}; arch=$${p#*/}; d=git-board_$${v}_$${os}_$${arch}; \
		CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch go build -trimpath -ldflags "-s -w $(CLIENT_ID_FLAG)" -o dist/$$d/ ./cmd/git-board; \
		cp LICENSE README.md dist/$$d/; \
		if [ $$os = windows ]; then (cd dist && zip -qr $$d.zip $$d); else tar -C dist -czf dist/$$d.tar.gz $$d; fi; \
		rm -rf dist/$$d; echo "dist/$$d"; \
	done; cd dist && shasum -a 256 * > checksums.txt

# The docs site (zensical.toml: docs/, the guide, the core's spec, the
# decisions) in site/. Strict: a broken link or a missing page fails the
# build.
# The image that helm/ runs. A release has one ready at ghcr.io. For your own:
# IMAGE=registry.example.com/git-board:1 make image, then docker push it.
IMAGE ?= git-board:local
image: ## Build the container image for the Helm chart
	docker build --build-arg VERSION=$$(git describe --tags --always --dirty) -t $(IMAGE) .

helm-check: ## Lint the Helm chart, and render it with its domain and login
	helm lint helm --set image.tag=try -f helm/example.yaml
	helm template board helm --set image.tag=try -f helm/example.yaml > /dev/null
	helm template board helm --set image.tag=try -f helm/example-forge.yaml > /dev/null
	helm template board helm --set image.tag=try -f helm/example-library.yaml > /dev/null
	helm template board helm --set image.tag=try -f helm/example-forgejo.yaml > /dev/null
	helm template board helm --set image.tag=try --set forgejo.ssh.enabled=true -f helm/example-forgejo.yaml > /dev/null

flow: ## Draw docs/spec/data-flow.html again, from the code and docs/spec/flows.json (go test fails while it is stale)
	go run ./tools/flowgen

docs: ## Build the docs site (guide, spec, decisions) into site/ (strict)
	uvx --from zensical==0.0.72 zensical build --strict

# Where a value lives (docs/spec/places.md) names the test proving each
# case: each must exist, so the page can't cite one that went away.
proved: ## Check that every test docs/spec/places.md names exists
	@missing=; for t in $$(grep -ohE '`Test[A-Za-z0-9_]+`' docs/spec/places.md | tr -d '`' | sort -u); do \
		grep -rqE "^func $$t\(" --include='*_test.go' . || missing="$$missing $$t"; \
	done; test -z "$$missing" || { echo "docs/spec/places.md names tests that don't exist:$$missing"; exit 1; }

pocket: web/node_modules ## Build Pocket, the phone's page, into site/app/ (after docs, which empties site/)
	cd web && npm run pocket

docs-serve: ## Preview the docs site on localhost, rebuilt on save
	uvx --from zensical==0.0.72 zensical serve

clean: ## Remove the built site
	rm -rf site/
