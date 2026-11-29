GO      ?= go
VERSION := $(shell cat cmd/arclint/VERSION)
BIN     ?= ./arclint
GRAMMARS := grammar_subset grammar_subset_typescript grammar_subset_tsx grammar_subset_python grammar_subset_rust

.DEFAULT_GOAL := check

# ==============================================================================
# Core SDLC Workflow
# These are the primary commands for daily development and CI.
# ==============================================================================
.PHONY: build test test-oracle test-exhaustive vet fmt lint generate schemas lint-schema check check-fix check-ro ci release clean

build:
	CGO_ENABLED=0 $(GO) build -tags "$(GRAMMARS)" -trimpath -ldflags "-s -w" -o $(BIN) ./cmd/arclint

test:
	$(GO) test -race -timeout 30m -coverprofile=coverage.out -covermode=atomic ./...

# Go resolution compared with the Go toolchain on six pinned real
# repositories, call by call. It clones them and runs go list, so it
# runs only on request: after a change to Go resolution, not in CI.
test-oracle:
	ARCLINT_ORACLE=1 $(GO) test -timeout 30m -run TestResolutionOverRealRepositories ./internal/infrastructure/language/golang/

# The long sweeps in full: every generated domain, every Context Mapper
# verdict, every corpus file and edit of the CML tests, and every Go and
# Python standard library file the domain-sweep lexers are compared on.
# make test and make check run a fixed sample of each; the nightly
# Exhaustive workflow runs this.
test-exhaustive:
	ARCLINT_EXHAUSTIVE=1 $(GO) test -timeout 60m ./internal/infrastructure/vocab/cml/...
	ARCLINT_EXHAUSTIVE=1 python3 -I -B -m unittest discover -s .agents/skills/domain-sweep/scripts -p 'test_*.py' -k LexerOracle

vet:
	$(GO) vet ./...
	$(GO) vet -tags bench ./internal/bench/

fmt:
	golangci-lint fmt --diff

lint:
	golangci-lint run --fix ./...

# Every generated file comes from one of these generators, in this order:
#   web        npm assets:write: the Studio build embedded in the Go host
#   go         go generate ./...: stdlib tables, SDK types, metamodel, docs pages
#   schemas    the release schemas under docs/schemas and each project's copies
#   cml        arclint domain export: the root's domain.arclint.cml, the
#              Context Mapper copy of domain.arclint.yaml
#   sdk        arclint sdk init: .arclint/extensions/arclint.d.ts and tsconfig.json
#   skill      arclint agents skill: the domain-librarian skill, one copy
#              for Codex and one for Claude Code
#   agents-md  arclint agents md --write: the AGENTS.md architecture block
#   skill-copies  the Claude Code copy of each of this repository's skills:
#              every directory under .agents/skills, copied whole to
#              .claude/skills; TestRepositorySkillCopiesCurrent fails when
#              a copy drifts
# The arclint generators run in each project, the root and the
# testing/boxoffice test bed, except cml: boxoffice records its domain in
# CML itself, so only the root keeps a CML copy. skill-copies runs in the
# root only. make generate runs every generator; make generate
# ONLY="skill sdk" runs the named ones through the same recipe, still in
# this order.
ARCLINT_GENERATORS := schemas cml sdk skill agents-md
GENERATORS         := web go $(ARCLINT_GENERATORS) skill-copies
GENERATE_PROJECTS  := . testing/boxoffice
ONLY               ?=
UNKNOWN_GENERATORS := $(filter-out $(GENERATORS),$(ONLY))
SELECTED_GENERATORS := $(if $(strip $(ONLY)),$(filter $(ONLY),$(GENERATORS)),$(GENERATORS))
ARCLINT := $(abspath $(BIN))

generate:
	@test -z "$(UNKNOWN_GENERATORS)" || { echo "make generate: unknown generator $(UNKNOWN_GENERATORS); choose from: $(GENERATORS)" >&2; exit 2; }
ifneq ($(filter web,$(SELECTED_GENERATORS)),)
	npm --prefix web run assets:write
endif
ifneq ($(filter go,$(SELECTED_GENERATORS)),)
	$(GO) generate ./...
endif
ifneq ($(filter $(ARCLINT_GENERATORS),$(SELECTED_GENERATORS)),)
	$(MAKE) --no-print-directory build
	@for generator in $(filter $(ARCLINT_GENERATORS),$(SELECTED_GENERATORS)); do \
		$(MAKE) --no-print-directory _generate-$$generator || exit 1; \
	done
endif
ifneq ($(filter skill-copies,$(SELECTED_GENERATORS)),)
	$(MAKE) --no-print-directory _generate-skill-copies
endif

# The arclint generators, run by make generate after it builds the binary.
.PHONY: _generate-schemas _generate-cml _generate-sdk _generate-skill _generate-agents-md _generate-skill-copies

_generate-schemas:
	$(ARCLINT) rules schema --write --dir docs/schemas
	$(ARCLINT) domain schema --write --dir docs/schemas
	for project in $(GENERATE_PROJECTS); do \
		(cd $$project && $(ARCLINT) rules schema --write && $(ARCLINT) domain schema --write) || exit 1; \
	done

_generate-cml:
	$(ARCLINT) domain export domain.arclint.cml

_generate-sdk:
	for project in $(GENERATE_PROJECTS); do \
		(cd $$project && $(ARCLINT) sdk init) || exit 1; \
	done

_generate-skill:
	for project in $(GENERATE_PROJECTS); do \
		(cd $$project && $(ARCLINT) agents skill) || exit 1; \
	done

_generate-agents-md:
	for project in $(GENERATE_PROJECTS); do \
		(cd $$project && $(ARCLINT) agents md --write) || exit 1; \
	done

# Runs after skill, so the domain-librarian copy it replaces holds the
# same bytes arclint agents skill just wrote there.
_generate-skill-copies:
	mkdir -p .claude/skills
	for skill in .agents/skills/*/; do \
		name=$$(basename "$$skill"); \
		rm -rf ".claude/skills/$$name" && cp -R ".agents/skills/$$name" ".claude/skills/$$name" || exit 1; \
	done

# The committed JSON Schemas, every copy generated by the binary: the
# release copies under docs/schemas (the $id targets) and the dogfood
# copies each project keeps under .arclint/schemas for editor modelines.
SCHEMA_NAMES := rules.arclint.schema.json domain.arclint.schema.json
SCHEMA_DIRS  := docs/schemas .arclint/schemas testing/boxoffice/.arclint/schemas
SCHEMA_FILES := $(foreach dir,$(SCHEMA_DIRS),$(addprefix $(dir)/,$(SCHEMA_NAMES)))

# Regenerate every committed schema copy, then lint them.
schemas:
	$(MAKE) --no-print-directory generate ONLY=schemas
	$(MAKE) lint-schema

# Spectral gate over every committed schema copy; part of check and ci.
lint-schema:
	spectral lint -F error -D --ruleset .spectral.yaml $(SCHEMA_FILES)

clean:
	rm -rf $(BIN) dist

# ------------------------------------------------------------------------------
# CI and Check Gates
# ------------------------------------------------------------------------------

# Variables for the check gate so CI can override them cleanly.
CHECK_LINT ?= lint
CHECK_LEAK ?= _leak
CHECK_VERIFY ?= _quick-verify
CHECK_SCHEMA ?= lint-schema
CHECK_WEB ?= _web-quick
REQUIRE_CARGO ?= 0

# Canonical local check: auto-fixes lint errors, runs fast tests and
# arclint check, lints the committed schemas, and checks staged secrets.
check: $(CHECK_LINT) $(CHECK_VERIFY) $(CHECK_SCHEMA) $(CHECK_WEB) $(CHECK_LEAK)


# check-fix is required by the AGENTS.md contract. It aliases to check.
check-fix: check

# Read-only quick gate for review sessions and agents. Must not mutate the tree.
check-ro:
	$(MAKE) check CHECK_LINT=_lint-no-fix CHECK_VERIFY=_quick-verify CHECK_LEAK=_noop

# CI gate: calls check but overrides steps to be CI-appropriate and full.
ci:
	$(MAKE) check CHECK_LINT=_lint-no-fix CHECK_VERIFY=_verify CHECK_LEAK=_leak-ci CHECK_WEB=_web-verify REQUIRE_CARGO=1

# Build the same Linux amd64/arm64 archives and checksums as a beta release,
# without publishing. Requires goreleaser (mise install / mise run release).
# Does not need credentials or a git tag.
release:
	ARCLINT_VERSION=$(VERSION) goreleaser check
	ARCLINT_VERSION=$(VERSION) goreleaser release --snapshot --clean

# ==============================================================================
# Internal / One-Off / Hidden Targets
# ==============================================================================
# Hiding targets from shell auto-completion is done by defining them via variables
# or prefixing with an underscore.

.PHONY: _quick-verify _verify _examples-go _examples-rs _skill-scripts _lint-no-fix _leak _leak-ci _leak-check _noop

# The workflow's finish gate: fast tests and arclint check over the repository.
_quick-verify: _examples-go _examples-rs _skill-scripts
	$(GO) vet ./...
	$(GO) test -short ./...
	$(GO) run -tags "$(GRAMMARS)" ./cmd/arclint check .

_verify: vet test _examples-go _examples-rs _skill-scripts
	$(MAKE) build
	$(BIN) check .
	cd docs/examples/go && $(abspath $(BIN)) check .
	cd docs/examples/ts && $(abspath $(BIN)) check .
	cd docs/examples/rs && $(abspath $(BIN)) check .

# The Go example the Classifying page quotes is its own module, outside
# ./..., so it is vetted and tested here. All three examples pass arclint
# check in _verify; the Rust example tests offline via a temporary copy
# when cargo is present so read-only checks stay non-mutating.
_examples-go:
	cd docs/examples/go && $(GO) vet ./... && $(GO) test ./...

_examples-rs:
	@if command -v cargo >/dev/null 2>&1; then \
		tmp="$$(mktemp -d)"; \
		trap 'rm -rf "$$tmp"' EXIT; \
		cp -r docs/examples/rs "$$tmp/crate"; \
		CARGO_TARGET_DIR="$$tmp/target" RUSTFLAGS="-D warnings" cargo test --manifest-path "$$tmp/crate/Cargo.toml" --offline; \
	elif [ "$(REQUIRE_CARGO)" = "1" ]; then \
		echo "error: _examples-rs requires cargo" >&2; \
		exit 1; \
	else \
		echo "skipping _examples-rs: cargo not installed"; \
	fi

# The domain-sweep skill's script, tested against real git repositories it
# creates in a temporary directory, and its lexers compared with go/scanner
# (tools/sweeporacle) and Python's tokenize on real files. -B writes no
# bytecode into the skill.
_skill-scripts:
	python3 -I -B -m unittest discover -s .agents/skills/domain-sweep/scripts -p 'test_*.py'

# npm ci installs locked development dependencies; installed ArcLint needs no Node.
.PHONY: web-install _web-quick _web-verify
web-install:
	npm --prefix web ci

# The freshness check builds in temporary space, keeping check-ro non-mutating.
_web-quick:
	npm --prefix web run typecheck
	npm --prefix web test
	npm --prefix web run assets:check

_web-verify: _web-quick
	npm --prefix web run test:browser

_noop:
	@true

_lint-no-fix:
	golangci-lint run --fix=false ./...

_leak:
	gitleaks protect --staged --verbose 

_leak-ci:
	gitleaks detect --no-git --verbose

_leak-check:
	gitleaks detect --verbose


# --- Hidden One-Offs ---
# We define these via variables so bash/zsh `make <tab>` auto-completion ignores them,
# keeping the main API clean, while still allowing them to be run explicitly.
DOCS_BUILD := docs-build
DOCS_SERVE := docs-serve
BENCH      := bench
AGENTBENCH := agentbench
DOCKER     := docker
COV_REP    := coverage-report
COV_HTML   := coverage-html

.PHONY: $(DOCS_BUILD) $(DOCS_SERVE) $(BENCH) $(AGENTBENCH) $(DOCKER) $(COV_REP) $(COV_HTML)

$(DOCS_BUILD):
	cd docs/site && zola build

$(DOCS_SERVE):
	cd docs/site && zola serve

$(BENCH): build
	ARCLINT_BIN=$(abspath $(BIN)) $(GO) test -tags bench -count=1 -v ./internal/bench/

$(AGENTBENCH): build
	ARCLINT_BIN=$(abspath $(BIN)) $(GO) test -tags agentbench -timeout 60m -count=1 -v ./internal/agentbench/

$(DOCKER):
	docker build --build-arg GRAMMARS="$(GRAMMARS)" -t arclint:$(VERSION) .

$(COV_REP):
	@if [ -f coverage.out ]; then \
		echo "Coverage summary:"; \
		$(GO) tool cover -func=coverage.out | tail -1; \
	else \
		echo "No coverage.out found. Run 'make test' first."; \
	fi

$(COV_HTML):
	@if [ -f coverage.out ]; then \
		$(GO) tool cover -html=coverage.out -o coverage.html; \
		echo "Coverage report generated: coverage.html"; \
	else \
		echo "No coverage.out found. Run 'make test' first."; \
	fi
